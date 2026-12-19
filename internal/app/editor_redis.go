package app

import (
	"net"
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// redisPage is the editor's page of a Redis host: whether it is a
// standalone server or a cluster, where it is, and how to log in. Its
// command line is the terminal's, so it has no page of its own here.
func (a *App) redisPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.name in a *ui.Signal and pass it
				input(ui.TextInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(locales.FieldRedisMode(), func() {
				modes := []string{locales.RedisStandalone(), locales.RedisCluster()}
				chosen := modes[0]
				if ed.cluster {
					chosen = modes[1]
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Select(&chosen, modes).Style(style.Width(160)).Changed() {
					ed.cluster = chosen == modes[1]
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ed.cluster {
				ui.Field(locales.FieldRedisSeeds(), func() {
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.seeds in a *ui.Signal and pass it
					ui.TextArea(&ed.seeds).Lines(3, 6).Placeholder(locales.RedisSeedsPlaceholder())
				}).Error(errs[fieldSeeds]).Description(locales.RedisSeedsHint())
			} else {
				ui.Field(locales.FieldHost(), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.addr in a *ui.Signal and pass it
					input(ui.TextInput(&ed.addr).Placeholder(locales.FieldHostPlaceholder()).AutoFocus())
				}).Error(errs[fieldAddr])
				ui.Field(locales.FieldPort(), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.port in a *ui.Signal and pass it
					input(ui.TextInput(&ed.port).Style(style.Width(90)))
				}).Error(errs[fieldPort])
				ui.Field(locales.FieldRedisDB(), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.db in a *ui.Signal and pass it
					input(ui.TextInput(&ed.db).Style(style.Width(90)))
				}).Error(errs[fieldDB])
			}
			ui.Field(locales.FieldNotes(), func() {
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.notes in a *ui.Signal and pass it
				ui.TextArea(&ed.notes).Lines(2, 4)
			})
		})
		ui.Fieldset(locales.SectionAuth(), func() {
			a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input)
			a.rememberField(&ed.remember, false)
		})
	})
}

// redisProblems are what is wrong with the Redis page's fields: the
// address of a standalone server, the seeds of a cluster, and the database,
// which Redis keeps from 0 to 15.
func (ed *connEditor) redisProblems(errs map[editorField]string) {
	if ed.cluster {
		seeds := redisSeedLines(ed.seeds)
		if len(seeds) == 0 {
			errs[fieldSeeds] = locales.ErrRedisSeedsRequired()
			return
		}
		for _, s := range seeds {
			if !validRedisAddr(s) {
				errs[fieldSeeds] = locales.ErrRedisSeedInvalid(s)
				return
			}
		}
		return
	}
	if strings.TrimSpace(ed.addr) == "" {
		errs[fieldAddr] = locales.ErrHostRequired()
	}
	if port, err := strconv.Atoi(strings.TrimSpace(ed.port)); err != nil || port < 1 || port > 65535 {
		errs[fieldPort] = locales.ErrPortInvalid()
	}
	if db, err := strconv.Atoi(strings.TrimSpace(ed.db)); err != nil || db < 0 || db > 15 {
		errs[fieldDB] = locales.ErrRedisDBInvalid()
	}
}

// saveRedis saves the Redis page into h: its protocol, address or seeds,
// database, and the password, which is the credential store's as any other
// host's.
func (a *App) saveRedis(h *config.Host, ed *connEditor) {
	h.Protocol = config.ProtocolRedis
	h.Object, h.Serial, h.ADB, h.RDP, h.VNC, h.WSL = nil, nil, nil, nil, nil, nil
	if h.Redis == nil {
		h.Redis = &config.RedisSettings{}
	}
	h.Name, h.Addr, h.Notes = strings.TrimSpace(ed.name), strings.TrimSpace(ed.addr), ed.notes
	h.User, h.Auth, h.KeyPath = "", config.AuthPassword, ""
	h.TermType, h.Backspace, h.Delete, h.Encoding = strings.TrimSpace(ed.termType), ed.backspace, ed.delete, ed.encoding
	if h.TermType == config.DefaultTermType {
		h.TermType = ""
	}
	h.NoMonitor = true
	// The way to it — a proxy, a jump host, tunnels on the jump host's
	// connection — is its own pages' (redis_session.go).
	a.saveProxy(h, &ed.proxy)
	h.Tunnels = ed.tunnels.result()
	a.keepProxySecret(h, ed.remember, ed.readingProxySecret)
	h.Redis.Cluster = ed.cluster
	if ed.cluster {
		h.Redis.Seeds, h.Redis.DB = redisSeedLines(ed.seeds), 0
		h.Port = 0
	} else {
		h.Redis.Seeds = nil
		h.Port, _ = strconv.Atoi(strings.TrimSpace(ed.port))
		h.Redis.DB, _ = strconv.Atoi(strings.TrimSpace(ed.db))
	}
	a.keepLogin(h, ed.password, ed.remember, ed.readingSecret)
}

// redisSeedLines are the seed nodes typed, one a line, without the empty
// lines and the spaces around them.
func redisSeedLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// validRedisAddr tells whether s is a host and port, as a seed is.
func validRedisAddr(s string) bool {
	host, port, err := net.SplitHostPort(s)
	if err != nil || strings.TrimSpace(host) == "" {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}
