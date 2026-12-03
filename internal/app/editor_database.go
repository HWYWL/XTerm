package app

import (
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// databasePage is the editor's page of a database server: its engine,
// address, login and the database to open.
func (a *App) databasePage(c *ui.Context, ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	kinds := []string{
		locales.DatabaseKindMySQL(), locales.DatabaseKindTiDB(), locales.DatabaseKindOceanBase(),
		locales.DatabaseKindPostgres(),
		locales.DatabaseKindSQLServer(),
		locales.DatabaseKindOracle(), locales.DatabaseKindSQLite(),
		locales.DatabaseKindPresto(), locales.DatabaseKindHive(), locales.DatabaseKindMongo(),
	}
	values := []string{
		config.ProtocolMySQL, config.ProtocolTiDB, config.ProtocolOceanBase,
		config.ProtocolPostgres,
		config.ProtocolSQLServer,
		config.ProtocolOracle, config.ProtocolSQLite,
		config.ProtocolPresto, config.ProtocolHive, config.ProtocolMongo,
	}
	at := indexOfString(values, ed.dbKind)
	if at < 0 {
		at = 0
	}
	chosen := kinds[at]
	ui.Form(c, func() {
		ui.Fieldset(c, locales.SectionGeneral(), func() {
			ui.Field(c, locales.FieldName(), func() {
				input(ui.TextInput(c, &ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(c, locales.FieldDatabaseKind(), func() {
				if ui.Select(c, &chosen, kinds).Width(220).Changed() {
					old := ed.dbKind
					ed.dbKind = values[indexOfString(kinds, chosen)]
					if old != ed.dbKind && !sameDatabaseFamily(old, ed.dbKind) && isDefaultPort(ed.port,
						"3306", "4000", "2881", "5432", "1433", "1521", "0", "8080", "10000", "27017") {
						ed.port = strconv.Itoa(config.DatabaseDefaultPort(ed.dbKind))
					}
				}
			}).Description(locales.DatabaseKindHint())
			ui.Field(c, locales.FieldHost(), func() {
				input(ui.TextInput(c, &ed.addr).Placeholder("db.example.com").AutoFocus())
			}).Description(locales.DatabaseHostHint()).Error(errs[fieldAddr])
			ui.Field(c, locales.FieldPort(), func() {
				input(ui.TextInput(c, &ed.port).Width(100))
			}).Error(errs[fieldPort])
			ui.Field(c, locales.FieldDatabase(), func() {
				input(ui.TextInput(c, &ed.dbName).Placeholder("app"))
			}).Description(locales.DatabaseNameHint())
			ui.Field(c, locales.FieldDatabaseParams(), func() {
				input(ui.TextInput(c, &ed.dbParams).Placeholder("authSource=admin&tls=true"))
			}).Description(locales.DatabaseParamsHint())
		})
		ui.Fieldset(c, locales.SectionAuth(), func() {
			ui.Field(c, locales.FieldUser(), func() {
				input(ui.TextInput(c, &ed.user).Placeholder("root"))
			}).Error(errs[fieldUser])
			a.passwordField(c, ed, "database", locales.FieldPassword(), &ed.password, input)
			ui.Field(c, "", func() {
				ui.Checkbox(c, &ed.remember, locales.RememberPassword())
			})
		})
		ui.Fieldset(c, locales.SectionAdvanced(), func() {
			ui.Field(c, locales.FieldNotes(), func() {
				input(ui.TextArea(c, &ed.notes).Lines(2, 4))
			})
		})
	})
}

func indexOfString(list []string, value string) int {
	for i, s := range list {
		if s == value {
			return i
		}
	}
	return 0
}

// sameDatabaseFamily tells whether two engines speak the same protocol, so
// switching between them keeps the port the user gave: MySQL and its
// forks all talk the MySQL wire protocol.
func sameDatabaseFamily(a, b string) bool {
	mysql := func(p string) bool {
		return p == config.ProtocolMySQL || p == config.ProtocolTiDB || p == config.ProtocolOceanBase
	}
	return mysql(a) && mysql(b)
}

func (ed *connEditor) databaseProblems(errs map[editorField]string) {
	if ed.dbKind == config.ProtocolSQLite {
		return // a file path, no host, port or login
	}
	if strings.TrimSpace(ed.addr) == "" {
		errs[fieldAddr] = locales.ErrHostRequired()
	}
	if port, err := strconv.Atoi(strings.TrimSpace(ed.port)); err != nil || port < 1 || port > 65535 {
		errs[fieldPort] = locales.ErrPortInvalid()
	}
	if strings.TrimSpace(ed.user) == "" {
		errs[fieldUser] = locales.ErrUserRequired()
	}
}

func (a *App) saveDatabase(h *config.Host, ed *connEditor) {
	h.Protocol = ed.dbKind
	if h.Protocol == "" {
		h.Protocol = config.ProtocolMySQL
	}
	h.Redis, h.Object, h.ADB, h.RDP, h.VNC, h.WSL, h.Serial = nil, nil, nil, nil, nil, nil, nil
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.Addr = strings.TrimSpace(ed.addr)
	h.Port, _ = strconv.Atoi(strings.TrimSpace(ed.port))
	h.User = strings.TrimSpace(ed.user)
	h.Auth = config.AuthPassword
	h.KeyPath = ""
	a.keepLogin(h, ed.password, ed.remember, ed.readingSecret)
	h.NoMonitor = true
	h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
	h.Proxy, h.Tunnels = nil, nil
	h.Database = &config.DatabaseSettings{
		Name:   strings.TrimSpace(ed.dbName),
		Params: strings.TrimSpace(ed.dbParams),
	}
}
