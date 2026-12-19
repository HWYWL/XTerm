package app

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestDatabaseEditor(t *testing.T) {
	a, p := testApp(t)
	a.newConnection()
	tt := editorWindow(t, a, p)
	if err := tt.Click(locales.ProtocolDatabase()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	for _, text := range []string{locales.EditorPageDatabase(), locales.FieldDatabase()} {
		if !tt.HasText(text) {
			t.Errorf("no %q; texts %q", text, tt.Texts())
		}
	}
	a.editor.addr, a.editor.port, a.editor.dbName = "db.example.com", "3306", "app"
	a.editor.user, a.editor.password = "root", "secret"
	tt.Frame()
	saveShot(t, tt, "editor-mysql-en.png")
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.hosts.Hosts) != 1 {
		t.Fatalf("hosts %v", a.hosts.Hosts)
	}
	h := a.hosts.Hosts[0]
	if !h.IsMySQL() || h.DatabaseName() != "app" || h.User != "root" || h.DatabasePort() != 3306 {
		t.Fatalf("host %+v", h)
	}
	if got := a.passwords[h.ID]; got != "secret" {
		t.Errorf("saved password %q", got)
	}
}

func TestDatabaseSQLSplit(t *testing.T) {
	got := splitSQL("select ';' as x; update t set a=1;")
	if len(got) != 2 || !strings.Contains(got[0], "';'") {
		t.Fatalf("split %q", got)
	}
	if !dbReadOnly("WITH x AS (SELECT 1) SELECT * FROM x") || dbReadOnly("delete from t") || dbReadOnly("SELECT 1; DELETE FROM t") {
		t.Error("read-only detection")
	}
	if !dbReadOnly("-- note\nSELECT 1") {
		t.Error("a commented read-only query")
	}
	if !dbReturnsRows("/* note */ SELECT 1") || dbReturnsRows("-- note\nUPDATE t SET a = 1") {
		t.Error("rows detection past comments")
	}
	h := &config.Host{Protocol: config.ProtocolPostgres, Addr: "127.0.0.1", User: "u", Database: &config.DatabaseSettings{Name: "db"}}
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "postgres://") || !strings.Contains(dsn, "/db") {
		t.Errorf("dsn %q", dsn)
	}
	h.Database = nil
	if dsn := databaseDSN(h, "p"); strings.Contains(dsn, "/postgres") || strings.Contains(dsn, "/db") {
		t.Errorf("dsn without a database %q", dsn)
	}
}

// A PostgreSQL connection remembers its password too.
func TestDatabasePasswordRemembered(t *testing.T) {
	a, _ := testApp(t)
	h := &config.Host{ID: config.NewHostID()}
	ed := &connEditor{
		dbKind: config.ProtocolPostgres, name: "pg", addr: "db.example.com",
		port: "5432", user: "reader", password: "secret", remember: true,
	}
	a.saveDatabase(h, ed)
	if !h.IsPostgres() || !h.RemembersPassword() || a.passwords[h.ID] != "secret" {
		t.Errorf("host %+v, password %q", h, a.passwords[h.ID])
	}
}

// Query tabs and their SQL come back after a restart.
func TestDatabaseQueriesPersist(t *testing.T) {
	a, _ := testApp(t)
	h := &config.Host{ID: config.NewHostID(), Name: "db", Addr: "db.example.com", Protocol: config.ProtocolPostgres}
	a.hosts.Add(h)
	s := newSession(h)
	s.databaseStateInit()
	st := &s.dbState
	st.queries = []*dbQuery{
		newDBQuery("查询 1", "SELECT 1;"),
		newDBQuery("ad_alert_log · 查询", "SELECT * FROM ad_alert_log LIMIT 200;"),
	}
	st.active = 1
	st.queries[1].limit = 100
	st.queries[1].object = &dbObject{kind: dbObjectView, name: "ad_alert_log"}
	a.saveDBQueries(s)

	next := newSession(h)
	next.databaseStateInit()
	a.restoreDBQueries(next)
	got := &next.dbState
	if len(got.queries) != 2 || got.active != 1 {
		t.Fatalf("tabs %d, active %d", len(got.queries), got.active)
	}
	if sql := got.queries[1].code.Buffer.String(); sql != "SELECT * FROM ad_alert_log LIMIT 200;" {
		t.Errorf("SQL %q", sql)
	}
	if got.queries[1].limit != 100 {
		t.Errorf("limit %d", got.queries[1].limit)
	}
	if got.queries[1].object == nil || got.queries[1].object.name != "ad_alert_log" {
		t.Errorf("object %+v", got.queries[1].object)
	}
}

// The engines have their drivers, ports and marks.
func TestDatabaseEngines(t *testing.T) {
	h := &config.Host{Addr: "db.example.com", User: "u", Database: &config.DatabaseSettings{Name: "app"}}
	for _, tc := range []struct {
		protocol, driver string
		port             int
		brand            string
	}{
		{config.ProtocolMySQL, "mysql", 3306, "mysql"},
		{config.ProtocolTiDB, "mysql", 4000, "tidb"},
		{config.ProtocolOceanBase, "mysql", 2881, "oceanbase"},
		{config.ProtocolPostgres, "pgx", 5432, "postgresql"},
		{config.ProtocolSQLServer, "sqlserver", 1433, "sqlserver"},
		{config.ProtocolOracle, "oracle", 1521, "oracle"},
		{config.ProtocolSQLite, "sqlite3", 0, "sqlite"},
		{config.ProtocolPresto, "presto", 8080, "presto"},
		{config.ProtocolHive, "hive", 10000, "hive"},
		{config.ProtocolMongo, "mongodb", 27017, "mongodb"},
	} {
		h.Protocol = tc.protocol
		if got := config.DatabaseDefaultPort(tc.protocol); got != tc.port {
			t.Errorf("%s port %d", tc.protocol, got)
		}
		if got := databaseDriver(h); got != tc.driver {
			t.Errorf("%s driver %q", tc.protocol, got)
		}
		if name, _ := hostBrand(h); name != tc.brand {
			t.Errorf("%s brand %q", tc.protocol, name)
		} else {
			_ = icons.Brand(name)
		}
	}
	h.Protocol = config.ProtocolSQLServer
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "sqlserver://") || !strings.Contains(dsn, "database=app") {
		t.Errorf("SQL Server DSN %q", dsn)
	}
	h.Protocol = config.ProtocolOracle
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "oracle://u:p@") || !strings.HasSuffix(dsn, "/app") {
		t.Errorf("Oracle DSN %q", dsn)
	}
	h.Protocol = config.ProtocolSQLite
	h.Database = &config.DatabaseSettings{Name: "data.db"}
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "file:data.db?") ||
		!strings.Contains(dsn, "_pragma=") || !strings.Contains(dsn, "temp_store") {
		t.Errorf("SQLite DSN %q", dsn)
	}
	h.Database = &config.DatabaseSettings{Name: `C:\data\100%?.db`}
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "file:C:/data/100%25%3F.db?") {
		t.Errorf("SQLite path DSN %q", dsn)
	}
	h.Database = nil
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "file::memory:?") ||
		!strings.Contains(dsn, "cache=shared") {
		t.Errorf("SQLite memory DSN %q", dsn)
	}
	h.Database = &config.DatabaseSettings{Name: "file:C:/data.db?mode=ro"}
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "file:C:/data.db?") ||
		!strings.Contains(dsn, "mode=ro") || !strings.Contains(dsn, "_pragma=") {
		t.Errorf("SQLite URI DSN %q", dsn)
	}
	h.Database = &config.DatabaseSettings{Name: "hive/user_center"}
	h.Protocol = config.ProtocolPresto
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "http://") ||
		!strings.Contains(dsn, "catalog=hive") || !strings.Contains(dsn, "schema=user_center") {
		t.Errorf("Presto DSN %q", dsn)
	}
	h.Database = &config.DatabaseSettings{Name: "app"}
	h.Protocol = config.ProtocolHive
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "hive://u:p@") || !strings.HasSuffix(dsn, "/app") {
		t.Errorf("Hive DSN %q", dsn)
	}
	h.Protocol = config.ProtocolMongo
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "mongodb://") || !strings.Contains(dsn, "authSource=admin") {
		t.Errorf("MongoDB DSN %q", dsn)
	}
	// The optional parameters go into the connection string, and may
	// override the ones the console sets.
	h.Database = &config.DatabaseSettings{Name: "ss", Params: "authSource=other&tls=true"}
	if dsn := databaseDSN(h, "p"); !strings.Contains(dsn, "/ss?") ||
		!strings.Contains(dsn, "authSource=other") || !strings.Contains(dsn, "tls=true") {
		t.Errorf("MongoDB DSN with parameters %q", dsn)
	}
	h.Protocol = config.ProtocolPostgres
	h.Database = &config.DatabaseSettings{Name: "app", Params: "sslmode=disable"}
	if dsn := databaseDSN(h, "p"); !strings.Contains(dsn, "sslmode=disable") ||
		strings.Contains(dsn, "sslmode=prefer") {
		t.Errorf("PostgreSQL DSN with parameters %q", dsn)
	}
	if !sameDatabaseFamily(config.ProtocolMySQL, config.ProtocolTiDB) {
		t.Error("MySQL and TiDB do not keep each other's port")
	}
	// A driver the app names but never imports fails at connect time with
	// "unknown driver", so the console's imports must register them all.
	for _, want := range []string{"mysql", "pgx", "sqlserver", "oracle", "sqlite3", "presto", "hive"} {
		if !slices.Contains(sql.Drivers(), want) {
			t.Errorf("driver %q is not registered; drivers %q", want, sql.Drivers())
		}
	}
}

// TestDatabaseSQLite opens a file the way the console does: a file: URI
// carrying the console's pragmas, for a path that holds characters a URI
// would read as its query.
func TestDatabaseSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big % run.db")
	h := &config.Host{Protocol: config.ProtocolSQLite, Database: &config.DatabaseSettings{Name: path}}
	db, err := sql.Open("sqlite3", databaseDSN(h, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var cache int
	if err := db.QueryRow("PRAGMA cache_size").Scan(&cache); err != nil {
		t.Fatal(err)
	}
	if cache != -65536 {
		t.Errorf("cache_size %d, want the console's -65536", cache)
	}
	var store int
	if err := db.QueryRow("PRAGMA temp_store").Scan(&store); err != nil {
		t.Fatal(err)
	}
	if store != 2 {
		t.Errorf("temp_store %d, want 2 (memory)", store)
	}
	mem, err := sql.Open("sqlite3", databaseDSN(&config.Host{Protocol: config.ProtocolSQLite}, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	if _, err := mem.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatalf("in-memory database: %v", err)
	}
}

// A cell's text for the grid follows the value the driver gave: numbers
// keep their plain spelling, not a reflection's.
func TestDatabaseValue(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		in   any
		want string
	}{
		{nil, "NULL"},
		{"text", "text"},
		{[]byte("bytes"), "bytes"},
		{int64(42), "42"},
		{3.5, "3.5"},
		{true, "true"},
		{false, "false"},
		{at, "2026-01-02T03:04:05Z"},
	} {
		if got := dbValue(tc.in); got != tc.want {
			t.Errorf("dbValue(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A Presto catalog is a database of schemas: the tree lists each schema
// and, when open, the tables under it.
func TestDatabasePrestoSchemas(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "presto", "presto.example.com")
	s.Host.Protocol = config.ProtocolPresto
	s.Host.Database = &config.DatabaseSettings{Name: "hive/user_center"}
	s.status = statusConnected
	s.db = &sql.DB{}
	s.databaseStateInit()
	s.dbState.loaded = true
	s.dbState.database = "hive"
	s.dbState.schemas = []string{"test_user_center", "user_center"}
	s.dbState.schemaTables = map[string][]string{
		"test_user_center": {"orders"},
		"user_center":      {"users", "roles"},
	}
	s.dbState.schemaOpen["user_center"] = true
	a.active = 0
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	for _, want := range []string{"hive", "test_user_center", "user_center", "users", "roles"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("orders") {
		t.Error("a closed schema shows its tables")
	}
}

// A query tab's own menu runs it and closes it, the others or all.
func TestDatabaseQueryTabMenu(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "db", "db.example.com")
	s.Host.Protocol = config.ProtocolMySQL
	s.status = statusConnected
	s.db = &sql.DB{}
	s.databaseStateInit()
	s.dbState.loaded = true
	a.active = 0
	a.dbAddQuery(s)
	q := s.dbState.currentQuery()
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	if err := tt.RightClick(q.name); err != nil {
		t.Fatalf("query tab menu: %v", err)
	}
	menu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{
		locales.DatabaseRun(), locales.DatabaseCloseQuery(), locales.CloseOtherTabs(), locales.CloseAllTabs(),
	} {
		if !strings.Contains(menu, want) {
			t.Errorf("query tab menu %q has no %q", menu, want)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	a.dbCloseOtherQueries(s, 1)
	if len(s.dbState.queries) != 1 || s.dbState.active != 0 {
		t.Fatalf("close others: %d tabs, active %d", len(s.dbState.queries), s.dbState.active)
	}
	a.dbAddQuery(s)
	a.dbCloseAllQueries(s)
	if len(s.dbState.queries) != 1 || s.dbState.active != 0 || s.dbState.queries[0].code.Buffer.String() != "" {
		t.Errorf("close all: %d tabs, active %d", len(s.dbState.queries), s.dbState.active)
	}
}

// MongoDB, Hive and Presto show the monitor's rings and the numbers each
// engine exposes.
func TestDatabaseMonitorNewEngines(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name    string
		proto   string
		monitor dbMonitor
		want    []string
	}{
		{
			name: "mongo", proto: config.ProtocolMongo,
			monitor: dbMonitor{
				at: now, latency: 12 * time.Millisecond, version: "MongoDB 7.0",
				hasSessions: true, hasRates: true, hasTxn: true, hasCache: true,
				hasStorage: true, hasRepl: true, hasErrors: true, hasCounts: true,
				conn: 12, maxConn: 100, active: 3, idle: 9, cacheHit: 0.99,
				qps: 120.5, memUsed: 512 << 20, collections: 23, uptime: time.Hour,
				dbSize: 1 << 20, failed: 2,
			},
			want: []string{
				locales.DatabaseOps(), locales.DatabaseCacheHit(), locales.DatabaseMemory(),
				locales.DatabaseCollections(), locales.DatabaseTransactions(), locales.DatabaseReplication(),
				locales.DatabaseErrors(), locales.DatabaseFailedQueries(), locales.DatabaseAssertions(),
			},
		},
		{
			name: "oracle", proto: config.ProtocolOracle,
			monitor: dbMonitor{
				at: now, latency: 18 * time.Millisecond, version: "Oracle Database 19c",
				hasSessions: true, hasRates: true, hasTxn: true, hasCache: true,
				hasStorage: true, hasRepl: true,
				conn: 12, maxConn: 100, active: 3, idle: 9, cacheHit: 0.97,
				qps: 88.5, longQuery: 2 * time.Second, uptime: time.Hour,
				dbSize: 1 << 20, openTables: 42, memUsed: 1 << 30,
			},
			want: []string{
				locales.DatabaseCacheHit(), locales.DatabaseMemory(), locales.DatabaseOpenTables(),
				locales.DatabaseLongQuery(), locales.DatabaseUptime(), locales.DatabaseQueries(),
			},
		},
		{
			name: "hive", proto: config.ProtocolHive,
			monitor: dbMonitor{
				at: now, latency: 24 * time.Millisecond, version: "3.1.3",
				hasCounts: true, databases: 5, tables: 12,
			},
			want: []string{
				locales.DatabaseDatabases(), locales.DatabaseTables(), locales.DatabaseLatency(),
			},
		},
		{
			name: "presto", proto: config.ProtocolPresto,
			monitor: dbMonitor{
				at: now, latency: 30 * time.Millisecond, version: "Trino 451",
				hasRates: true, hasCounts: true, hasErrors: true,
				nodes: 3, running: 2, queued: 1, active: 2, conn: 2, qps: 4.2, failed: 1,
			},
			want: []string{
				locales.DatabaseNodes(), locales.DatabaseRunningQueries(),
				locales.DatabaseQueuedQueries(), locales.DatabaseFailedQueries(), locales.DatabaseQPS(),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, p := testApp(t)
			s := demoSession(a, tc.name, "db.example.com")
			s.Host.Protocol = tc.proto
			s.Host.Database = &config.DatabaseSettings{Name: "ss"}
			s.status = statusConnected
			s.db = &sql.DB{}
			if tc.proto == config.ProtocolMongo {
				// A document console has a client, not a SQL handle.
				s.db, s.dbState.mongo = nil, &mongo.Client{}
			}
			s.databaseStateInit()
			s.dbState.loaded = true
			s.dbState.monitor = tc.monitor
			s.dbState.monitorHistory = []float64{1, 2, 3, 4}
			a.left.page = leftSystem
			a.active = 0
			tt := ui.NewTester(a.View, float32(1280), float32(820))
			p.tt = tt
			tt.Frame()
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("missing %q; texts %q", want, tt.Texts())
				}
			}
		})
	}
}

// The monitor's fields keep the names serverStatus gives them, spaces
// included.
func TestMongoMonitorDecode(t *testing.T) {
	raw, err := bson.Marshal(bson.M{
		"version": "7.0.5",
		"transactions": bson.M{
			"totalCommitted": int64(12),
			"totalAborted":   int64(1),
		},
		"metrics": bson.M{
			"wiredTiger": bson.M{"cache": bson.M{
				"pages read into cache":          int64(10),
				"pages requested from the cache": int64(100),
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var st mongoServerStatus
	if err := bson.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if st.Version != "7.0.5" || st.Transactions.TotalCommitted != 12 ||
		st.Metrics.WiredTiger.Cache.PagesRead != 10 {
		t.Errorf("status %+v", st)
	}
}

// The definition keeps its text and colors keywords, types and strings
// as the SQL editor does.
func TestDatabaseDDLSpans(t *testing.T) {
	ddl := "create table \"t\" (id NUMBER(10) not null, name VARCHAR2(32) -- 名称\n);"
	th := editor.DefaultTheme(&ui.Theme{})
	spans, kinds := dbDDLTokens(ddl, th)
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Text)
	}
	if text.String() != ddl {
		t.Errorf("spans say %q", text.String())
	}
	colored := map[string]bool{}
	for i, span := range spans {
		colored[strings.TrimSpace(span.Text)] = kinds[i] != editor.TokenText
	}
	for _, want := range []string{"create", "NUMBER", "VARCHAR2", "-- 名称"} {
		if !colored[want] {
			t.Errorf("%q is not colored; spans %+v", want, spans)
		}
	}
	if kinds[0] != editor.TokenKeyword {
		t.Errorf("create in %v, want the keyword token", kinds[0])
	}
}

// Keep the compiler aware that UI is used by the screenshot test's tester.
var _ = ui.Ctrl

// The SQL console lays out the schema, editor and result grid without a
// server: a fake connection is enough for its first frame.
func TestDatabaseConsoleLayout(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "shop", "db.example.com")
	s.Host.Name = "MySQL 配置中心"
	s.Host.Protocol = config.ProtocolMySQL
	s.Host.Database = &config.DatabaseSettings{Name: "xxl_conf"}
	s.status = statusConnected
	s.db = &sql.DB{}
	s.databaseStateInit()
	s.dbState.tables = []string{
		"xxl_conf_env", "xxl_conf_node", "xxl_conf_node_log",
		"xxl_conf_node_register", "xxl_conf_project", "xxl_conf_user",
	}
	s.dbState.loaded = true
	s.dbState.views = []string{"active_users"}
	s.dbState.procedures = []string{"refresh_env"}
	s.dbState.routinesOpen = true
	s.dbState.routineTypes["refresh_env"] = dbObjectProcedure
	s.dbState.tableComments["xxl_conf_env"] = "订单环境配置"
	s.dbState.tableIndexes["xxl_conf_env"] = []string{
		"CREATE UNIQUE INDEX `idx_env` ON `xxl_conf_env` (`env`);",
		"CREATE INDEX `idx_title` ON `xxl_conf_env` (`title`);",
	}
	for i := 1; i <= 36; i++ {
		s.dbState.users = append(s.dbState.users, "user"+strconv.Itoa(i))
	}
	s.dbState.activeTable = "xxl_conf_env"
	s.dbState.expanded["xxl_conf_env"] = true
	s.dbState.tableColumns["xxl_conf_env"] = &dbTableColumns{loaded: true, cols: []dbColumn{
		{name: "id", typ: "bigint", pk: true},
		{name: "env", typ: "varchar(32)", comment: "环境"},
		{name: "title", typ: "varchar(128)"},
		{name: "order", typ: "int"},
		{name: "create_time", typ: "datetime"},
		{name: "app_code", typ: "varchar(64)"},
		{name: "ref_value", typ: "varchar(255)"},
	}}
	q := s.dbState.currentQuery()
	// A column's comment shows in the definition the hover card draws.
	if ddl := dbTableDDL(s, "xxl_conf_env"); !strings.Contains(ddl, "-- 环境") {
		t.Errorf("table definition lacks the column comment: %q", ddl)
	}
	q.name = "xxl_conf_env · 查询"
	q.code.Buffer.Set("-- 按环境排序，取生效中的配置\nSELECT id, env, title, `order`, create_time\nFROM xxl_conf_env\nWHERE env = 'dev'\nORDER BY `order` DESC;\n")
	q.columns = []string{"id", "env", "title", "order", "create_time", "app_code", "ref_value"}
	q.types = []string{"bigint", "varchar(32)", "varchar(128)", "int", "datetime", "varchar(64)", "varchar(255)"}
	q.rows = [][]string{
		{"1", "dev", "开发环境", "4", "2026-09-01 10:12:04", "olgame_order", "ad-match.callback.rate-map"},
		{"2", "pre", "预发环境", "2", "2026-09-01 10:12:04", "olgame_order", "ad-match.huawei.new.callback"},
		{"3", "preduct", "生产环境", "3", "2026-09-01 10:12:04", "olgame_order", "ad-match.log.app-eventdata"},
		{"4", "test", "测试环境", "1", "2026-09-01 10:12:04", "olgame_order", "ali-tor-assets.access-key"},
	}
	q.message = "4 rows"
	q.elapsed = 21 * time.Millisecond
	q.executed, q.total = 1, 2
	q.row = 0
	a.active = 0
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	tt.Frame()
	tt.Frame()
	tt.Frame()
	// A click on a cell chooses that cell, not the whole row; its menu
	// copies the value.
	if rect, ok := tt.Find("dev"); ok {
		tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
		tt.Frame()
		if s.dbState.cursorRow != q.row || s.dbState.cursorCol != 1 {
			t.Errorf("cell click: row %d col %d, want row %d col 1",
				s.dbState.cursorRow, s.dbState.cursorCol, q.row)
		}
		tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
		menu := strings.Join(tt.Menu(), "|")
		if !strings.Contains(menu, locales.Copy()) {
			t.Errorf("cell menu %q has no %q", menu, locales.Copy())
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	// A click on a row number chooses the row; Shift-click extends the
	// range, and a right-click on a cell of a chosen row copies the row.
	if gutter, ok := tt.Find(fmt.Sprintf(locales.DatabaseRowNumber(), 1)); ok {
		tt.ClickAt(ui.Point{X: gutter.X + gutter.W/2, Y: gutter.Y + gutter.H/2})
		tt.Frame()
		if s.dbState.cursorCol != -1 || q.row != 0 {
			t.Errorf("row click: row %d col %d", q.row, s.dbState.cursorCol)
		}
		if third, ok := tt.Find(fmt.Sprintf(locales.DatabaseRowNumber(), 3)); ok {
			tt.HoldModifiers(ui.Shift)
			tt.ClickAt(ui.Point{X: third.X + third.W/2, Y: third.Y + third.H/2})
			tt.HoldModifiers(0)
			tt.Frame()
			if q.row != 2 || s.dbState.selAnchor != 0 || s.dbState.cursorCol != -1 {
				t.Fatalf("shift click: row %d anchor %d col %d",
					q.row, s.dbState.selAnchor, s.dbState.cursorCol)
			}
			if cell, ok := tt.Find("dev"); ok {
				tt.RightClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y + cell.H/2})
				if err := tt.ChooseMenuItem(locales.Copy()); err != nil {
					t.Fatalf("copy a chosen row: %v", err)
				}
				if got := tt.Clipboard(); got != strings.Join(q.rows[0], "\t") {
					t.Errorf("copied %q, want the whole row %q", got, strings.Join(q.rows[0], "\t"))
				}
			}
			// Dragging a row number down takes the rows it passes.
			x, y := third.X+third.W/2, third.Y+third.H/2
			tt.Press(ui.Point{X: gutter.X + gutter.W/2, Y: gutter.Y + gutter.H/2}, 0)
			tt.Frame()
			tt.MoveTo(ui.Point{X: x, Y: y})
			tt.Frame()
			tt.Release(ui.Point{X: x, Y: y})
			tt.Frame()
			if q.row != 2 || s.dbState.selAnchor != 0 || s.dbState.cursorCol != -1 {
				t.Errorf("drag: row %d anchor %d col %d",
					q.row, s.dbState.selAnchor, s.dbState.cursorCol)
			}
		}
	}
	s.dbState.cursorCol = -1
	s.dbState.selAnchor = q.row
	tt.Frame()
	saveShot(t, tt, "database-console-en.png")
	tt.SetDark(true)
	tt.Frame()
	saveShot(t, tt, "database-console-dark-en.png")
	p.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	saveShot(t, tt, "database-console-zh.png")
	p.SetLocale("")
	tt.SetDark(false)
	st := &s.dbState
	st.databases = []string{"xxl_conf", "postgres"}
	tt.Frame()
	if err := tt.Click(locales.DatabaseSelect()); err != nil {
		t.Fatalf("open the database picker: %v", err)
	}
	if m := tt.Menu(); len(m) != 2 || m[0] != "xxl_conf" || m[1] != "postgres" {
		t.Errorf("database menu %q", m)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(locales.DatabaseRowLimit()); err != nil {
		t.Fatalf("open the row picker: %v", err)
	}
	menu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{locales.DatabaseAllRows(), locales.DatabaseCustomRows(), locales.DatabaseSetDefault()} {
		if !strings.Contains(menu, want) {
			t.Errorf("row menu %q has no %q", menu, want)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("active_users"); err != nil {
		t.Fatalf("view menu: %v", err)
	}
	viewMenu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{locales.DatabaseEditDefinition(), locales.DatabaseQueryData(), locales.DatabaseCopyName(), locales.Rename(), locales.Delete()} {
		if !strings.Contains(viewMenu, want) {
			t.Errorf("view menu %q has no %q", viewMenu, want)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("refresh_env"); err != nil {
		t.Fatalf("routine menu: %v", err)
	}
	routineMenu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{locales.DatabaseEditDefinition(), locales.DatabaseCopyName(), locales.Rename(), locales.Delete()} {
		if !strings.Contains(routineMenu, want) {
			t.Errorf("routine menu %q has no %q", routineMenu, want)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	// The SQL editor's menu keeps its own items and adds Run, which says
	// it runs the selection when there is one.
	q.code.SetSelections(editor.Selection{Anchor: 0, Head: 24})
	tt.Frame()
	tt.RightClickAt(ui.Point{X: 700, Y: 220})
	editorMenu := strings.Join(tt.Menu(), "|")
	if !strings.Contains(editorMenu, locales.DatabaseRun()) {
		t.Errorf("SQL editor menu %q has no %q", editorMenu, locales.DatabaseRun())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.settings.AI.Enabled = true
	st.aiOpen = true
	tt.Frame()
	tt.Frame()
	saveShot(t, tt, "database-console-ai.png")
	st.aiOpen = false
	tt.Frame()
	// The monitor stays beside the console when it is moved to the right.
	a.setMonitorOnRight(true)
	st.monitor = dbMonitor{
		at: time.Now(), latency: 12 * time.Millisecond, version: "MySQL 8.0.32",
		uptime: 41 * 24 * time.Hour, conn: 12, maxConn: 100, active: 3, idle: 9,
		qps: 42.5, tps: 6.2, slow: 4, cacheHit: 0.993,
		commitTotal: 12840, rollbackTotal: 7, slowTotal: 4,
		deadlocks: 0, lockWaits: 2, openTables: 120, openFiles: 40,
		dbSize: 125_000_000, longQuery: 2 * time.Second, longTxn: 0, waitLocks: 0,
		abortedConnects: 3, abortedClients: 1, replKnown: true, replRunning: true,
	}
	st.monitorHistory = []float64{12, 18, 15, 22, 30, 26, 35, 42}
	tt.Frame()
	tt.Frame()
	tt.Frame()
	tt.Frame()
	saveShot(t, tt, "database-console-monitor-right.png")
	if !a.monitorOnRight() || a.rightWidth == 0 {
		t.Errorf("monitor side %q, right column %v", a.monitorSide, a.rightWidth)
	}
	tt.Resize(float32(1280), float32(820))
	rows := make([][]string, 100)
	for i := range rows {
		rows[i] = []string{strconv.Itoa(i + 1), "dev", "开发环境", "4", "2026-09-01 10:12:04", "olgame_order", "ad-match.callback.rate-map"}
	}
	q.rows = rows
	q.row = 0
	tt.Frame()
	tt.Frame()
	saveShot(t, tt, "database-console-many-rows.png")
	st.cursorRow, st.cursorCol = 0, 1
	a.dbAddQuery(s)
	if len(st.queries) != 2 || st.active != 1 {
		t.Fatalf("added a query: %d tabs, active %d", len(st.queries), st.active)
	}
	a.dbCloseQuery(s, 1)
	if len(st.queries) != 1 || st.active != 0 {
		t.Fatalf("closed a query: %d tabs, active %d", len(st.queries), st.active)
	}
	got := formatSQL("select id, name from users where id = 1;")
	want := "SELECT id, name\nFROM users\nWHERE id = 1;"
	if got != want {
		t.Errorf("format SQL\n got %q\nwant %q", got, want)
	}
	got = formatSQL("-- keeps the comment\nselect count(*) from users where id in (1,2);")
	want = "-- keeps the comment\nSELECT count(*)\nFROM users\nWHERE id IN (1, 2);"
	if got != want {
		t.Errorf("format commented SQL\n got %q\nwant %q", got, want)
	}
	if names := dbFiltered([]string{"orders", "users"}, "US"); len(names) != 1 || names[0] != "users" {
		t.Errorf("filter tables %v", names)
	}
	text := "-- first\nSELECT 1;\nSELECT 2;"
	if got := dbStatementAt(text, 4); !strings.Contains(got, "SELECT 1") {
		t.Errorf("statement at the first statement %q", got)
	}
	if got := dbStatementAt(text, len(text)); !strings.Contains(got, "SELECT 2") || strings.Contains(got, "SELECT 1") {
		t.Errorf("statement at the end %q", got)
	}
	query := "SELECT * FROM xxl_conf_env."
	items := dbCompletionItems(s, query, len(query), "")
	if len(items) != 7 || items[0].Label != "id" {
		t.Errorf("column completions %+v", items)
	}
	if got := dbInsertIdent(s.Host, "order"); got != "`order`" {
		t.Errorf("quoted identifier %q", got)
	}
	if _, _, word := dbWordAt("SELECT * FROM xxl_conf_env WHERE id = 1", 18); word != "xxl_conf_env" {
		t.Errorf("hover word %q", word)
	}
	if got := dbTableNamed(&s.dbState, "public.xxl_conf_env.id"); got != "xxl_conf_env" {
		t.Errorf("hovered table %q", got)
	}
	if name, _ := hostBrand(&config.Host{Protocol: config.ProtocolMySQL}); name != "mysql" {
		t.Errorf("MySQL icon %q", name)
	}
	if name, _ := hostBrand(&config.Host{Protocol: config.ProtocolPostgres}); name != "postgresql" {
		t.Errorf("PostgreSQL icon %q", name)
	}
	items = dbCompletionItems(s, "SEL", 3, "SEL")
	if len(items) == 0 || items[0].Label != "SELECT" || items[0].Kind != editor.CompletionKeyword {
		t.Errorf("keyword completions %+v", items)
	}
	sql := q.code.Buffer.String()
	if i := strings.Index(sql, "xxl_conf_env"); i >= 0 {
		q.code.ShowHover(i, i+len("xxl_conf_env"), "", func() {
			a.dbTableCard(s, "xxl_conf_env")
		})
		tt.Frame()
		saveShot(t, tt, "database-table-hover.png")
	}
	a.settings.DatabaseRowLimit = 250
	if got := a.dbRowLimit(&dbQuery{}); got != 250 {
		t.Errorf("default row limit %d", got)
	}
	if got := a.dbRowLimit(&dbQuery{limit: 10}); got != 10 {
		t.Errorf("tab row limit %d", got)
	}
	a.settings.DatabaseRowLimit = -1
	if got := a.dbRowLimit(&dbQuery{}); got != -1 {
		t.Errorf("all rows limit %d", got)
	}
}

// Editing a saved database opens the Database page, not SSH.
func TestEditDatabaseOpensDatabasePage(t *testing.T) {
	a, p := testApp(t)
	h := &config.Host{
		ID: "db1", Name: "MySQL", Protocol: config.ProtocolMySQL, Addr: "db.example.com",
		Port: 3306, User: "conf", Auth: config.AuthPassword,
		Database: &config.DatabaseSettings{Name: "app"},
	}
	a.hosts.Add(h)
	a.openEditor(h, WindowMain)
	tt := editorWindow(t, a, p)
	if a.editor.protocol != editorDatabase || a.editor.dbKind != config.ProtocolMySQL {
		t.Fatalf("protocol %q, kind %q", a.editor.protocol, a.editor.dbKind)
	}
	if !tt.HasText(locales.FieldDatabaseKind()) || tt.HasText(locales.EditorPageSSH()) {
		t.Errorf("wrong page; texts %q", tt.Texts())
	}
	tt.Resize(float32(680), float32(540))
	tt.Frame()
	saveShot(t, tt, "editor-database-edit-en.png")
}
