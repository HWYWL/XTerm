package app

import (
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// databasePage is the editor's page of a MySQL or PostgreSQL server: its
// address, login and the database to open.
func (a *App) databasePage(c *ui.Context, ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	mysql := ed.protocol == editorMySQL
	_ = mysql
	ui.Form(c, func() {
		ui.Fieldset(c, locales.SectionGeneral(), func() {
			ui.Field(c, locales.FieldName(), func() {
				input(ui.TextInput(c, &ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(c, locales.FieldHost(), func() {
				input(ui.TextInput(c, &ed.addr).Placeholder("db.example.com").AutoFocus())
			}).Description(locales.DatabaseHostHint()).Error(errs[fieldAddr])
			ui.Field(c, locales.FieldPort(), func() {
				input(ui.TextInput(c, &ed.port).Width(100))
			}).Error(errs[fieldPort])
			ui.Field(c, locales.FieldDatabase(), func() {
				input(ui.TextInput(c, &ed.dbName).Placeholder("app"))
			}).Description(locales.DatabaseNameHint())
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

func (ed *connEditor) databaseProblems(errs map[editorField]string) {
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
	h.Protocol = ed.protocol
	if ed.protocol == editorPostgres {
		h.Protocol = config.ProtocolPostgres
	} else {
		h.Protocol = config.ProtocolMySQL
	}
	h.Redis, h.Object, h.ADB, h.RDP, h.VNC, h.WSL, h.Serial = nil, nil, nil, nil, nil, nil, nil
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.Addr = strings.TrimSpace(ed.addr)
	h.Port, _ = strconv.Atoi(strings.TrimSpace(ed.port))
	h.User = strings.TrimSpace(ed.user)
	h.Auth = config.AuthPassword
	h.KeyPath = ""
	h.NoMonitor = true
	h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
	h.Proxy, h.Tunnels = nil, nil
	h.Database = &config.DatabaseSettings{Name: strings.TrimSpace(ed.dbName)}
}
