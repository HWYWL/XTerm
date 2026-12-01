package app

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// databaseState is a database tab's SQL console: the query being typed,
// the last result, and the schema browser.
type databaseState struct {
	query       string
	columns     []string
	rows        [][]string
	table       ui.ListState
	row         int
	busy        bool
	message     string
	failed      string
	tables      []string
	views       []string
	collations  int
	users       int
	loaded      bool
	rootOpen    bool
	tablesOpen  bool
	objectsOpen bool
	viewsOpen   bool
	aiOpen      bool
	pct         float32
	selFrom     int
	selTo       int
}

// databaseState makes the console start with a small query and the
// default split between the editor and the result.
func (s *Session) databaseStateInit() {
	if s.dbState.query == "" {
		s.dbState.query = "SELECT 1;"
	}
	if s.dbState.pct == 0 {
		s.dbState.pct = 42
	}
	if !s.dbState.loaded {
		s.dbState.rootOpen, s.dbState.tablesOpen, s.dbState.viewsOpen = true, true, true
	}
}

// connectDatabase opens a MySQL or PostgreSQL database with the host's
// login, then loads the schema browser.
func (a *App) connectDatabase(s *Session, secret string) {
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err = statusConnecting, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	s.databaseStateInit()
	h := *s.Host
	go func() {
		db, err := sql.Open(databaseDriver(&h), databaseDSN(&h, secret))
		if err != nil {
			a.post(func() { s.status, s.err = statusFailed, err })
			return
		}
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			a.post(func() { s.status, s.err = statusFailed, err })
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				db.Close()
				return
			}
			s.db, s.status, s.err = db, statusConnected, nil
			s.ip = h.Addr
			a.noteConnected(s.Host)
			a.dbLoadTables(s)
			a.redraw()
		})
	}()
}

// closeDatabase closes s's database, on its way out.
func (s *Session) closeDatabase() {
	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
}

func databaseDriver(h *config.Host) string {
	if h.IsPostgres() {
		return "pgx"
	}
	return "mysql"
}

func databaseDSN(h *config.Host, secret string) string {
	name := h.DatabaseName()
	addr := net.JoinHostPort(h.Addr, fmt.Sprint(h.DatabasePort()))
	if h.IsMySQL() {
		c := mysql.NewConfig()
		c.User, c.Passwd, c.Net, c.Addr, c.DBName = h.User, secret, "tcp", addr, name
		c.ParseTime = true
		c.MultiStatements = true
		c.Timeout = 12 * time.Second
		return c.FormatDSN()
	}
	if name == "" {
		name = "postgres"
	}
	u := &url.URL{Scheme: "postgres", User: url.UserPassword(h.User, secret), Host: addr, Path: "/" + name}
	q := u.Query()
	q.Set("sslmode", "prefer")
	q.Set("connect_timeout", "12")
	u.RawQuery = q.Encode()
	return u.String()
}

// databaseArea is a database tab: the schema browser, the SQL editor and
// the result grid, with the AI panel beside them when it is open.
func (a *App) databaseArea(c *ui.Context, s *Session) {
	if s.status != statusConnected || s.db == nil {
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			widgets.Muted(c, s.statusText())
			if s.err != nil {
				ui.Text(c, s.err.Error()).TextColor(theme.Danger).Selectable().Wrap()
			}
		})
		return
	}
	if s.dbState.aiOpen {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.databaseConsole(c, s) })
			ui.Column(c).Width(360).MinWidth(260).BorderWidth(0, 0, 0, 1).BorderColor(theme.Border).
				Children(func() {
					ui.Row(c).Padding(4, 8).Justify(ui.End).Children(func() {
						if ui.Button(c, "×").Tooltip(locales.Close()).Clicked() {
							s.dbState.aiOpen = false
						}
					})
					ui.Column(c).Grow(1).MinHeight(0).Children(func() { a.aiPanel(c) })
				})
		})
		return
	}
	a.databaseConsole(c, s)
}

func (a *App) databaseConsole(c *ui.Context, s *Session) {
	st := &s.dbState
	ui.Column(c).Fill().Padding(8, 10).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			a.hostIcon(c, s.Host, 16, theme.Text)
			ui.Text(c, s.Host.Title()).FontSize(12).Bold().SingleLine().MinWidth(0)
			widgets.Muted(c, s.Host.Target()).FontSize(11).SingleLine().MinWidth(0)
			ui.Spacer(c)
			if st.busy {
				ui.Spinner(c).FontSize(13).TextColor(theme.TextMuted)
			}
			run := ui.Button(c, locales.DatabaseRunSelection()).Disabled(st.busy || st.selFrom == st.selTo)
			if run.Clicked() {
				a.dbRun(s)
			}
			if ui.Button(c, locales.Ai()).Clicked() {
				st.aiOpen = !st.aiOpen
			}
		})
		ui.Row(c).Fill().Gap(8).AlignItems(ui.Start).Children(func() {
			// The schema browser.
			ui.Column(c).Width(280).MinWidth(200).FillHeight().Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, locales.DatabaseTables()).FontSize(11).Bold().Grow(1)
					if ui.Button(c, "↻").Tooltip(locales.DatabaseReload()).Clicked() {
						a.dbLoadTables(s)
					}
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Gap(1).Children(func() {
						if !st.loaded {
							widgets.Muted(c, locales.DatabaseLoading()).FontSize(11)
							return
						}
						root := s.Host.DatabaseName()
						if root == "" {
							root = locales.DatabaseDefault()
						}
						treeGroup(c, &st.rootOpen, 0, "server", root, -1, func() {})
						if st.rootOpen {
							treeGroup(c, &st.tablesOpen, 1, "folder", fmt.Sprintf("%s (%d)", locales.DatabaseTables(), len(st.tables)), len(st.tables), func() {})
							if st.tablesOpen {
								for _, table := range st.tables {
									treeLeaf(c, 3, "file-text", table, func() {
										st.query = dbSelectAll(s.Host, table)
										a.dbRun(s)
									})
								}
							}
							treeGroup(c, &st.objectsOpen, 1, "folder", locales.DatabaseServerObjects(), -1, func() {})
							if st.objectsOpen {
								treeLeaf(c, 3, "file-text", fmt.Sprintf("%s (%d)", locales.DatabaseCollations(), st.collations), nil)
								treeLeaf(c, 3, "file-text", fmt.Sprintf("%s (%d)", locales.DatabaseUsers(), st.users), nil)
							}
							treeGroup(c, &st.viewsOpen, 1, "folder", fmt.Sprintf("%s (%d)", locales.DatabaseViews(), len(st.views)), len(st.views), func() {})
							if st.viewsOpen {
								for _, view := range st.views {
									treeLeaf(c, 3, "file-text", view, func() {
										st.query = dbSelectAll(s.Host, view)
										a.dbRun(s)
									})
								}
							}
						}
					})
				})
			})
			// Editor over results.
			ui.Column(c).Grow(1).MinWidth(0).Fill().Children(func() {
				ui.SplitVerticalPercent(c, &st.pct, func() {
					ui.Column(c).Gap(4).Children(func() {
						editor := ui.TextArea(c, &st.query).Font("monospace").Lines(16, 40).FillWidth().FillHeight()
						if from, to := editor.TextSelection(); from != to {
							st.selFrom, st.selTo = from, to
						}
						editor.ContextMenu(func(m *ui.Menu) {
							if m.Item(locales.DatabaseRunSelection()).Disabled(st.selFrom == st.selTo).Chosen() {
								a.dbRun(s)
							}
						})
					})
				}, func() {
					a.dbResult(c, s)
				}).Fill()
			})
		})
	})
}

// treeGroup is a collapsible schema tree row: its chevron, icon, label,
// and count.
func treeGroup(c *ui.Context, open *bool, indent int, icon, label string, count int, toggle func()) {
	row := ui.Row(c).Height(24).Padding(0, 4).Radius(4).Gap(5).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	if row.Hovered() {
		row.Background(theme.SurfaceHover)
	}
	row.Children(func() {
		ui.Spacer(c)
		if indent > 0 {
			ui.Spacer(c).Width(float32(indent * 14))
		}
		name := "chevron-right"
		if *open {
			name = "chevron-down"
		}
		ui.Icon(c, icons.Get(name)).FontSize(10).TextColor(theme.TextMuted).Shrink(0)
		ui.Icon(c, icons.Get(icon)).FontSize(12).TextColor(theme.TextMuted).Shrink(0)
		ui.Text(c, label).FontSize(11.5).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
	})
	if row.Clicked() {
		*open = !*open
		if toggle != nil {
			toggle()
		}
	}
}

// treeLeaf is a table or view in the tree.
func treeLeaf(c *ui.Context, indent int, icon, label string, open func()) {
	row := ui.Row(c).Height(22).Padding(0, 4).Radius(4).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(label)
	if row.Hovered() {
		row.Background(theme.SurfaceHover)
	}
	row.Children(func() {
		ui.Spacer(c).Width(float32(indent * 14))
		ui.Icon(c, icons.Get(icon)).FontSize(11).TextColor(theme.TextMuted).Shrink(0)
		ui.Text(c, label).FontSize(11).SingleLine().Ellipsis("…")
	})
	if open != nil && row.Clicked() {
		open()
	}
}

func (a *App) dbResult(c *ui.Context, s *Session) {
	st := &s.dbState
	ui.Column(c).Fill().Gap(4).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if st.message != "" {
				ui.Text(c, st.message).FontSize(11).TextColor(theme.TextMuted).Shrink(1).MinWidth(0)
			}
			ui.Spacer(c)
			if st.failed != "" {
				ui.Text(c, st.failed).FontSize(11).TextColor(theme.Danger).SingleLine().Ellipsis("…")
			}
		})
		if len(st.columns) == 0 {
			ui.Box(c).Grow(1)
			return
		}
		cols := make([]ui.TableColumn, len(st.columns))
		for i, name := range st.columns {
			cols[i] = ui.TableColumn{ID: fmt.Sprint(i), Title: name, MinWidth: 100}
		}
		st.table.Selected = &st.row
		st.table.Key = func(i int) any { return i }
		ui.Table(c, &st.table, cols, len(st.rows), func(r, col int) {
			val := "NULL"
			if col < len(st.rows[r]) {
				val = st.rows[r][col]
			}
			ui.Text(c, val).Font("monospace").FontSize(11.5).SingleLine().Ellipsis("…")
		}).Grow(1).MinHeight(0)
	})
}

// dbRun runs the console's query on a goroutine and shows its result.
func (a *App) dbRun(s *Session) {
	st := &s.dbState
	if st.busy || s.db == nil || strings.TrimSpace(st.query) == "" {
		return
	}
	st.busy, st.failed = true, ""
	query := strings.TrimSpace(selectedSQL(st))
	if query == "" {
		st.busy = false
		return
	}
	db := s.db
	a.redraw()
	go func() {
		start := time.Now()
		columns, rows, msg, err := dbExecute(context.Background(), db, query)
		a.post(func() {
			st.busy = false
			if err != nil {
				st.failed, st.message, st.columns, st.rows = err.Error(), "", nil, nil
			} else {
				st.columns, st.rows = columns, rows
				st.message = fmt.Sprintf(locales.DatabaseResult(), len(rows), time.Since(start).Round(time.Millisecond))
				if msg != "" {
					st.message = msg
				}
			}
			a.redraw()
		})
	}()
}

// dbExecute runs query, or each statement of it, and returns the last
// result set. Rows are cut at 500 for the grid.
func dbExecute(ctx context.Context, db *sql.DB, query string) ([]string, [][]string, string, error) {
	statements := splitSQL(query)
	var columns []string
	var rows [][]string
	var msg string
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if !dbReturnsRows(stmt) {
			res, err := db.ExecContext(ctx, stmt)
			if err != nil {
				return nil, nil, "", err
			}
			if n, err := res.RowsAffected(); err == nil {
				msg = fmt.Sprintf(locales.DatabaseAffected(), n)
			}
			continue
		}
		res, err := db.QueryContext(ctx, stmt)
		if err != nil {
			return nil, nil, "", err
		}
		columns, rows, err = readDBRows(res, 500)
		res.Close()
		if err != nil {
			return nil, nil, "", err
		}
	}
	if msg == "" && columns == nil {
		msg = locales.DatabaseDone()
	}
	return columns, rows, msg, nil
}

func dbReturnsRows(stmt string) bool {
	word := strings.ToLower(strings.Fields(stmt)[0])
	return word == "select" || word == "show" || word == "explain" || word == "describe" ||
		word == "desc" || word == "with" || word == "values" || word == "table"
}

func readDBRows(rows *sql.Rows, limit int) ([]string, [][]string, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	out := make([][]string, 0, limit)
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for len(out) < limit && rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		line := make([]string, len(cols))
		for i, v := range vals {
			line[i] = dbValue(v)
		}
		out = append(out, line)
	}
	return cols, out, rows.Err()
}

func dbValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	case time.Time:
		return x.Format(time.RFC3339)
	default:
		return fmt.Sprint(x)
	}
}

// splitSQL splits on semicolons outside quotes, comments and dollar quotes.
func selectedSQL(st *databaseState) string {
	runes := []rune(st.query)
	if st.selFrom < 0 || st.selTo <= st.selFrom || st.selFrom >= len(runes) {
		return ""
	}
	return string(runes[st.selFrom:min(st.selTo, len(runes))])
}

func splitSQL(q string) []string {
	var out []string
	start := 0
	quote := byte(0)
	for i := 0; i < len(q); i++ {
		c := q[i]
		if quote != 0 {
			if c == quote {
				if i+1 < len(q) && q[i+1] == quote {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case ';':
			out = append(out, q[start:i])
			start = i + 1
		}
	}
	if s := strings.TrimSpace(q[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

func dbSelectAll(h *config.Host, table string) string {
	if h.IsPostgres() {
		parts := strings.SplitN(table, ".", 2)
		for i := range parts {
			parts[i] = `"` + strings.ReplaceAll(parts[i], `"`, `""`) + `"`
		}
		return "SELECT * FROM " + strings.Join(parts, ".") + " LIMIT 200;"
	}
	return "SELECT * FROM `" + strings.ReplaceAll(table, "`", "``") + "` LIMIT 200;"
}

// dbLoadTables loads the schema browser's tables, views and counts.
func (a *App) dbLoadTables(s *Session) {
	st := &s.dbState
	if s.db == nil {
		return
	}
	db, mysql := s.db, s.Host.IsMySQL()
	go func() {
		tableQ := `SELECT table_name FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema') AND table_type = 'BASE TABLE' ORDER BY 1`
		viewQ := `SELECT table_name FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema') AND table_type = 'VIEW' ORDER BY 1`
		collationQ, userQ := `SELECT count(*) FROM pg_collation`, `SELECT count(*) FROM pg_roles`
		if mysql {
			tableQ = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY 1`
			viewQ = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'VIEW' ORDER BY 1`
			collationQ, userQ = `SELECT count(*) FROM information_schema.collations`, `SELECT count(*) FROM mysql.user`
		}
		var tables, views []string
		collations, users := 0, 0
		readList := func(q string) []string {
			res, err := db.QueryContext(context.Background(), q)
			if err != nil {
				return nil
			}
			defer res.Close()
			var out []string
			for res.Next() {
				var name string
				if res.Scan(&name) == nil {
					out = append(out, name)
				}
			}
			return out
		}
		readCount := func(q string) int {
			var n int
			_ = db.QueryRowContext(context.Background(), q).Scan(&n)
			return n
		}
		tables = readList(tableQ)
		views = readList(viewQ)
		collations = readCount(collationQ)
		users = readCount(userQ)
		a.post(func() {
			st.tables, st.views = tables, views
			st.collations, st.users, st.loaded = collations, users, true
			a.redraw()
		})
	}()
}

// databasePanel is the System page of a database tab: the server, its
// database and the connection state.
func (a *App) databasePanel(c *ui.Context, s *Session) {
	ui.Column(c).FillWidth().Padding(10, 10, 8, 10).Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			a.hostIcon(c, s.Host, 16, theme.Text)
			ui.Text(c, s.Host.Title()).FontSize(12).Bold().SingleLine()
		})
		widgets.Muted(c, s.Host.Target()).FontSize(11).SingleLine()
		widgets.Muted(c, s.Host.DatabaseName()).FontSize(11).SingleLine()
		if s.err != nil {
			ui.Text(c, s.err.Error()).FontSize(11).TextColor(theme.Danger).Wrap()
		}
	})
}
