package app

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"finallyshell/internal/config"
	_ "finallyshell/internal/hive"
	_ "finallyshell/internal/presto"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/sijms/go-ora/v2"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// dbDialect is how a database engine spells its SQL and reads its catalog.
type dbDialect uint8

const (
	dbMySQLDialect dbDialect = iota
	dbPostgresDialect
	dbSQLServerDialect
	dbOracleDialect
	dbSQLiteDialect
	dbPrestoDialect
	dbHiveDialect
)

// dbEngineLabel is the engine's name as the editor lists it.
func dbEngineLabel(h *config.Host) string {
	if h == nil {
		return ""
	}
	switch h.Protocol {
	case config.ProtocolTiDB:
		return locales.DatabaseKindTiDB()
	case config.ProtocolOceanBase:
		return locales.DatabaseKindOceanBase()
	case config.ProtocolPostgres:
		return locales.DatabaseKindPostgres()
	case config.ProtocolSQLServer:
		return locales.DatabaseKindSQLServer()
	case config.ProtocolOracle:
		return locales.DatabaseKindOracle()
	case config.ProtocolSQLite:
		return locales.DatabaseKindSQLite()
	case config.ProtocolPresto:
		return locales.DatabaseKindPresto()
	case config.ProtocolHive:
		return locales.DatabaseKindHive()
	case config.ProtocolMongo:
		return locales.DatabaseKindMongo()
	default:
		return locales.DatabaseKindMySQL()
	}
}

func dbDialectOf(h *config.Host) dbDialect {
	switch {
	case h.IsPostgres():
		return dbPostgresDialect
	case h.IsSQLServer():
		return dbSQLServerDialect
	case h.IsOracle():
		return dbOracleDialect
	case h.IsSQLite():
		return dbSQLiteDialect
	case h.IsPresto():
		return dbPrestoDialect
	case h.IsHive():
		return dbHiveDialect
	default:
		return dbMySQLDialect
	}
}

// dbColumn is a table's column in the schema browser: its name, its type
// as the server spells it and whether it is the primary key.
type dbColumn struct {
	name    string
	typ     string
	pk      bool
	notNull bool
	comment string
}

// dbTableColumns are the columns of a table, loaded when the table opens
// in the schema browser.
type dbTableColumns struct {
	loading bool
	loaded  bool
	err     string
	cols    []dbColumn
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// dbQuery is a query tab: the SQL being typed, its result, and the last
// execution's state.
type dbQuery struct {
	name string
	code *editor.State

	columns []string
	types   []string
	rows    [][]string
	row     int

	message string
	failed  string
	busy    bool
	elapsed time.Duration

	executed  int
	total     int
	exporting bool

	limit      int // 0 uses the setting, -1 all rows
	truncated  bool
	lastQuery  string
	limitEdit  bool
	limitDraft string
	limitErr   string
	object     *dbObject

	filter   string
	filterOn bool

	explainColumns []string
	explainTypes   []string
	explainRows    [][]string
	explainFailed  string

	list        ui.ListState
	explainList ui.ListState

	cancel context.CancelFunc
}

// newDBQuery makes a query tab editing text.
func newDBQuery(name, text string) *dbQuery {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageNamed("sql"))
	return &dbQuery{
		name: name,
		row:  -1,
		code: &editor.State{
			Buffer:    buf,
			Font:      codeFont,
			Label:     name,
			NoFolding: true,
			Bindings:  []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyEnter, Command: editor.NoCommand}},
		},
	}
}

// databaseState is a database tab's SQL console: the schema browser, the
// query tabs, and which of each is showing.
type databaseState struct {
	loaded        bool
	database      string
	schema        string
	databases     []string
	tableComments map[string]string
	secret        string
	switching     bool
	selectErr     string
	tables        []string
	views         []string
	procedures    []string
	users         []string

	// Presto's catalog holds schemas, and each schema its tables and views;
	// the flattened tables keep their schema for the tree and the editor.
	schemas          []string
	schemaTables     map[string][]string
	schemaViews      map[string][]string
	schemaOpen       map[string]bool
	schemaTablesOpen map[string]bool
	schemaViewsOpen  map[string]bool

	tableColumns map[string]*dbTableColumns
	tableIndexes map[string][]string
	expanded     map[string]bool
	routineTypes map[string]dbObjectKind
	activeTable  string

	search       string
	rootOpen     bool
	dbOpen       bool
	tablesOpen   bool
	viewsOpen    bool
	routinesOpen bool
	usersOpen    bool

	queries []*dbQuery
	active  int
	focus   bool

	queriesLoaded bool
	queriesSaved  string
	queriesSeen   string
	queriesAt     time.Time

	pct       float32
	resultTab int
	cursorRow int
	cursorCol int
	// selAnchor is the row a range of selected rows starts at; the range
	// runs from it to the result's selected row, q.row. A cell is selected
	// instead when both are the same row and cursorCol is not -1.
	selAnchor int
	// dragRow is the row number being dragged, with dragActive telling a
	// drag from a still pointer, and dragDy how far it moved down.
	dragActive bool
	dragRow    int
	dragDy     float32
	gridWidth  float32
	gridTries  int

	aiOpen bool
	aiPct  float32

	mongo           *mongo.Client
	mongoDB         string
	mongoBusy       bool
	monitor         dbMonitor
	monitorReady    bool
	monitorBusy     bool
	monitorErr      string
	monitorNext     time.Time
	monitorPrevAt   time.Time
	monitorPrevQ    uint64
	monitorPrevC    uint64
	monitorPrevR    uint64
	monitorPrevSlow uint64
	monitorHistory  []float64
}

// databaseStateInit makes a database tab start with one query and the
// schema browser open to its tables.
func (s *Session) databaseStateInit() {
	st := &s.dbState
	if st.pct == 0 {
		st.pct = 70
	}
	if st.aiPct == 0 {
		st.aiPct = 68
	}
	if st.tableColumns == nil {
		st.tableColumns = map[string]*dbTableColumns{}
	}
	if st.tableComments == nil {
		st.tableComments = map[string]string{}
	}
	if st.tableIndexes == nil {
		st.tableIndexes = map[string][]string{}
	}
	if st.expanded == nil {
		st.expanded = map[string]bool{}
	}
	if st.routineTypes == nil {
		st.routineTypes = map[string]dbObjectKind{}
	}
	if st.schemaTables == nil {
		st.schemaTables = map[string][]string{}
	}
	if st.schemaViews == nil {
		st.schemaViews = map[string][]string{}
	}
	if st.schemaOpen == nil {
		st.schemaOpen = map[string]bool{}
	}
	if st.schemaTablesOpen == nil {
		st.schemaTablesOpen = map[string]bool{}
	}
	if st.schemaViewsOpen == nil {
		st.schemaViewsOpen = map[string]bool{}
	}
	if len(st.queries) == 0 {
		st.queries = []*dbQuery{newDBQuery(fmt.Sprintf(locales.DatabaseQuery(), 1), "SELECT 1;")}
		st.active = 0
	}
	if st.cursorRow == 0 && st.cursorCol == 0 {
		st.cursorRow, st.cursorCol = -1, -1
	}
	if !st.loaded {
		st.rootOpen, st.dbOpen, st.tablesOpen, st.viewsOpen = true, true, true, true
	}
}

// resetGridSelection chooses row of the result grid and drops any range
// or cell selection and drag.
func (st *databaseState) resetGridSelection(row int) {
	st.cursorRow, st.cursorCol = row, -1
	st.selAnchor = row
	st.dragActive = false
	st.dragDy = 0
}

// defaultDatabaseRows is how many rows the console shows when neither
// the tab nor the settings say.
const defaultDatabaseRows = 500

// dbRowLimit is q's page size: its own, else the setting's, else 500.
// -1 shows every row.
func (a *App) dbRowLimit(q *dbQuery) int {
	if q != nil && q.limit != 0 {
		return q.limit
	}
	return a.dbDefaultRowLimit()
}

// dbDefaultRowLimit is the page size the settings choose: 500 unless the
// user set another, or -1 for every row.
func (a *App) dbDefaultRowLimit() int {
	n := a.settings.DatabaseRowLimit
	switch {
	case n == 0:
		return defaultDatabaseRows
	case n < 0:
		return -1
	default:
		return n
	}
}

// dbCurrentDatabase is the database the console is on: the one chosen
// here, else the host's own.
func (s *Session) dbCurrentDatabase() string {
	if s.dbState.database != "" {
		return s.dbState.database
	}
	return s.Host.DatabaseName()
}

// currentQuery is the query tab on screen, or nil.
func (st *databaseState) currentQuery() *dbQuery {
	if st.active >= 0 && st.active < len(st.queries) {
		return st.queries[st.active]
	}
	return nil
}

// queryTable is the table columns of table, made on first use.
func (st *databaseState) queryTable(table string) *dbTableColumns {
	info := st.tableColumns[table]
	if info == nil {
		info = &dbTableColumns{}
		st.tableColumns[table] = info
	}
	return info
}

// restoreDBQueries gives the session the query tabs it had when the app
// last quit, as this device's databasequeries.json kept them.
func (a *App) restoreDBQueries(s *Session) {
	st := &s.dbState
	if st.queriesLoaded || s.Host == nil {
		return
	}
	st.queriesLoaded = true
	saved, err := config.LoadDatabaseQueries()
	if err != nil {
		st.queriesSaved = dbQueriesSignature(st)
		st.queriesSeen = st.queriesSaved
		return
	}
	entry, ok := saved[s.Host.ID]
	if ok && len(entry.Tabs) > 0 {
		tabs := make([]*dbQuery, 0, len(entry.Tabs))
		for i, tab := range entry.Tabs {
			name := tab.Name
			if name == "" {
				name = fmt.Sprintf(locales.DatabaseQuery(), i+1)
			}
			q := newDBQuery(name, tab.SQL)
			q.limit = tab.Limit
			if tab.ObjectName != "" {
				q.object = &dbObject{kind: dbObjectKind(tab.ObjectKind), name: tab.ObjectName}
			}
			tabs = append(tabs, q)
		}
		st.queries = tabs
		st.active = min(max(entry.Active, 0), len(tabs)-1)
	}
	st.queriesSaved = dbQueriesSignature(st)
	st.queriesSeen = st.queriesSaved
}

// dbQueriesSignature changes when any of the tabs' SQL, names or choices
// do, which is when they are worth saving.
func dbQueriesSignature(st *databaseState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d", st.active)
	for _, q := range st.queries {
		kind, name := 0, ""
		if q.object != nil {
			kind, name = int(q.object.kind), q.object.name
		}
		fmt.Fprintf(&b, "|%s|%d|%d|%d|%s", q.name, q.limit, q.code.Buffer.Version(), kind, name)
	}
	return b.String()
}

// saveDBQueriesAtRest saves the session's tabs once typing has rested,
// and asks for the frame that does while it waits.
func (a *App) saveDBQueriesAtRest(s *Session) {
	c := ui.Current()
	st := &s.dbState
	if !st.queriesLoaded {
		return
	}
	sig := dbQueriesSignature(st)
	if sig == st.queriesSaved {
		return
	}
	if sig != st.queriesSeen {
		st.queriesSeen = sig
		st.queriesAt = c.Now()
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second)
		return
	}
	if c.Now().Sub(st.queriesAt) < time.Second {
		return
	}
	a.saveDBQueries(s)
}

// saveDBQueries writes this session's tabs for the host, keeping the
// other hosts' tabs.
func (a *App) saveDBQueries(s *Session) {
	if s == nil || s.Host == nil || len(s.dbState.queries) == 0 {
		return
	}
	saved, err := config.LoadDatabaseQueries()
	if err != nil {
		saved = map[string]config.DatabaseQueryTabs{}
	}
	entry := config.DatabaseQueryTabs{Active: s.dbState.active}
	for _, q := range s.dbState.queries {
		tab := config.DatabaseQueryTab{
			Name:  q.name,
			SQL:   q.code.Buffer.String(),
			Limit: q.limit,
		}
		if q.object != nil {
			tab.ObjectKind, tab.ObjectName = int(q.object.kind), q.object.name
		}
		entry.Tabs = append(entry.Tabs, tab)
	}
	saved[s.Host.ID] = entry
	if err := config.SaveDatabaseQueries(saved); err != nil {
		return
	}
	s.dbState.queriesSaved = dbQueriesSignature(&s.dbState)
	s.dbState.queriesSeen = s.dbState.queriesSaved
}

// connectDatabase opens a database with the host's login, then loads the
// schema browser.
func (a *App) connectDatabase(s *Session, secret string) {
	if s.Host.IsMongo() {
		a.connectMongo(s, secret)
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err = statusConnecting, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	s.databaseStateInit()
	a.restoreDBQueries(s)
	s.dbState.secret = secret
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
			s.dbState.monitorReady = true
			s.ip = h.Addr
			a.noteConnected(s.Host)
			a.setLeftPage(leftSystem)
			a.dbLoadTables(s)
			a.redraw()
		})
	}()
}

// closeDatabase closes s's database, on its way out.
func (s *Session) closeDatabase() {
	if s.dbState.mongo != nil {
		_ = s.dbState.mongo.Disconnect(context.Background())
		s.dbState.mongo = nil
	}
	for _, q := range s.dbState.queries {
		if q.cancel != nil {
			q.cancel()
			q.cancel = nil
		}
	}
	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
}

func databaseDriver(h *config.Host) string {
	switch {
	case h.IsPostgres():
		return "pgx"
	case h.IsSQLServer():
		return "sqlserver"
	case h.IsOracle():
		return "oracle"
	case h.IsSQLite():
		return "sqlite3"
	case h.IsPresto():
		return "presto"
	case h.IsHive():
		return "hive"
	case h.IsMongo():
		return "mongodb"
	default:
		return "mysql"
	}
}

// dbExtraParams are the host's optional connection parameters, as the
// user typed them: key=value pairs joined by &, also accepted with a
// leading ?.
func dbExtraParams(h *config.Host) url.Values {
	raw := strings.TrimSpace(h.DatabaseParams())
	raw = strings.TrimPrefix(raw, "?")
	if raw == "" {
		return nil
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		// A JDBC-style semicolon separator is close enough to &.
		values, err = url.ParseQuery(strings.ReplaceAll(raw, ";", "&"))
		if err != nil {
			return nil
		}
	}
	return values
}

// dbMergeParams adds the user's parameters over the ones the console
// sets, so that they can choose another sslmode or authSource.
func dbMergeParams(q, extra url.Values) {
	for key, values := range extra {
		q.Del(key)
		for _, value := range values {
			q.Add(key, value)
		}
	}
}

func databaseDSN(h *config.Host, secret string) string {
	name := h.DatabaseName()
	addr := net.JoinHostPort(h.Addr, fmt.Sprint(h.DatabasePort()))
	switch {
	case h.IsMySQL():
		c := mysql.NewConfig()
		c.User, c.Passwd, c.Net, c.Addr, c.DBName = h.User, secret, "tcp", addr, name
		c.ParseTime = true
		c.MultiStatements = true
		c.Timeout = 12 * time.Second
		if extra := dbExtraParams(h); len(extra) > 0 {
			c.Params = map[string]string{}
			for key, values := range extra {
				if len(values) > 0 {
					c.Params[key] = values[len(values)-1]
				}
			}
		}
		return c.FormatDSN()
	case h.IsSQLServer():
		u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(h.User, secret), Host: addr}
		q := u.Query()
		if name != "" {
			q.Set("database", name)
		}
		q.Set("encrypt", "disable")
		q.Set("connection timeout", "12")
		dbMergeParams(q, dbExtraParams(h))
		u.RawQuery = q.Encode()
		return u.String()
	case h.IsOracle():
		dsn := "oracle://" + url.QueryEscape(h.User)
		if secret != "" {
			dsn += ":" + url.QueryEscape(secret)
		}
		dsn += "@" + addr
		if name != "" {
			dsn += "/" + url.PathEscape(name)
		}
		if extra := dbExtraParams(h); len(extra) > 0 {
			dsn += "?" + extra.Encode()
		}
		return dsn
	case h.IsSQLite():
		return sqliteDSN(name, dbExtraParams(h))
	case h.IsPresto():
		u := &url.URL{Scheme: "http", User: url.UserPassword(h.User, secret), Host: addr}
		q := u.Query()
		// The field is catalog/schema, as the JDBC URL's path is.
		if name != "" {
			catalog, schema, _ := strings.Cut(name, "/")
			q.Set("catalog", catalog)
			if schema != "" {
				q.Set("schema", schema)
			}
		}
		dbMergeParams(q, dbExtraParams(h))
		u.RawQuery = q.Encode()
		return u.String()
	case h.IsHive():
		u := &url.URL{Scheme: "hive", User: url.UserPassword(h.User, secret), Host: addr}
		if name != "" {
			u.Path = "/" + name
		}
		q := u.Query()
		dbMergeParams(q, dbExtraParams(h))
		u.RawQuery = q.Encode()
		return u.String()
	case h.IsMongo():
		return mongoDSN(h, secret)
	default:
		u := &url.URL{Scheme: "postgres", User: url.UserPassword(h.User, secret), Host: addr}
		if name != "" {
			u.Path = "/" + name
		}
		q := u.Query()
		q.Set("sslmode", "prefer")
		q.Set("connect_timeout", "12")
		dbMergeParams(q, dbExtraParams(h))
		u.RawQuery = q.Encode()
		return u.String()
	}
}

// sqliteDSN is SQLite's DSN: a file: URI with the pragmas that keep a
// large file quick. The page cache is SQLite's own 2 MB by default, which
// a big file thrashes; the console gives it 64 MB instead, and keeps
// temporary tables and sorts in memory. The user's parameters come last,
// so they can override any of these, and a name that is already a file:
// URI keeps its own parameters too.
func sqliteDSN(name string, extra url.Values) string {
	uri := strings.TrimSpace(name)
	if uri == "" {
		uri = ":memory:"
	}
	if !strings.HasPrefix(uri, "file:") {
		uri = "file:" + sqlitePath(uri)
	}
	base, raw, _ := strings.Cut(uri, "?")
	params, err := url.ParseQuery(raw)
	if err != nil {
		params = url.Values{}
	}
	if base == "file::memory:" {
		// The console's pooled connections must see one in-memory database.
		if params.Get("cache") == "" {
			params.Set("cache", "shared")
		}
	}
	for _, pragma := range []string{
		"busy_timeout(10000)",
		"cache_size(-65536)",
		"temp_store(MEMORY)",
	} {
		params.Add("_pragma", pragma)
	}
	dbMergeParams(params, extra)
	return base + "?" + params.Encode()
}

// sqlitePath spells a filesystem path as the path of a file: URI.
// Separators become /, and %, ? and # are escaped so that they are not
// read as part of the URI's query or fragment instead of the file name.
func sqlitePath(name string) string {
	path := strings.ReplaceAll(name, `\`, `/`)
	path = strings.ReplaceAll(path, "%", "%25")
	path = strings.ReplaceAll(path, "?", "%3F")
	return strings.ReplaceAll(path, "#", "%23")
}

// dbRun runs the current tab's query, or its selection, on a goroutine.
func (a *App) dbRun(s *Session) {
	st := &s.dbState
	if st.mongo != nil {
		a.dbRunMongo(s)
		return
	}
	q := st.currentQuery()
	if q == nil || q.busy || s.db == nil {
		return
	}
	text := q.code.Buffer.String()
	query := strings.TrimSpace(q.code.SelectedText())
	if query == "" {
		query = dbStatementAt(text, q.code.Cursor())
	}
	if query == "" {
		return
	}
	a.dbRunQuery(s, q, query, len(splitSQL(text)))
}

// dbRequery runs the tab's last query again, for a new page size.
func (a *App) dbRequery(s *Session, q *dbQuery) {
	if q == nil || q.busy || q.lastQuery == "" || !dbReadOnly(q.lastQuery) {
		return
	}
	a.dbRunQuery(s, q, q.lastQuery, q.total)
}

// dbRunQuery runs query for q on a goroutine, with the tab's page size.
func (a *App) dbRunQuery(s *Session, q *dbQuery, query string, total int) {
	if q.busy || s.db == nil {
		return
	}
	limit := a.dbRowLimit(q)
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	q.busy, q.failed, q.message = true, "", ""
	q.truncated, q.limitEdit = false, false
	q.executed, q.total = len(splitSQL(query)), total
	db := s.db
	a.redraw()
	go func() {
		start := time.Now()
		columns, types, rows, msg, truncated, err := dbExecuteLimit(ctx, db, query, limit)
		elapsed := time.Since(start)
		a.post(func() {
			q.busy = false
			q.cancel = nil
			q.elapsed = elapsed
			q.truncated = truncated
			if err != nil {
				q.failed, q.message, q.lastQuery = err.Error(), "", ""
				q.columns, q.types, q.rows = nil, nil, nil
				if s.dbState.currentQuery() == q {
					s.dbState.resultTab = 1
				}
			} else {
				q.lastQuery = query
				q.columns, q.types, q.rows = columns, types, rows
				// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
				q.list = ui.ListState{}
				q.message = fmt.Sprintf(locales.DatabaseResult(), len(rows), elapsed.Round(time.Millisecond))
				if msg != "" {
					q.message = msg
				}
				if len(columns) > 0 {
					if s.dbState.currentQuery() == q {
						s.dbState.resultTab = 0
					}
					if q.row < 0 || q.row >= len(rows) {
						q.row = 0
					}
					if s.dbState.currentQuery() == q {
						s.dbState.resetGridSelection(q.row)
					}
				} else if s.dbState.currentQuery() == q {
					s.dbState.resultTab = 1
				}
			}
			a.redraw()
		})
	}()
}

// dbExplain runs EXPLAIN on the tab's query, or its selection, and shows
// its plan in the result pane.
func (a *App) dbExplain(s *Session) {
	st := &s.dbState
	if st.mongo != nil {
		q := st.currentQuery()
		if q != nil {
			q.failed, q.message = "MongoDB 不支持执行计划", ""
			st.resultTab = 1
			a.redraw()
		}
		return
	}
	q := st.currentQuery()
	if q == nil || q.busy || s.db == nil {
		return
	}
	text := q.code.Buffer.String()
	query := strings.TrimSpace(q.code.SelectedText())
	if query == "" {
		query = dbStatementAt(text, q.code.Cursor())
	}
	stmts := splitSQL(query)
	if len(stmts) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	q.busy = true
	q.explainFailed = ""
	st.resultTab = 2
	db := s.db
	a.redraw()
	go func() {
		columns, types, rows, _, err := dbExecute(ctx, db, "EXPLAIN "+strings.TrimSpace(stmts[0]))
		a.post(func() {
			q.busy = false
			q.cancel = nil
			if err != nil {
				q.explainFailed, q.explainColumns, q.explainRows = err.Error(), nil, nil
			} else {
				q.explainColumns, q.explainTypes, q.explainRows = columns, types, rows
				// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
				q.explainList = ui.ListState{}
			}
			a.redraw()
		})
	}()
}

// dbAddQuery adds a query tab and focuses it.
func (a *App) dbAddQuery(s *Session) {
	st := &s.dbState
	name := fmt.Sprintf(locales.DatabaseQuery(), dbNextQuery(st))
	st.queries = append(st.queries, newDBQuery(name, ""))
	st.active = len(st.queries) - 1
	st.focus = true
	st.resultTab = 0
	st.resetGridSelection(0)
}

// dbNextQuery is the number of the next query tab, the least unused.
func dbNextQuery(st *databaseState) int {
	used := map[int]bool{}
	for _, q := range st.queries {
		var n int
		if _, err := fmt.Sscanf(q.name, locales.DatabaseQuery(), &n); err == nil {
			used[n] = true
		}
	}
	for n := 1; ; n++ {
		if !used[n] {
			return n
		}
	}
}

// dbCloseQuery closes a query tab, leaving a blank one when it was the
// last.
func (a *App) dbCloseQuery(s *Session, i int) {
	st := &s.dbState
	if i < 0 || i >= len(st.queries) {
		return
	}
	if q := st.queries[i]; q.cancel != nil {
		q.cancel()
	}
	st.queries = append(st.queries[:i], st.queries[i+1:]...)
	if len(st.queries) == 0 {
		st.queries = []*dbQuery{newDBQuery(fmt.Sprintf(locales.DatabaseQuery(), 1), "")}
		st.active = 0
		return
	}
	switch {
	case st.active > i:
		st.active--
	case st.active >= len(st.queries):
		st.active = len(st.queries) - 1
	}
}

// dbCloseOtherQueries closes every query tab but i.
func (a *App) dbCloseOtherQueries(s *Session, i int) {
	st := &s.dbState
	if i < 0 || i >= len(st.queries) {
		return
	}
	for j, q := range st.queries {
		if j != i && q.cancel != nil {
			q.cancel()
		}
	}
	keep := st.queries[i]
	st.queries = []*dbQuery{keep}
	st.active = 0
	st.resultTab = 0
	st.resetGridSelection(keep.row)
}

// dbCloseAllQueries closes every query tab, leaving a new empty one.
func (a *App) dbCloseAllQueries(s *Session) {
	st := &s.dbState
	for _, q := range st.queries {
		if q.cancel != nil {
			q.cancel()
		}
	}
	st.queries = []*dbQuery{newDBQuery(fmt.Sprintf(locales.DatabaseQuery(), 1), "")}
	st.active = 0
	st.resultTab = 0
	st.resetGridSelection(0)
}

// dbOpenTable opens table in its query tab, or in the current one when it
// is still blank, and runs SELECT *.
func (a *App) dbOpenTable(s *Session, table string) {
	st := &s.dbState
	st.activeTable = table
	st.resetGridSelection(0)
	if st.mongo != nil {
		name := fmt.Sprintf("%s · %s", table, locales.DatabaseQueryWord())
		for i, q := range st.queries {
			if q.name == name {
				st.active = i
				st.focus = true
				a.dbRun(s)
				return
			}
		}
		q := st.currentQuery()
		if q == nil || !dbPristineQuery(q) {
			a.dbAddQuery(s)
			q = st.currentQuery()
		}
		q.name = name
		q.code.Label = name
		q.code.Buffer.Set("{}")
		q.columns, q.types, q.rows, q.failed, q.message = nil, nil, nil, "", ""
		st.focus, st.resultTab = true, 0
		a.dbRun(s)
		return
	}
	a.dbLoadColumns(s, table)
	name := fmt.Sprintf("%s · %s", table, locales.DatabaseQueryWord())
	for i, q := range st.queries {
		if q.name == name {
			st.active = i
			st.focus = true
			st.resultTab = 0
			a.dbRun(s)
			return
		}
	}
	q := st.currentQuery()
	if q == nil || !dbPristineQuery(q) {
		a.dbAddQuery(s)
		q = st.currentQuery()
	}
	q.name = name
	q.code.Label = q.name
	q.code.Buffer.Set(dbSelectAll(s.Host, table))
	q.failed, q.message = "", ""
	st.focus = true
	st.resultTab = 0
	a.dbRun(s)
}

// dbPristineQuery tells whether q holds nothing of the user's yet.
func dbPristineQuery(q *dbQuery) bool {
	text := strings.TrimSpace(q.code.Buffer.String())
	return text == "" || text == "SELECT 1;" || text == "SELECT 1"
}

// dbOpenRoutine shows a procedure's or function's definition in a query
// tab, as the editor can then copy or change it.
func (a *App) dbOpenRoutine(s *Session, routine string) {
	st := &s.dbState
	name := fmt.Sprintf("%s · %s", routine, locales.DatabaseStoredProcedures())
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
	q.object = &dbObject{kind: routineKindOf(st, routine), name: routine}
	q.code.Buffer.Set("-- " + locales.DatabaseLoading() + "\n")
	q.columns, q.types, q.rows = nil, nil, nil
	q.failed, q.message = "", ""
	st.focus, st.resultTab = true, 0
	a.redraw()
	db, dialect := s.db, dbDialectOf(s.Host)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ddl, err := dbRoutineDefinition(ctx, db, dialect, routine)
		a.post(func() {
			if err != nil {
				q.failed = err.Error()
				q.code.Buffer.Set("-- " + err.Error() + "\n")
			} else {
				q.code.Buffer.Set(ddl)
				q.message = fmt.Sprintf(locales.DatabaseRoutineLoaded(), routine)
			}
			a.redraw()
		})
	}()
}

// dbRoutineDefinition reads the CREATE statement of a procedure or
// function: SHOW CREATE in MySQL, pg_get_functiondef in PostgreSQL,
// OBJECT_DEFINITION in SQL Server and USER_SOURCE in Oracle.
func dbRoutineDefinition(ctx context.Context, db *sql.DB, dialect dbDialect, routine string) (string, error) {
	switch dialect {
	case dbMySQLDialect:
		var last error
		for _, kind := range []string{"PROCEDURE", "FUNCTION"} {
			cols, _, rows, _, err := dbExecute(ctx, db,
				"SHOW CREATE "+kind+" `"+strings.ReplaceAll(routine, "`", "``")+"`")
			if err != nil {
				last = err
				continue
			}
			for i, col := range cols {
				if !strings.Contains(strings.ToLower(col), "create") {
					continue
				}
				if len(rows) > 0 && i < len(rows[0]) {
					return rows[0][i], nil
				}
			}
		}
		if last == nil {
			last = fmt.Errorf(locales.DatabaseRoutineMissing(), routine)
		}
		return "", last
	case dbSQLServerDialect:
		var def sql.NullString
		if err := db.QueryRowContext(ctx,
			`SELECT OBJECT_DEFINITION(OBJECT_ID('`+strings.ReplaceAll(routine, "'", "''")+`'))`).Scan(&def); err != nil {
			return "", err
		}
		if !def.Valid || strings.TrimSpace(def.String) == "" {
			return "", fmt.Errorf(locales.DatabaseRoutineMissing(), routine)
		}
		return def.String, nil
	case dbOracleDialect:
		rows, err := db.QueryContext(ctx,
			`SELECT TEXT FROM USER_SOURCE WHERE NAME = '`+strings.ReplaceAll(routine, "'", "''")+`'
			   AND TYPE IN ('PROCEDURE','FUNCTION') ORDER BY LINE`)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var parts []string
		for rows.Next() {
			var line sql.NullString
			if rows.Scan(&line) != nil {
				continue
			}
			parts = append(parts, line.String)
		}
		if len(parts) == 0 {
			return "", fmt.Errorf(locales.DatabaseRoutineMissing(), routine)
		}
		return strings.Join(parts, "\n"), nil
	default:
		rows, err := db.QueryContext(ctx,
			`SELECT pg_get_functiondef(p.oid)
			   FROM pg_catalog.pg_proc p
			   JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
			  WHERE p.proname = $1 AND n.nspname NOT IN ('pg_catalog','information_schema')
			  ORDER BY n.nspname, p.oid`, routine)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var parts []string
		for rows.Next() {
			var ddl string
			if err := rows.Scan(&ddl); err != nil {
				return "", err
			}
			parts = append(parts, strings.TrimRight(ddl, "\n"))
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		if len(parts) == 0 {
			return "", fmt.Errorf(locales.DatabaseRoutineMissing(), routine)
		}
		return strings.Join(parts, "\n\n"), nil
	}
}

// dbReload clears the schema and loads it again.
func (a *App) dbReload(s *Session) {
	st := &s.dbState
	st.loaded = false
	st.tableColumns = map[string]*dbTableColumns{}
	st.expanded = map[string]bool{}
	a.dbLoadTables(s)
	a.redraw()
}

// newDatabaseConnection opens the connection editor on a new database.
func (a *App) newDatabaseConnection() {
	if a.windowOpen(WindowEditor) {
		a.plat.FocusWindow(WindowEditor)
		return
	}
	a.openEditor(nil, WindowMain)
	a.editor.protocol, a.editor.nav.Page = editorDatabase, editorDatabase
	a.editor.port = "3306"
}

// dbExport writes the result to a CSV file the user chooses, off the UI
// thread: the dialog and the write both wait.
func (a *App) dbExport(s *Session, q *dbQuery) {
	if q.exporting || q.busy || len(q.columns) == 0 {
		return
	}
	rows := q.rows
	if strings.TrimSpace(q.filter) != "" {
		rows = dbFilterRows(q.rows, q.filter)
	}
	if len(rows) == 0 {
		return
	}
	columns := append([]string(nil), q.columns...)
	rows = append([][]string(nil), rows...)
	truncated := q.truncated
	allQuery := q.lastQuery
	filter := q.filter
	db := s.db
	mongoClient, mongoDB, collection := s.dbState.mongo, s.dbState.database, s.dbState.activeTable
	name := q.name
	if i := strings.Index(name, " · "); i > 0 {
		name = name[:i]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, name)
	if name == "" {
		name = "result"
	}
	q.exporting = true
	a.redraw()
	go func() {
		path, err := a.plat.SaveFile(WindowMain, locales.DatabaseExport(),
			filepath.Join(a.plat.DownloadsDir(), name+".csv"), locales.CsvFiles(), []string{"csv"})
		exported := rows
		exportColumns := columns
		// The grid kept only its page: ask again for every row the query
		// returns before writing the file.
		if err == nil && path != "" && truncated && allQuery != "" && mongoClient != nil {
			cols, all, _, qerr := dbMongoFind(context.Background(), mongoClient, mongoDB, collection, allQuery, 0)
			if qerr != nil {
				err = qerr
			} else {
				exported, exportColumns = all, cols
			}
		}
		if err == nil && path != "" && truncated && allQuery != "" && db != nil && dbReadOnly(allQuery) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			cols, _, all, _, _, qerr := dbExecuteLimit(ctx, db, allQuery, 0)
			cancel()
			if qerr != nil {
				err = qerr
			} else {
				exported, exportColumns = all, cols
				if strings.TrimSpace(filter) != "" {
					exported = dbFilterRows(exported, filter)
				}
			}
		}
		if err == nil && path != "" {
			err = writeCSV(path, exportColumns, exported)
		}
		a.post(func() {
			q.exporting = false
			switch {
			case err != nil:
				a.notify(fmt.Sprintf(locales.DatabaseExportFailed(), err.Error()))
			case path != "":
				a.notify(fmt.Sprintf(locales.DatabaseExported(), len(exported)))
			}
			a.redraw()
		})
	}()
}

// writeCSV writes columns and rows to path, with a BOM for spreadsheets
// that read UTF-8 only when it is there.
func writeCSV(path string, columns []string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(f)
	_ = w.Write(columns)
	for _, row := range rows {
		_ = w.Write(row)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// dbComplete offers the server's tables and columns where the caret is,
// for the editor's completion list.
func (a *App) dbComplete(s *Session, q *dbQuery, req editor.CompletionRequest) {
	items := dbCompletionItems(s, q.code.Buffer.String(), req.Offset, req.Prefix)
	if len(items) == 0 {
		return
	}
	if len(items) > 400 {
		items = items[:400]
	}
	q.code.ShowCompletions(req.Offset-len(req.Prefix), items)
}

// dbCompletionItems is the completions at offset in text: a table's
// columns after table., else the tables, views and the columns they have.
func dbCompletionItems(s *Session, text string, offset int, prefix string) []editor.Completion {
	st := &s.dbState
	if !st.loaded {
		return nil
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	var items []editor.Completion
	if table := dbQualifierAt(text, offset); table != "" {
		info := st.tableColumns[table]
		if info == nil {
			return nil
		}
		for _, col := range info.cols {
			if !dbPrefixMatch(col.name, prefix) {
				continue
			}
			items = append(items, editor.Completion{
				Label:  col.name,
				Detail: col.typ,
				Kind:   editor.CompletionField,
				Insert: dbInsertIdent(s.Host, col.name),
			})
		}
		return items
	}
	for _, kw := range sqlCompletionKeywords {
		if !dbPrefixMatch(kw, prefix) {
			continue
		}
		items = append(items, editor.Completion{
			Label:  kw,
			Detail: locales.DatabaseKeyword(),
			Kind:   editor.CompletionKeyword,
			Insert: kw + " ",
		})
	}
	names := append(append([]string{}, st.tables...), st.views...)
	for _, name := range names {
		label := name
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			label = name[i+1:]
		}
		if !dbPrefixMatch(label, prefix) && !dbPrefixMatch(name, prefix) {
			continue
		}
		detail := locales.DatabaseTables()
		if slices.Contains(st.views, name) {
			detail = locales.DatabaseViews()
		}
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			detail = name[:i] + " · " + detail
		}
		insert := dbInsertIdent(s.Host, name)
		if strings.ContainsRune(name, '.') {
			insert = dbQuoteName(s.Host, name)
		}
		items = append(items, editor.Completion{
			Label:  label,
			Detail: detail,
			Kind:   editor.CompletionModule,
			Insert: insert,
		})
	}
	seen := map[string]bool{}
	for _, table := range names {
		info := st.tableColumns[table]
		if info == nil {
			continue
		}
		for _, col := range info.cols {
			if seen[col.name] || !dbPrefixMatch(col.name, prefix) {
				continue
			}
			seen[col.name] = true
			items = append(items, editor.Completion{
				Label:  col.name,
				Detail: col.typ + " · " + table,
				Kind:   editor.CompletionField,
				Insert: dbInsertIdent(s.Host, col.name),
			})
		}
	}
	return items
}

// dbQualifierAt is the table before a dot at offset, as the table of
// table.column, or "".
func dbQualifierAt(text string, offset int) string {
	if offset <= 0 || offset > len(text) {
		return ""
	}
	i := offset - 1
	for i >= 0 && isSQLWordByte(text[i]) {
		i--
	}
	if i >= 0 && (text[i] == '`' || text[i] == '"') {
		i--
	}
	if i < 0 || text[i] != '.' {
		return ""
	}
	i--
	end := i + 1
	for i >= 0 && (isSQLWordByte(text[i]) || text[i] == '"' || text[i] == '`') {
		i--
	}
	name := strings.Trim(text[i+1:end], "`\"")
	if j := strings.LastIndexByte(name, '.'); j >= 0 {
		name = name[j+1:]
	}
	return name
}

// sqlCompletionKeywords are the words the SQL editor completes, beside
// the tables and columns the server has.
var sqlCompletionKeywords = []string{
	"SELECT", "FROM", "WHERE", "GROUP BY", "ORDER BY", "HAVING", "LIMIT", "OFFSET",
	"INNER JOIN", "LEFT JOIN", "RIGHT JOIN", "JOIN", "ON", "AS", "AND", "OR", "NOT",
	"NULL", "IS", "IN", "LIKE", "BETWEEN", "EXISTS", "DISTINCT", "UNION", "UNION ALL",
	"INSERT INTO", "VALUES", "UPDATE", "SET", "DELETE FROM", "CREATE TABLE", "ALTER TABLE",
	"DROP TABLE", "CASE", "WHEN", "THEN", "ELSE", "END", "ASC", "DESC", "WITH",
	"EXPLAIN", "SHOW", "DESCRIBE",
}

func dbPrefixMatch(name, prefix string) bool {
	return prefix == "" || strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix))
}

// dbInsertIdent quotes a name the database needs quoted, as order does.
func dbInsertIdent(h *config.Host, name string) string {
	if name == "" {
		return name
	}
	needs := sqlKeywords[strings.ToUpper(name)]
	if name[0] >= '0' && name[0] <= '9' {
		needs = true
	}
	postgres := h != nil && h.IsPostgres()
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '$') {
			needs = true
			break
		}
		if postgres && r >= 'A' && r <= 'Z' {
			needs = true
			break
		}
	}
	if !needs {
		return name
	}
	if h != nil && h.IsSQLServer() {
		return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
	}
	if h != nil && (h.IsPostgres() || h.IsOracle() || h.IsSQLite() || h.IsPresto()) {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// dbExecute runs query with the console's default page size.
func dbExecute(ctx context.Context, db *sql.DB, query string) ([]string, []string, [][]string, string, error) {
	columns, types, rows, msg, _, err := dbExecuteLimit(ctx, db, query, defaultDatabaseRows)
	return columns, types, rows, msg, err
}

// dbExecuteLimit runs query, or each statement of it, and returns the
// last result set, cut at limit rows (all with a negative limit), saying
// whether more rows were there.
func dbExecuteLimit(ctx context.Context, db *sql.DB, query string, limit int) ([]string, []string, [][]string, string, bool, error) {
	statements := splitSQL(query)
	var columns, types []string
	var rows [][]string
	var msg string
	var truncated bool
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if !dbReturnsRows(stmt) {
			res, err := db.ExecContext(ctx, stmt)
			if err != nil {
				return nil, nil, nil, "", false, err
			}
			if n, err := res.RowsAffected(); err == nil {
				msg = fmt.Sprintf(locales.DatabaseAffected(), n)
			}
			continue
		}
		res, err := db.QueryContext(ctx, stmt)
		if err != nil {
			return nil, nil, nil, "", false, err
		}
		columns, types, rows, truncated, err = readDBRows(res, limit)
		res.Close()
		if err != nil {
			return nil, nil, nil, "", false, err
		}
	}
	if msg == "" && columns == nil {
		msg = locales.DatabaseDone()
	}
	return columns, types, rows, msg, truncated, nil
}

func dbReturnsRows(stmt string) bool {
	word := dbLeadingWord(stmt)
	return word == "select" || word == "show" || word == "explain" || word == "describe" ||
		word == "desc" || word == "with" || word == "values" || word == "table"
}

// dbLeadingWord is the first word of a statement, past its comments.
func dbLeadingWord(stmt string) string {
	s := strings.TrimSpace(stmt)
	for {
		if strings.HasPrefix(s, "--") {
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return ""
			}
			s = strings.TrimSpace(s[i+1:])
			continue
		}
		if strings.HasPrefix(s, "/*") {
			i := strings.Index(s[2:], "*/")
			if i < 0 {
				return ""
			}
			s = strings.TrimSpace(s[i+4:])
			continue
		}
		break
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

func readDBRows(rows *sql.Rows, limit int) ([]string, []string, [][]string, bool, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, nil, false, err
	}
	types := make([]string, len(cols))
	if cts, err := rows.ColumnTypes(); err == nil {
		for i, ct := range cts {
			types[i] = strings.ToLower(ct.DatabaseTypeName())
		}
	}
	capRows := limit
	if limit <= 0 {
		capRows = 64
	}
	out := make([][]string, 0, capRows)
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for (limit <= 0 || len(out) < limit) && rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, nil, false, err
		}
		line := make([]string, len(cols))
		for i, v := range vals {
			line[i] = dbValue(v)
		}
		out = append(out, line)
	}
	truncated := false
	if limit > 0 && len(out) >= limit {
		truncated = rows.Next()
	}
	return cols, types, out, truncated, rows.Err()
}

func dbValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return x
	case []byte:
		return string(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case time.Time:
		return x.Format(time.RFC3339)
	default:
		return fmt.Sprint(x)
	}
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

// dbStatementAt is the statement around the caret: the one the caret is
// in, or the last one when it is past the text's statements.
func dbStatementAt(q string, caret int) string {
	if caret < 0 {
		caret = 0
	}
	if caret > len(q) {
		caret = len(q)
	}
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
			if caret <= i {
				return strings.TrimSpace(q[start:i])
			}
			start = i + 1
		}
	}
	if stmt := strings.TrimSpace(q[start:]); stmt != "" {
		return stmt
	}
	stmts := splitSQL(q)
	if len(stmts) > 0 {
		return strings.TrimSpace(stmts[len(stmts)-1])
	}
	return ""
}

func dbSelectAll(h *config.Host, table string) string {
	dialect := dbDialectOf(h)
	if dialect == dbSQLServerDialect {
		schema, name := "dbo", table
		if i := strings.LastIndexByte(table, '.'); i >= 0 {
			schema, name = table[:i], table[i+1:]
		}
		return "SELECT TOP 200 * FROM " + dbQuoteName(h, schema) + "." + dbQuoteName(h, name) + ";"
	}
	parts := strings.SplitN(table, ".", 2)
	for i := range parts {
		parts[i] = dbQuoteName(h, parts[i])
	}
	query := "SELECT * FROM " + strings.Join(parts, ".")
	if dialect == dbOracleDialect {
		return query + ";"
	}
	return query + " LIMIT 200;"
}

// dbLoadTables loads the schema browser's tables, views, routines and
// users.
func (a *App) dbLoadTables(s *Session) {
	st := &s.dbState
	if st.mongo != nil {
		a.dbLoadMongoTables(s)
		return
	}
	if s.db == nil {
		return
	}
	db := s.db
	dialect := dbDialectOf(s.Host)
	go func() {
		var tableQ, viewQ, routineQ, userQ string
		switch dialect {
		case dbMySQLDialect:
			tableQ = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY 1`
			viewQ = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'VIEW' ORDER BY 1`
			routineQ = `SELECT routine_name FROM information_schema.routines WHERE routine_schema = DATABASE() ORDER BY 1`
			userQ = `SELECT user FROM mysql.user ORDER BY 1`
		case dbPostgresDialect:
			tableQ = `SELECT table_name FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema') AND table_type = 'BASE TABLE' ORDER BY 1`
			viewQ = `SELECT table_name FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema') AND table_type = 'VIEW' ORDER BY 1`
			routineQ = `SELECT routine_name FROM information_schema.routines WHERE routine_schema NOT IN ('pg_catalog','information_schema') ORDER BY 1`
			userQ = `SELECT rolname FROM pg_roles ORDER BY 1`
		case dbSQLServerDialect:
			tableQ = `SELECT TABLE_SCHEMA + '.' + TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' AND TABLE_SCHEMA NOT IN ('sys','INFORMATION_SCHEMA') ORDER BY 1`
			viewQ = `SELECT TABLE_SCHEMA + '.' + TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'VIEW' AND TABLE_SCHEMA NOT IN ('sys','INFORMATION_SCHEMA') ORDER BY 1`
			routineQ = `SELECT ROUTINE_SCHEMA + '.' + ROUTINE_NAME FROM INFORMATION_SCHEMA.ROUTINES WHERE ROUTINE_SCHEMA NOT IN ('sys','INFORMATION_SCHEMA') ORDER BY 1`
			userQ = `SELECT name FROM sys.database_principals WHERE type IN ('S','U','G') AND name NOT LIKE '##%' ORDER BY 1`
		case dbOracleDialect:
			tableQ = `SELECT TABLE_NAME FROM USER_TABLES ORDER BY 1`
			viewQ = `SELECT VIEW_NAME FROM USER_VIEWS ORDER BY 1`
			routineQ = `SELECT OBJECT_NAME FROM USER_OBJECTS WHERE OBJECT_TYPE IN ('PROCEDURE','FUNCTION') ORDER BY 1`
			userQ = `SELECT USERNAME FROM ALL_USERS ORDER BY 1`
		case dbSQLiteDialect:
			tableQ = `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY 1`
			viewQ = `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY 1`
			routineQ = `SELECT name FROM sqlite_master WHERE 0`
			userQ = `SELECT name FROM sqlite_master WHERE 0`
		case dbPrestoDialect:
			// Read per schema in dbReadPrestoSchemas.
		case dbHiveDialect:
			tableQ = `SHOW TABLES`
			viewQ = `SHOW VIEWS`
			routineQ = `SELECT 1 WHERE 0`
			userQ = `SELECT 1 WHERE 0`
		}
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
		database := s.Host.DatabaseName()
		schema := database
		switch dialect {
		case dbMySQLDialect:
			var current sql.NullString
			if db.QueryRowContext(context.Background(), "SELECT DATABASE()").Scan(&current) == nil {
				database = current.String
				schema = current.String
			}
		case dbPostgresDialect:
			_ = db.QueryRowContext(context.Background(), "SELECT current_database()").Scan(&database)
			_ = db.QueryRowContext(context.Background(), "SELECT current_schema()").Scan(&schema)
		case dbSQLServerDialect:
			_ = db.QueryRowContext(context.Background(), "SELECT DB_NAME()").Scan(&database)
			_ = db.QueryRowContext(context.Background(), "SELECT SCHEMA_NAME()").Scan(&schema)
		case dbOracleDialect:
			_ = db.QueryRowContext(context.Background(), "SELECT USER FROM DUAL").Scan(&database)
			schema = database
		case dbSQLiteDialect:
			database, schema = "main", "main"
		case dbPrestoDialect:
			_ = db.QueryRowContext(context.Background(), "SELECT current_catalog, current_schema").Scan(&database, &schema)
			if database == "" {
				database = s.Host.DatabaseName()
			}
		case dbHiveDialect:
			database, schema = s.Host.DatabaseName(), s.Host.DatabaseName()
			if database == "" {
				database, schema = "default", "default"
			}
		}
		databases := readList(dbDatabasesQuery(dialect))
		comments := dbReadTableComments(db, dialect)
		indexes := dbReadTableIndexes(db, dialect, s.Host)
		var tables, views, procedures, users []string
		var schemas []string
		var schemaTables, schemaViews map[string][]string
		var routineTypes map[string]dbObjectKind
		var columns map[string]*dbTableColumns
		if dialect == dbPrestoDialect {
			schemas, schemaTables, schemaViews = dbReadPrestoSchemas(db, s.Host, database)
			for _, sch := range schemas {
				for _, name := range schemaTables[sch] {
					tables = append(tables, sch+"."+name)
				}
				for _, name := range schemaViews[sch] {
					views = append(views, sch+"."+name)
				}
			}
			// Presto's columns come one table at a time, in dbLoadColumns.
		} else {
			tables = readList(tableQ)
			views = readList(viewQ)
			procedures = readList(routineQ)
			users = readList(userQ)
			routineTypes = dbReadRoutineTypes(db, dialect)
			columns = dbReadTableColumns(db, dialect)
		}
		a.post(func() {
			st.database, st.schema = database, schema
			st.databases = databases
			if comments != nil {
				st.tableComments = comments
			}
			if indexes != nil {
				st.tableIndexes = indexes
			}
			st.tables, st.views = tables, views
			st.procedures, st.users = procedures, users
			st.schemas = schemas
			if schemaTables != nil {
				st.schemaTables = schemaTables
			}
			if schemaViews != nil {
				st.schemaViews = schemaViews
			}
			if routineTypes != nil {
				st.routineTypes = routineTypes
			}
			if columns != nil {
				st.tableColumns = columns
			}
			st.loaded = true
			a.redraw()
		})
	}()
}

// dbReadPrestoSchemas reads a catalog's schemas and their tables and
// views from information_schema. Some servers return no rows from
// system.jdbc's tables list, while information_schema is always there.
func dbReadPrestoSchemas(db *sql.DB, h *config.Host, catalog string) (schemas []string, tables, views map[string][]string) {
	tables, views = map[string][]string{}, map[string][]string{}
	read := func(q string) []string {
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
	from := dbQuoteName(h, catalog) + ".information_schema."
	for _, schema := range read(`SELECT schema_name FROM ` + from + `schemata ORDER BY 1`) {
		if schema == "information_schema" || schema == "sys" {
			continue
		}
		schemas = append(schemas, schema)
		lit := "'" + strings.ReplaceAll(schema, "'", "''") + "'"
		tables[schema] = read(`SELECT table_name FROM ` + from + `tables
			WHERE table_schema = ` + lit + ` AND table_type = 'BASE TABLE' ORDER BY 1`)
		views[schema] = read(`SELECT table_name FROM ` + from + `tables
			WHERE table_schema = ` + lit + ` AND table_type = 'VIEW' ORDER BY 1`)
	}
	return schemas, tables, views
}

// dbReadTableComments reads the comments of the schema's tables and
// views, for the editor's hover.
func dbReadTableComments(db *sql.DB, dialect dbDialect) map[string]string {
	var q string
	switch dialect {
	case dbMySQLDialect:
		q = `SELECT table_name, table_comment FROM information_schema.tables
		      WHERE table_schema = DATABASE() AND table_comment <> ''`
	case dbSQLServerDialect:
		q = `SELECT SCHEMA_NAME(o.schema_id) + '.' + o.name, CAST(ep.value AS nvarchar(max))
		       FROM sys.objects o
		       JOIN sys.extended_properties ep
		         ON ep.major_id = o.object_id AND ep.minor_id = 0 AND ep.name = 'MS_Description'
		      WHERE o.type IN ('U','V')`
	case dbOracleDialect:
		q = `SELECT TABLE_NAME, COMMENTS FROM USER_TAB_COMMENTS
		      WHERE COMMENTS IS NOT NULL AND COMMENTS <> ''`
	case dbSQLiteDialect, dbPrestoDialect, dbHiveDialect:
		return nil
	default:
		q = `SELECT c.relname, COALESCE(obj_description(c.oid, 'pg_class'), '')
		        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		       WHERE n.nspname = current_schema() AND c.relkind IN ('r','v','m')
		         AND obj_description(c.oid, 'pg_class') IS NOT NULL`
	}
	rows, err := db.QueryContext(context.Background(), q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, comment string
		if rows.Scan(&name, &comment) == nil && comment != "" {
			out[name] = comment
		}
	}
	return out
}

// dbReadTableIndexes reads the CREATE INDEX statements of the schema's
// tables, for the editor's hover.
func dbReadTableIndexes(db *sql.DB, dialect dbDialect, h *config.Host) map[string][]string {
	var q string
	switch dialect {
	case dbMySQLDialect:
		q = `SELECT table_name, index_name, non_unique,
		            GROUP_CONCAT(column_name ORDER BY seq_in_index SEPARATOR ',')
		       FROM information_schema.statistics
		      WHERE table_schema = DATABASE() AND index_name <> 'PRIMARY'
		      GROUP BY table_name, index_name, non_unique
		      ORDER BY table_name, index_name`
	case dbSQLServerDialect:
		q = `SELECT SCHEMA_NAME(t.schema_id) + '.' + t.name, i.name, i.is_unique,
		            STUFF((SELECT ',' + c.name
		                     FROM sys.index_columns ic
		                     JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
		                    WHERE ic.object_id = i.object_id AND ic.index_id = i.index_id AND ic.is_included_column = 0
		                    ORDER BY ic.key_ordinal FOR XML PATH('')), 1, 1, '')
		       FROM sys.indexes i JOIN sys.tables t ON t.object_id = i.object_id
		      WHERE i.is_primary_key = 0 AND i.is_unique_constraint = 0 AND i.type > 0
		      ORDER BY 1, 2`
	case dbOracleDialect:
		return dbReadOracleIndexes(db, h)
	case dbSQLiteDialect:
		q = `SELECT tbl_name, sql FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL`
	case dbPrestoDialect, dbHiveDialect:
		return nil
	default:
		q = `SELECT tablename, indexdef FROM pg_indexes
		       WHERE schemaname = current_schema() AND indexname NOT LIKE '%_pkey'
		       ORDER BY tablename, indexname`
	}
	rows, err := db.QueryContext(context.Background(), q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var table string
		var stmt string
		if dialect == dbMySQLDialect {
			var name string
			var nonUnique int
			var columns string
			if rows.Scan(&table, &name, &nonUnique, &columns) != nil {
				continue
			}
			unique := ""
			if nonUnique == 0 {
				unique = "UNIQUE "
			}
			parts := strings.Split(columns, ",")
			for i, part := range parts {
				part = strings.TrimSpace(part)
				if part != "" && !strings.ContainsAny(part, " ()") {
					parts[i] = dbInsertIdent(h, part)
				} else {
					parts[i] = part
				}
			}
			stmt = "CREATE " + unique + "INDEX " + dbQuoteName(h, name) +
				" ON " + dbQuoteName(h, table) + " (" + strings.Join(parts, ", ") + ");"
		} else if dialect == dbSQLServerDialect {
			var name string
			var unique int
			var columns string
			if rows.Scan(&table, &name, &unique, &columns) != nil {
				continue
			}
			uniqueWord := ""
			if unique != 0 {
				uniqueWord = "UNIQUE "
			}
			parts := strings.Split(columns, ",")
			for i, part := range parts {
				parts[i] = dbInsertIdent(h, strings.TrimSpace(part))
			}
			stmt = "CREATE " + uniqueWord + "INDEX " + dbQuoteName(h, name) +
				" ON " + dbQuoteName(h, table) + " (" + strings.Join(parts, ", ") + ");"
		} else {
			if rows.Scan(&table, &stmt) != nil {
				continue
			}
			stmt = strings.TrimRight(stmt, ";") + ";"
		}
		out[table] = append(out[table], stmt)
	}
	return out
}

// dbReadOracleIndexes reads Oracle's indexes, which its catalog lists one
// column at a time.
func dbReadOracleIndexes(db *sql.DB, h *config.Host) map[string][]string {
	rows, err := db.QueryContext(context.Background(), `SELECT i.TABLE_NAME, i.INDEX_NAME, i.UNIQUENESS, c.COLUMN_NAME
	      FROM USER_INDEXES i JOIN USER_IND_COLUMNS c
	        ON c.INDEX_NAME = i.INDEX_NAME AND c.TABLE_NAME = i.TABLE_NAME
	     ORDER BY i.TABLE_NAME, i.INDEX_NAME, c.COLUMN_POSITION`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type idx struct {
		table, name, unique string
		columns             []string
	}
	order := []string{}
	byKey := map[string]*idx{}
	for rows.Next() {
		var table, name, unique, column string
		if rows.Scan(&table, &name, &unique, &column) != nil {
			continue
		}
		key := table + "\x00" + name
		it := byKey[key]
		if it == nil {
			it = &idx{table: table, name: name, unique: unique}
			byKey[key] = it
			order = append(order, key)
		}
		it.columns = append(it.columns, column)
	}
	out := map[string][]string{}
	for _, key := range order {
		it := byKey[key]
		unique := ""
		if it.unique == "UNIQUE" {
			unique = "UNIQUE "
		}
		parts := make([]string, len(it.columns))
		for i, col := range it.columns {
			parts[i] = dbInsertIdent(h, col)
		}
		stmt := "CREATE " + unique + "INDEX " + dbQuoteName(h, it.name) +
			" ON " + dbQuoteName(h, it.table) + " (" + strings.Join(parts, ", ") + ");"
		out[it.table] = append(out[it.table], stmt)
	}
	return out
}

// dbReadTableColumns reads every table's columns in one query, for the
// schema tree to expand without waiting and for the SQL editor to
// complete them.
func dbReadTableColumns(db *sql.DB, dialect dbDialect) map[string]*dbTableColumns {
	var q string
	switch dialect {
	case dbMySQLDialect:
		q = `SELECT table_name, column_name, column_type, column_key = 'PRI', is_nullable = 'NO', column_comment
		       FROM information_schema.columns
		      WHERE table_schema = DATABASE()
		      ORDER BY table_name, ordinal_position`
	case dbSQLServerDialect:
		q = `SELECT c.TABLE_SCHEMA + '.' + c.TABLE_NAME, c.COLUMN_NAME,
		            CASE WHEN c.CHARACTER_MAXIMUM_LENGTH = -1
		                 THEN c.DATA_TYPE + '(max)'
		                 WHEN c.CHARACTER_MAXIMUM_LENGTH IS NOT NULL
		                 THEN c.DATA_TYPE + '(' + CAST(c.CHARACTER_MAXIMUM_LENGTH AS varchar(10)) + ')'
		                 ELSE c.DATA_TYPE END,
		            CASE WHEN EXISTS (SELECT 1 FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
		                                JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE k
		                                  ON k.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
		                                 AND k.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
		                               WHERE tc.CONSTRAINT_TYPE = 'PRIMARY KEY'
		                                 AND tc.TABLE_SCHEMA = c.TABLE_SCHEMA
		                                 AND tc.TABLE_NAME = c.TABLE_NAME
		                                 AND k.COLUMN_NAME = c.COLUMN_NAME) THEN 1 ELSE 0 END,
		            c.IS_NULLABLE,
		            COALESCE(CAST(ep.value AS nvarchar(max)), '')
		       FROM INFORMATION_SCHEMA.COLUMNS c
		       LEFT JOIN sys.extended_properties ep
		         ON ep.major_id = OBJECT_ID(c.TABLE_SCHEMA + '.' + c.TABLE_NAME)
		        AND ep.minor_id = c.ORDINAL_POSITION AND ep.name = 'MS_Description'
		      WHERE c.TABLE_SCHEMA NOT IN ('sys','INFORMATION_SCHEMA')
		      ORDER BY c.TABLE_SCHEMA, c.TABLE_NAME, c.ORDINAL_POSITION`
	case dbSQLiteDialect:
		q = `SELECT m.name, p.name, p.type, p.pk, p."notnull"
		       FROM sqlite_master m JOIN pragma_table_info(m.name) p
		      WHERE m.type IN ('table','view') AND m.name NOT LIKE 'sqlite_%'
		      ORDER BY m.name, p.cid`
	case dbHiveDialect:
		return nil
	case dbPrestoDialect:
		q = `SELECT table_schem || '.' || table_name, column_name, type_name, 0,
		            CASE WHEN nullable = 0 THEN 'NO' ELSE 'YES' END
		       FROM system.jdbc.columns
		      WHERE table_cat = current_catalog
		      ORDER BY table_schem, table_name, ordinal_position`
	case dbOracleDialect:
		q = `SELECT c.TABLE_NAME, c.COLUMN_NAME, c.DATA_TYPE,
		            CASE WHEN EXISTS (SELECT 1 FROM USER_CONSTRAINTS uc
		                                JOIN USER_CONS_COLUMNS ucc
		                                  ON ucc.CONSTRAINT_NAME = uc.CONSTRAINT_NAME
		                               WHERE uc.CONSTRAINT_TYPE = 'P'
		                                 AND uc.TABLE_NAME = c.TABLE_NAME
		                                 AND ucc.COLUMN_NAME = c.COLUMN_NAME) THEN 1 ELSE 0 END,
		            c.NULLABLE
		       FROM USER_TAB_COLUMNS c
		      ORDER BY c.TABLE_NAME, c.COLUMN_ID`
	default:
		q = `SELECT c.table_name, c.column_name,
		             CASE WHEN c.character_maximum_length IS NOT NULL
		                  THEN c.data_type || '(' || c.character_maximum_length || ')'
		                  ELSE c.data_type END,
		             EXISTS (SELECT 1 FROM information_schema.table_constraints tc
		                     JOIN information_schema.key_column_usage k
		                       ON tc.constraint_schema = k.constraint_schema
		                      AND tc.constraint_name = k.constraint_name
		                     WHERE tc.constraint_type = 'PRIMARY KEY'
		                       AND tc.table_schema = c.table_schema
		                       AND tc.table_name = c.table_name
		                       AND k.column_name = c.column_name),
		             c.is_nullable = 'NO',
		             COALESCE(col_description(
		                 (quote_ident(c.table_schema) || '.' || quote_ident(c.table_name))::regclass,
		                 c.ordinal_position), '')
		        FROM information_schema.columns c
		       WHERE c.table_schema = current_schema()
		       ORDER BY c.table_name, c.ordinal_position`
	}
	res, err := db.QueryContext(context.Background(), q)
	if err != nil {
		return nil
	}
	defer res.Close()
	out := map[string]*dbTableColumns{}
	for res.Next() {
		var table string
		var col dbColumn
		switch dialect {
		case dbMySQLDialect:
			var pk, notNull int
			if res.Scan(&table, &col.name, &col.typ, &pk, &notNull, &col.comment) != nil {
				continue
			}
			col.pk, col.notNull = pk != 0, notNull != 0
		case dbSQLServerDialect:
			var pk int
			var nullable string
			if res.Scan(&table, &col.name, &col.typ, &pk, &nullable, &col.comment) != nil {
				continue
			}
			col.pk, col.notNull = pk != 0, nullable == "NO"
		case dbPrestoDialect:
			var pk int
			var nullable string
			if res.Scan(&table, &col.name, &col.typ, &pk, &nullable) != nil {
				continue
			}
			col.pk, col.notNull = pk != 0, nullable == "NO"
		case dbSQLiteDialect:
			var pk, notNull int
			if res.Scan(&table, &col.name, &col.typ, &pk, &notNull) != nil {
				continue
			}
			if col.typ == "" {
				col.typ = "TEXT"
			}
			col.pk, col.notNull = pk != 0, notNull != 0
		case dbOracleDialect:
			var pk int
			var nullable string
			if res.Scan(&table, &col.name, &col.typ, &pk, &nullable) != nil {
				continue
			}
			col.pk, col.notNull = pk != 0, nullable == "N"
		default:
			var pk, notNull bool
			if res.Scan(&table, &col.name, &col.typ, &pk, &notNull, &col.comment) != nil {
				continue
			}
			col.pk, col.notNull = pk, notNull
		}
		info := out[table]
		if info == nil {
			info = &dbTableColumns{loaded: true}
			out[table] = info
		}
		info.cols = append(info.cols, col)
	}
	if dialect == dbOracleDialect {
		dbMergeOracleColumnComments(db, out)
	}
	return out
}

// dbMergeOracleColumnComments adds USER_COL_COMMENTS to the columns
// read from USER_TAB_COLUMNS.
func dbMergeOracleColumnComments(db *sql.DB, out map[string]*dbTableColumns) {
	rows, err := db.QueryContext(context.Background(),
		`SELECT TABLE_NAME, COLUMN_NAME, COMMENTS FROM USER_COL_COMMENTS
		  WHERE COMMENTS IS NOT NULL`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var table, column, comment string
		if rows.Scan(&table, &column, &comment) != nil {
			continue
		}
		info := out[table]
		if info == nil {
			continue
		}
		for i := range info.cols {
			if info.cols[i].name == column {
				info.cols[i].comment = strings.TrimSpace(comment)
				break
			}
		}
	}
}

// dbDatabasesQuery is the query of the database's selectable databases:
// MySQL's schemas, or the PostgreSQL databases one can connect to.
func dbDatabasesQuery(dialect dbDialect) string {
	switch dialect {
	case dbMySQLDialect:
		return `SHOW DATABASES`
	case dbSQLServerDialect:
		return `SELECT name FROM sys.databases WHERE state = 0 AND HAS_DBACCESS(name) = 1 ORDER BY 1`
	case dbOracleDialect:
		return `SELECT USER FROM DUAL`
	case dbSQLiteDialect:
		return `SELECT 'main'`
	case dbPrestoDialect:
		return `SHOW CATALOGS`
	case dbHiveDialect:
		return `SHOW DATABASES`
	default:
		return `SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate AND has_database_privilege(datname, 'CONNECT') ORDER BY 1`
	}
}

// dbUseDatabase opens the connection's host on another database and
// loads its schema in place, keeping the tabs and their SQL.
func (a *App) dbUseDatabase(s *Session, name string) {
	st := &s.dbState
	if st.mongo != nil {
		if name == "" || name == s.dbCurrentDatabase() {
			return
		}
		st.database, st.mongoDB = name, name
		st.loaded = false
		st.tables, st.views, st.activeTable = nil, nil, ""
		a.dbLoadTables(s)
		a.redraw()
		return
	}
	if name == "" || st.switching || name == s.dbCurrentDatabase() || s.db == nil {
		return
	}
	st.switching, st.selectErr = true, ""
	h := *s.Host
	h.Database = &config.DatabaseSettings{Name: name}
	secret := st.secret
	if secret == "" {
		secret = a.passwords[s.Host.ID]
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		db, err := sql.Open(databaseDriver(&h), databaseDSN(&h, secret))
		if err == nil {
			err = db.PingContext(ctx)
		}
		if err != nil {
			if db != nil {
				db.Close()
			}
			a.post(func() {
				st.switching = false
				st.selectErr = err.Error()
				a.redraw()
			})
			return
		}
		a.post(func() {
			for _, q := range st.queries {
				if q.cancel != nil {
					q.cancel()
					q.cancel = nil
				}
			}
			if s.db != nil {
				s.db.Close()
			}
			s.db = db
			st.database = name
			st.monitorReady = true
			st.switching, st.selectErr = false, ""
			st.loaded = false
			st.schema = ""
			st.tableComments = map[string]string{}
			st.tableIndexes = map[string][]string{}
			st.tables, st.views, st.procedures, st.users = nil, nil, nil, nil
			st.tableColumns = map[string]*dbTableColumns{}
			st.expanded = map[string]bool{}
			st.activeTable = ""
			st.monitor, st.monitorErr = dbMonitor{}, ""
			st.monitorNext, st.monitorPrevAt = time.Time{}, time.Time{}
			st.monitorHistory = nil
			a.dbLoadTables(s)
			a.redraw()
		})
	}()
}

// dbLoadColumns loads a table's columns for the schema browser.
func (a *App) dbLoadColumns(s *Session, table string) {
	st := &s.dbState
	info := st.queryTable(table)
	if info.loading || info.loaded || s.db == nil {
		return
	}
	info.loading = true
	db, mysql := s.db, s.Host.IsMySQL()
	if dialect := dbDialectOf(s.Host); dialect == dbHiveDialect {
		go func() {
			res, err := db.QueryContext(context.Background(), "DESCRIBE "+dbQuoteName(s.Host, table))
			if err != nil {
				a.post(func() {
					info.loading = false
					info.err = err.Error()
					a.redraw()
				})
				return
			}
			defer res.Close()
			var cols []dbColumn
			seen := map[string]bool{}
			for res.Next() {
				var name, typ string
				var comment sql.NullString
				if res.Scan(&name, &typ, &comment) != nil {
					continue
				}
				name = strings.TrimSpace(name)
				if name == "" || strings.HasPrefix(name, "#") || seen[name] {
					continue
				}
				seen[name] = true
				cols = append(cols, dbColumn{name: name, typ: typ, comment: strings.TrimSpace(comment.String)})
			}
			a.post(func() {
				info.loading = false
				if err := res.Err(); err != nil {
					info.err = err.Error()
				} else {
					info.cols, info.loaded = cols, true
				}
				a.redraw()
			})
		}()
		return
	}
	if dialect := dbDialectOf(s.Host); dialect == dbPrestoDialect {
		go func() {
			res, err := db.QueryContext(context.Background(), "SHOW COLUMNS FROM "+dbQuoteName(s.Host, table))
			if err != nil {
				a.post(func() {
					info.loading = false
					info.err = err.Error()
					a.redraw()
				})
				return
			}
			defer res.Close()
			var cols []dbColumn
			for res.Next() {
				var name, typ, extra string
				var comment sql.NullString
				if res.Scan(&name, &typ, &extra, &comment) != nil {
					continue
				}
				cols = append(cols, dbColumn{name: name, typ: typ, comment: strings.TrimSpace(comment.String)})
			}
			a.post(func() {
				info.loading = false
				if err := res.Err(); err != nil {
					info.err = err.Error()
				} else {
					info.cols, info.loaded = cols, true
				}
				a.redraw()
			})
		}()
		return
	}
	if dialect := dbDialectOf(s.Host); dialect == dbSQLiteDialect {
		// Only this table's columns: reading the whole schema again would
		// cost a large file every expansion.
		go func() {
			res, err := db.QueryContext(context.Background(),
				`SELECT name, type, pk, "notnull" FROM pragma_table_info(?)`, table)
			if err != nil {
				a.post(func() {
					info.loading = false
					info.err = err.Error()
					a.redraw()
				})
				return
			}
			defer res.Close()
			var cols []dbColumn
			for res.Next() {
				var col dbColumn
				var pk, notNull int
				if res.Scan(&col.name, &col.typ, &pk, &notNull) != nil {
					continue
				}
				if col.typ == "" {
					col.typ = "TEXT"
				}
				col.pk, col.notNull = pk != 0, notNull != 0
				cols = append(cols, col)
			}
			a.post(func() {
				info.loading = false
				if err := res.Err(); err != nil {
					info.err = err.Error()
				} else {
					info.cols, info.loaded = cols, true
				}
				a.redraw()
			})
		}()
		return
	}
	if dialect := dbDialectOf(s.Host); dialect == dbSQLServerDialect || dialect == dbOracleDialect {
		go func() {
			all := dbReadTableColumns(db, dialect)
			a.post(func() {
				info.loading = false
				if cols, ok := all[table]; ok {
					info.cols, info.loaded = cols.cols, true
				} else {
					info.err = "no columns"
				}
				a.redraw()
			})
		}()
		return
	}
	go func() {
		var err error
		var cols []dbColumn
		if mysql {
			var res *sql.Rows
			res, err = db.QueryContext(context.Background(),
				`SELECT column_name, column_type, column_key = 'PRI', is_nullable = 'NO'
				   FROM information_schema.columns
				  WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position`, table)
			if err == nil {
				defer res.Close()
				for res.Next() {
					var col dbColumn
					var pk, notNull int
					if err = res.Scan(&col.name, &col.typ, &pk, &notNull); err != nil {
						break
					}
					col.pk, col.notNull = pk != 0, notNull != 0
					cols = append(cols, col)
				}
				if err == nil {
					err = res.Err()
				}
			}
		} else {
			var res *sql.Rows
			res, err = db.QueryContext(context.Background(),
				`SELECT c.column_name,
				        CASE WHEN c.character_maximum_length IS NOT NULL
				             THEN c.data_type || '(' || c.character_maximum_length || ')'
				             ELSE c.data_type END,
				        EXISTS (SELECT 1 FROM information_schema.table_constraints tc
				                JOIN information_schema.key_column_usage k
				                  ON tc.constraint_schema = k.constraint_schema
				                 AND tc.constraint_name = k.constraint_name
				                WHERE tc.constraint_type = 'PRIMARY KEY'
				                  AND tc.table_schema = c.table_schema
				                  AND tc.table_name = c.table_name
				                  AND k.column_name = c.column_name),
				        c.is_nullable = 'NO'
				   FROM information_schema.columns c
				  WHERE c.table_schema = current_schema() AND c.table_name = $1
				  ORDER BY c.ordinal_position`, table)
			if err == nil {
				defer res.Close()
				for res.Next() {
					var col dbColumn
					var pk, notNull bool
					if err = res.Scan(&col.name, &col.typ, &pk, &notNull); err != nil {
						break
					}
					col.pk, col.notNull = pk, notNull
					cols = append(cols, col)
				}
				if err == nil {
					err = res.Err()
				}
			}
		}
		a.post(func() {
			info.loading = false
			if err != nil {
				info.err = err.Error()
			} else {
				info.cols, info.loaded = cols, true
			}
			a.redraw()
		})
	}()
}

// dbPKColor is the gold of primary keys in the tree and the grid.
var dbPKColor = style.Hex("#e8bf6a")

// formatSQL puts each statement on its own lines, one clause to a line,
// with SQL's keywords in capitals, keeping strings and comments as they
// are.
func formatSQL(text string) string {
	var out []string
	for _, stmt := range splitSQL(text) {
		if s := formatSQLStatement(stmt); s != "" {
			if dbLeadingWord(stmt) == "" {
				out = append(out, s)
			} else {
				out = append(out, s+";")
			}
		}
	}
	return strings.Join(out, "\n\n")
}

var sqlClauseWords = map[string]bool{
	"FROM": true, "WHERE": true, "GROUP": true, "ORDER": true, "HAVING": true,
	"LIMIT": true, "OFFSET": true, "UNION": true, "JOIN": true, "LEFT": true,
	"RIGHT": true, "INNER": true, "OUTER": true, "VALUES": true, "SET": true,
	"RETURNING": true, "INSERT": true, "UPDATE": true, "DELETE": true,
}

var sqlKeywords = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "GROUP": true, "ORDER": true,
	"BY": true, "HAVING": true, "LIMIT": true, "OFFSET": true, "AS": true,
	"AND": true, "OR": true, "NOT": true, "NULL": true, "IS": true, "IN": true,
	"LIKE": true, "BETWEEN": true, "EXISTS": true, "DISTINCT": true, "ON": true,
	"JOIN": true, "LEFT": true, "RIGHT": true, "INNER": true, "OUTER": true,
	"FULL": true, "CROSS": true, "UNION": true, "ALL": true, "ASC": true,
	"DESC": true, "CASE": true, "WHEN": true, "THEN": true, "ELSE": true,
	"END": true, "INSERT": true, "INTO": true, "VALUES": true, "UPDATE": true,
	"SET": true, "DELETE": true, "CREATE": true, "ALTER": true, "DROP": true,
	"TABLE": true, "INDEX": true, "VIEW": true, "WITH": true, "RETURNING": true,
}

// formatSQLStatement formats one statement.
func formatSQLStatement(stmt string) string {
	tokens := sqlTokens(strings.TrimSpace(stmt))
	if len(tokens) == 0 {
		return ""
	}
	var lines []string
	var cur []string
	tight := false
	flushLine := func() {
		if len(cur) > 0 {
			lines = append(lines, strings.Join(cur, " "))
			cur = nil
		}
		tight = false
	}
	for i, tok := range tokens {
		if strings.HasPrefix(tok, "--") || strings.HasPrefix(tok, "/*") {
			flushLine()
			lines = append(lines, tok)
			continue
		}
		upper := strings.ToUpper(tok)
		if sqlClauseWords[upper] && len(cur) > 0 && !sqlAfterClause(cur) {
			flushLine()
		}
		if sqlKeywords[upper] {
			tok = upper
		}
		switch tok {
		case ",":
			if len(cur) > 0 {
				cur[len(cur)-1] += ","
			} else {
				cur = append(cur, ",")
			}
			tight = false
			continue
		case ".", ")", ";":
			if len(cur) > 0 {
				cur[len(cur)-1] += tok
			} else {
				cur = append(cur, tok)
			}
			tight = false
			continue
		case "(":
			if len(cur) > 0 && i > 0 && !sqlKeywords[strings.ToUpper(tokens[i-1])] {
				cur[len(cur)-1] += "("
			} else {
				cur = append(cur, "(")
			}
			tight = true
			continue
		}
		if tight && len(cur) > 0 {
			cur[len(cur)-1] += tok
		} else {
			cur = append(cur, tok)
		}
		tight = false
	}
	flushLine()
	return strings.Join(lines, "\n")
}

// sqlAfterClause tells whether the tokens end with a clause that takes
// more words on its line, as GROUP BY does.
func sqlAfterClause(tokens []string) bool {
	if len(tokens) == 0 {
		return false
	}
	last := strings.ToUpper(tokens[len(tokens)-1])
	return last == "GROUP" || last == "ORDER" || last == "UNION" ||
		last == "LEFT" || last == "RIGHT" || last == "INNER" ||
		last == "OUTER" || last == "FULL" || last == "CROSS"
}

// sqlTokens splits a statement into words, quoted strings, comments and
// punctuation, keeping the text of each.
func sqlTokens(s string) []string {
	var out []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			flush()
			j := i + 1
			for j < len(s) {
				if s[j] == c {
					if j+1 < len(s) && s[j+1] == c {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			out = append(out, s[i:j])
			i = j
		case i+1 < len(s) && c == '-' && s[i+1] == '-':
			flush()
			j := strings.IndexByte(s[i:], '\n')
			if j < 0 {
				j = len(s)
			} else {
				j += i
			}
			out = append(out, s[i:j])
			i = j
		case i+1 < len(s) && c == '/' && s[i+1] == '*':
			flush()
			j := strings.Index(s[i+2:], "*/")
			if j < 0 {
				j = len(s)
			} else {
				j += i + 4
			}
			out = append(out, s[i:j])
			i = j
		case unicode.IsSpace(rune(c)):
			flush()
			i++
		case isSQLWordByte(c):
			word.WriteByte(c)
			i++
		default:
			flush()
			if i+1 < len(s) {
				two := s[i : i+2]
				switch two {
				case "<=", ">=", "<>", "!=", "||", "::":
					out = append(out, two)
					i += 2
					continue
				}
			}
			out = append(out, string(c))
			i++
		}
	}
	flush()
	return out
}

func isSQLWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '_' || c == '$' || c == '@' || c >= 0x80
}
