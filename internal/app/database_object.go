package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dbObjectKind is a view, procedure or function in the schema tree.
type dbObjectKind uint8

const (
	dbObjectView dbObjectKind = iota + 1
	dbObjectProcedure
	dbObjectFunction
)

// dbObject is one of them, by name.
type dbObject struct {
	kind dbObjectKind
	name string
}

func (o *dbObject) word() string {
	switch o.kind {
	case dbObjectView:
		return "VIEW"
	case dbObjectFunction:
		return "FUNCTION"
	default:
		return "PROCEDURE"
	}
}

// dbPrompt asks for an object's new name.
type dbPrompt struct {
	title, label, value string
	ok                  func(string)
}

// dbQuestion asks before dropping or replacing an object.
type dbQuestion struct {
	title, body string
	yes         func()
}

// routineKindOf is the kind of routine the schema tree read.
func routineKindOf(st *databaseState, name string) dbObjectKind {
	if kind := st.routineTypes[name]; kind != 0 {
		return kind
	}
	return dbObjectProcedure
}

// dbReadRoutineTypes reads the kinds of the schema's routines.
func dbReadRoutineTypes(db *sql.DB, dialect dbDialect) map[string]dbObjectKind {
	var q string
	switch dialect {
	case dbMySQLDialect:
		q = `SELECT routine_name, routine_type FROM information_schema.routines
		      WHERE routine_schema = DATABASE()`
	case dbSQLServerDialect:
		q = `SELECT ROUTINE_SCHEMA + '.' + ROUTINE_NAME, ROUTINE_TYPE
		       FROM INFORMATION_SCHEMA.ROUTINES
		      WHERE ROUTINE_SCHEMA NOT IN ('sys','INFORMATION_SCHEMA')`
	case dbOracleDialect:
		q = `SELECT OBJECT_NAME, OBJECT_TYPE FROM USER_OBJECTS
		      WHERE OBJECT_TYPE IN ('PROCEDURE','FUNCTION')`
	case dbHiveDialect:
		return nil
	default:
		q = `SELECT routine_name, routine_type FROM information_schema.routines
		       WHERE routine_schema NOT IN ('pg_catalog','information_schema')`
	}
	res, err := db.QueryContext(context.Background(), q)
	if err != nil {
		return nil
	}
	defer res.Close()
	out := map[string]dbObjectKind{}
	for res.Next() {
		var name, kind string
		if res.Scan(&name, &kind) != nil {
			continue
		}
		switch strings.ToUpper(kind) {
		case "FUNCTION":
			out[name] = dbObjectFunction
		default:
			out[name] = dbObjectProcedure
		}
	}
	return out
}

// dbOpenView shows a view's definition in a query tab.
func (a *App) dbOpenView(s *Session, view string) {
	st := &s.dbState
	name := fmt.Sprintf("%s · %s", view, locales.DatabaseViews())
	var q *dbQuery
	for i, tab := range st.queries {
		if tab.name == name {
			st.active, q = i, tab
			break
		}
	}
	if q == nil {
		if cur := st.currentQuery(); cur == nil || !dbPristineQuery(cur) {
			a.dbAddQuery(s)
		}
		q = st.currentQuery()
		q.name = name
		q.code.Label = name
	}
	q.object = &dbObject{kind: dbObjectView, name: view}
	q.code.Buffer.Set("-- " + locales.DatabaseLoading() + "\n")
	q.columns, q.types, q.rows = nil, nil, nil
	q.failed, q.message = "", ""
	st.focus, st.resultTab = true, 0
	a.redraw()
	db := s.db
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ddl, err := dbViewDefinition(ctx, db, s, view)
		a.post(func() {
			if err != nil {
				q.failed = err.Error()
				q.code.Buffer.Set("-- " + err.Error() + "\n")
			} else {
				q.code.Buffer.Set(ddl)
				q.message = fmt.Sprintf(locales.DatabaseRoutineLoaded(), view)
			}
			a.redraw()
		})
	}()
}

// dbViewDefinition reads the CREATE statement of a view.
func dbViewDefinition(ctx context.Context, db *sql.DB, s *Session, view string) (string, error) {
	switch dbDialectOf(s.Host) {
	case dbMySQLDialect:
		cols, _, rows, _, err := dbExecute(ctx, db,
			"SHOW CREATE VIEW `"+strings.ReplaceAll(view, "`", "``")+"`")
		if err != nil {
			return "", err
		}
		for i, col := range cols {
			if !strings.Contains(strings.ToLower(col), "create") {
				continue
			}
			if len(rows) > 0 && i < len(rows[0]) {
				return rows[0][i], nil
			}
		}
		return "", fmt.Errorf(locales.DatabaseRoutineMissing(), view)
	case dbSQLServerDialect:
		var def sql.NullString
		if err := db.QueryRowContext(ctx,
			`SELECT OBJECT_DEFINITION(OBJECT_ID('`+strings.ReplaceAll(view, "'", "''")+`'))`).Scan(&def); err != nil {
			return "", err
		}
		if !def.Valid || strings.TrimSpace(def.String) == "" {
			return "", fmt.Errorf(locales.DatabaseRoutineMissing(), view)
		}
		return def.String, nil
	case dbOracleDialect:
		var def string
		if err := db.QueryRowContext(ctx,
			`SELECT TEXT FROM USER_VIEWS WHERE VIEW_NAME = '`+strings.ReplaceAll(view, "'", "''")+`'`).Scan(&def); err != nil {
			return "", err
		}
		return "CREATE OR REPLACE VIEW " + dbQuoteName(s.Host, view) + " AS\n" + strings.TrimSpace(def) + ";", nil
	default:
		var def string
		if err := db.QueryRowContext(ctx, `SELECT pg_get_viewdef($1::regclass, true)`, view).Scan(&def); err != nil {
			return "", err
		}
		return "CREATE OR REPLACE VIEW " + dbQuoteName(s.Host, view) + " AS\n" + strings.TrimSpace(def) + ";", nil
	}
}

// dbSaveObject saves the definition in q's editor: a view is created or
// replaced; a PostgreSQL routine is replaced; a MySQL routine must first
// be dropped, so it asks.
func (a *App) dbSaveObject(s *Session, q *dbQuery) {
	if q == nil || q.object == nil || q.busy {
		return
	}
	text := strings.TrimSpace(q.code.Buffer.String())
	if text == "" {
		return
	}
	if s.Host.IsMySQL() && (q.object.kind == dbObjectProcedure || q.object.kind == dbObjectFunction) {
		a.dbQuestion = &dbQuestion{
			title: locales.DatabaseSaveReplaceTitle(),
			body:  locales.DatabaseSaveReplaceBody(),
			yes:   func() { a.dbSaveObjectNow(s, q, text) },
		}
		return
	}
	a.dbSaveObjectNow(s, q, text)
}

func (a *App) dbSaveObjectNow(s *Session, q *dbQuery, text string) {
	st := &s.dbState
	ddl := text
	switch {
	case s.Host.IsSQLServer():
		ddl = dbCreateOrAlter(text)
	case q.object.kind == dbObjectView:
		ddl = dbCreateOrReplace(text)
	case q.object.kind == dbObjectProcedure || q.object.kind == dbObjectFunction:
		if s.Host.IsMySQL() {
			ddl = "DROP " + q.object.word() + " IF EXISTS " +
				dbQuoteName(s.Host, q.object.name) + ";\n" + text
		} else if s.Host.IsOracle() {
			ddl = dbCreateOrReplace(text)
		}
	}
	q.busy, q.failed = true, ""
	a.redraw()
	db := s.db
	obj := *q.object
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := db.ExecContext(ctx, ddl)
		a.post(func() {
			q.busy = false
			if err != nil {
				q.failed = err.Error()
				st.resultTab = 1
				a.notify(fmt.Sprintf(locales.DatabaseOperationFailed(), err.Error()))
			} else {
				q.failed, q.message = "", fmt.Sprintf(locales.DatabaseSaved(), obj.name)
				a.notify(fmt.Sprintf(locales.DatabaseSaved(), obj.name))
				a.dbReload(s)
			}
			a.redraw()
		})
	}()
}

// dbCreateOrAlter makes SQL Server's CREATE statement replace the object.
func dbCreateOrAlter(text string) string {
	lower := strings.ToLower(text)
	i := strings.Index(lower, "create")
	if i < 0 || strings.Contains(lower[i:], "or alter") {
		return text
	}
	return text[:i+len("create")] + " OR ALTER" + text[i+len("create"):]
}

// dbCreateOrReplace makes a view's CREATE statement replace the view.
func dbCreateOrReplace(text string) string {
	lower := strings.ToLower(text)
	i := strings.Index(lower, "create")
	if i < 0 || strings.Contains(lower[i:], "or replace") {
		return text
	}
	return text[:i+len("create")] + " OR REPLACE" + text[i+len("create"):]
}

// dbRenameObject renames an object, where the database allows it.
func (a *App) dbRenameObject(s *Session, obj dbObject, name string) {
	if name == "" || name == obj.name || s.db == nil {
		return
	}
	if s.Host.IsMySQL() && obj.kind != dbObjectView {
		a.dbRenameRoutine(s, obj, name)
		return
	}
	var ddl string
	switch {
	case s.Host.IsSQLServer():
		ddl = "EXEC sp_rename '" + strings.ReplaceAll(obj.name, "'", "''") + "', '" +
			strings.ReplaceAll(name, "'", "''") + "'"
	case obj.kind == dbObjectView && s.Host.IsMySQL():
		ddl = "RENAME TABLE " + dbQuoteName(s.Host, obj.name) + " TO " + dbQuoteName(s.Host, name)
	case obj.kind == dbObjectView && s.Host.IsOracle():
		ddl = "ALTER TABLE " + dbQuoteName(s.Host, obj.name) + " RENAME TO " + dbQuoteName(s.Host, name)
	case obj.kind == dbObjectView:
		ddl = "ALTER VIEW " + dbQuoteName(s.Host, obj.name) + " RENAME TO " + dbQuoteName(s.Host, name)
	case s.Host.IsPostgres():
		kind := "FUNCTION"
		if obj.kind == dbObjectProcedure {
			kind = "PROCEDURE"
		}
		ddl = "ALTER " + kind + " " + dbQuoteName(s.Host, obj.name) + " RENAME TO " + dbQuoteName(s.Host, name)
	default:
		a.notify(locales.DatabaseRenameUnsupported())
		return
	}
	a.dbDDL(s, ddl, func() {
		a.notify(fmt.Sprintf(locales.DatabaseRenamed(), name))
		a.closeObjectTabs(s, obj)
		a.dbReload(s)
	})
}

// dbRenameRoutine renames a MySQL routine by creating the new one from
// its definition and dropping the old one once that worked.
func (a *App) dbRenameRoutine(s *Session, obj dbObject, name string) {
	if s.db == nil {
		return
	}
	db := s.db
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ddl, err := dbRoutineDefinition(ctx, db, dbMySQLDialect, obj.name)
		if err == nil {
			ddl, err = dbRenameRoutineDDL(ddl, obj, name)
		}
		if err == nil {
			_, err = db.ExecContext(ctx, ddl)
		}
		if err == nil {
			_, err = db.ExecContext(ctx, "DROP "+obj.word()+" IF EXISTS "+dbQuoteName(s.Host, obj.name))
		}
		a.post(func() {
			if err != nil {
				a.notify(fmt.Sprintf(locales.DatabaseOperationFailed(), err.Error()))
			} else {
				a.notify(fmt.Sprintf(locales.DatabaseRenamed(), name))
				a.closeObjectTabs(s, obj)
				a.dbReload(s)
			}
			a.redraw()
		})
	}()
}

// dbRenameRoutineDDL puts name where the definition names the routine.
func dbRenameRoutineDDL(ddl string, obj dbObject, name string) (string, error) {
	lower := strings.ToLower(ddl)
	word := strings.ToLower(obj.word())
	i := strings.Index(lower, word)
	if i < 0 {
		return "", fmt.Errorf(locales.DatabaseRoutineMissing(), obj.name)
	}
	i += len(word)
	for i < len(ddl) && (ddl[i] == ' ' || ddl[i] == '\t' || ddl[i] == '\n' || ddl[i] == '\r') {
		i++
	}
	start := i
	if i < len(ddl) && (ddl[i] == '`' || ddl[i] == '"') {
		quote := ddl[i]
		i++
		for i < len(ddl) && ddl[i] != quote {
			i++
		}
		if i < len(ddl) {
			i++
		}
	} else {
		for i < len(ddl) && isSQLWordByte(ddl[i]) {
			i++
		}
	}
	if start >= i {
		return "", fmt.Errorf(locales.DatabaseRoutineMissing(), obj.name)
	}
	host := &config.Host{Protocol: config.ProtocolMySQL}
	return ddl[:start] + dbQuoteName(host, name) + ddl[i:], nil
}

// dbDropObject drops an object after the question's yes.
func (a *App) dbDropObject(s *Session, obj dbObject) {
	if s.db == nil {
		return
	}
	ddl := "DROP " + obj.word() + " IF EXISTS " + dbQuoteName(s.Host, obj.name)
	a.dbDDL(s, ddl, func() {
		a.notify(fmt.Sprintf(locales.DatabaseDropped(), obj.name))
		a.closeObjectTabs(s, obj)
		a.dbReload(s)
	})
}

// dbDDL runs a schema statement off the UI thread and reports its failure.
func (a *App) dbDDL(s *Session, ddl string, done func()) {
	db := s.db
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := db.ExecContext(ctx, ddl)
		a.post(func() {
			if err != nil {
				a.notify(fmt.Sprintf(locales.DatabaseOperationFailed(), err.Error()))
			} else {
				done()
			}
			a.redraw()
		})
	}()
}

// closeObjectTabs closes the tabs of the object a rename or drop changed.
func (a *App) closeObjectTabs(s *Session, obj dbObject) {
	st := &s.dbState
	for i := len(st.queries) - 1; i >= 0; i-- {
		q := st.queries[i]
		if q.object != nil && q.object.kind == obj.kind && q.object.name == obj.name {
			a.dbCloseQuery(s, i)
		}
	}
}

// dbAskRename asks for the object's new name.
func (a *App) dbAskRename(s *Session, obj dbObject) {
	a.dbPrompt = &dbPrompt{
		title: locales.Rename(),
		label: locales.DatabaseObjectName(),
		value: obj.name,
		ok:    func(name string) { a.dbRenameObject(s, obj, name) },
	}
}

// dbAskDrop asks before dropping the object.
func (a *App) dbAskDrop(s *Session, obj dbObject) {
	a.dbQuestion = &dbQuestion{
		title: locales.Delete(),
		body:  fmt.Sprintf(locales.DatabaseDeleteBody(), obj.name),
		yes:   func() { a.dbDropObject(s, obj) },
	}
}

// dbViewMenu is a view's context menu.
func (a *App) dbViewMenu(m *ui.Menu, s *Session, name string) {
	c := ui.Current()
	m.Item(locales.DatabaseEditDefinition()).OnClick(func() {
		defer touch()

		a.dbOpenView(s, name)
	})
	m.Item(locales.DatabaseQueryData()).OnClick(func() {
		defer touch()

		a.dbOpenTable(s, name)
	})
	m.Separator()
	m.Item(locales.DatabaseCopyName()).OnClick(func() {
		defer touch()

		c.WriteClipboard(name)
	})
	m.Item(locales.Rename()).OnClick(func() {
		defer touch()

		a.dbAskRename(s, dbObject{kind: dbObjectView, name: name})
	})
	m.Item(locales.Delete()).OnClick(func() {
		defer touch()

		a.dbAskDrop(s, dbObject{kind: dbObjectView, name: name})
	})
}

// dbRoutineMenu is a procedure's or function's context menu.
func (a *App) dbRoutineMenu(m *ui.Menu, s *Session, name string) {
	c := ui.Current()
	m.Item(locales.DatabaseEditDefinition()).OnClick(func() {
		defer touch()

		a.dbOpenRoutine(s, name)
	})
	m.Separator()
	m.Item(locales.DatabaseCopyName()).OnClick(func() {
		defer touch()

		c.WriteClipboard(name)
	})
	obj := dbObject{kind: routineKindOf(&s.dbState, name), name: name}
	m.Item(locales.Rename()).OnClick(func() {
		defer touch()

		a.dbAskRename(s, obj)
	})
	m.Item(locales.Delete()).OnClick(func() {
		defer touch()

		a.dbAskDrop(s, obj)
	})
}

// databaseDialogs draws the object prompts over the window.
func (a *App) databaseDialogs() {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p := a.dbPrompt; p != nil {
		open := true
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
		modal(&open, func() {
			ui.Column().Style(style.Width(360), style.Gap(12)).Children(func() {
				ui.Text(p.title).Style(style.FontSize(15), style.FontWeight(style.Bold))
				name := strings.TrimSpace(p.value)
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.value in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submit := textInput(&p.value).Label(p.label).AutoFocus().Submitted()
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()

						open = false
					})
					// TODO(mygo 1.0): this handler changes submit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					ui.PrimaryButton(locales.Ok()).Disabled(name == "").OnClick(func() {
						defer touch()

						submit = true
					})
				})
				if submit && name != "" {
					open = false
					p.ok(name)
				}
			})
		})
		if !open && a.dbPrompt == p {
			a.dbPrompt = nil
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if q := a.dbQuestion; q != nil {
		open := true
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		modal(&open, func() {
			ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
				ui.Text(q.title).Style(style.FontSize(15), style.FontWeight(style.Bold))
				ui.Text(q.body)
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()

						open = false
					})
					ui.PrimaryButton(locales.Ok()).OnClick(func() {
						defer touch()

						open = false
						q.yes()
					})
				})
			})
		})
		if !open && a.dbQuestion == q {
			a.dbQuestion = nil
		}
	}
}

// dbQuoteName quotes an identifier, or each part of a qualified name, as
// the database's own.
func dbQuoteName(h *config.Host, name string) string {
	if h != nil && h.IsSQLServer() {
		parts := strings.Split(name, ".")
		for i := range parts {
			parts[i] = "[" + strings.ReplaceAll(parts[i], "]", "]]") + "]"
		}
		return strings.Join(parts, ".")
	}
	if h != nil && (h.IsPostgres() || h.IsOracle() || h.IsSQLite() || h.IsPresto()) {
		parts := strings.Split(name, ".")
		for i := range parts {
			parts[i] = `"` + strings.ReplaceAll(parts[i], `"`, `""`) + `"`
		}
		return strings.Join(parts, ".")
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}
