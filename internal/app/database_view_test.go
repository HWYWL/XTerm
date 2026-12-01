package app

import (
	"database/sql"
	"strings"
	"testing"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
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
}

func TestDatabaseSQLSplit(t *testing.T) {
	got := splitSQL("select ';' as x; update t set a=1;")
	if len(got) != 2 || !strings.Contains(got[0], "';'") {
		t.Fatalf("split %q", got)
	}
	if !dbReadOnly("WITH x AS (SELECT 1) SELECT * FROM x") || dbReadOnly("delete from t") || dbReadOnly("SELECT 1; DELETE FROM t") {
		t.Error("read-only detection")
	}
	h := &config.Host{Protocol: config.ProtocolPostgres, Addr: "127.0.0.1", User: "u", Database: &config.DatabaseSettings{Name: "db"}}
	if dsn := databaseDSN(h, "p"); !strings.HasPrefix(dsn, "postgres://") {
		t.Errorf("dsn %q", dsn)
	}
}

// Keep the compiler aware that UI is used by the screenshot test's tester.
var _ = ui.Ctrl

// The SQL console lays out the schema, editor and result grid without a
// server: a fake connection is enough for its first frame.
func TestDatabaseConsoleLayout(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "shop", "db.example.com")
	s.Host.Protocol = config.ProtocolMySQL
	s.Host.Database = &config.DatabaseSettings{Name: "shop"}
	s.status = statusConnected
	s.db = &sql.DB{}
	s.databaseStateInit()
	s.dbState.tables = []string{"orders", "users"}
	s.dbState.loaded = true
	s.dbState.views = []string{"active_users"}
	s.dbState.collations, s.dbState.users = 12, 3
	s.dbState.columns = []string{"id", "name"}
	s.dbState.rows = [][]string{{"1", "alice"}, {"2", "bob"}}
	s.dbState.message = "2 rows"
	a.active = 0
	tt := ui.NewTester(a.View, 1280, 820)
	p.tt = tt
	tt.Frame()
	saveShot(t, tt, "database-console-en.png")
	st := &s.dbState
	st.query, st.selFrom, st.selTo = "SELECT 1; SELECT 2;", 0, 9
	if got := selectedSQL(st); got != "SELECT 1;" {
		t.Errorf("selected SQL %q", got)
	}
	st.selFrom, st.selTo = 0, 0
	if selectedSQL(st) != "" {
		t.Error("an empty selection produced SQL")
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
	tt.SetSize(680, 540)
	tt.Frame()
	saveShot(t, tt, "editor-database-edit-en.png")
}
