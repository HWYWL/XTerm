package app

import (
	"context"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/wsl"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// wslPage is the editor's page of a WSL host: the distribution on this
// computer, its account and folder, and a command before its shell.
func (a *App) wslPage(c *ui.Context, ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(c, func() {
		ui.Fieldset(c, locales.SectionGeneral(), func() {
			ui.Field(c, locales.FieldName(), func() {
				input(ui.TextInput(c, &ed.name).Placeholder(locales.FieldWSLNamePlaceholder()))
			})
			ui.Field(c, locales.FieldWSLDistro(), func() {
				options := []string{locales.WslDefaultDistro()}
				found := ed.wslDistro == ""
				for _, d := range ed.wslDistros {
					if d == ed.wslDistro {
						found = true
					}
					options = append(options, d)
				}
				if !found && ed.wslDistro != "" {
					options = append(options, ed.wslDistro)
				}
				choice := ed.wslDistro
				if choice == "" {
					choice = options[0]
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Select(c, &choice, options).Width(220).Changed() {
						if choice == locales.WslDefaultDistro() {
							ed.wslDistro = ""
						} else {
							ed.wslDistro = choice
						}
					}
					if ed.wslLoading {
						ui.Row(c).Gap(6).Height(28).Children(func() {
							ui.Spinner(c).FontSize(14).TextColor(theme.TextMuted)
							ui.Text(c, locales.WslScanning()).FontSize(12).TextColor(theme.TextMuted)
						})
					} else if ui.Button(c, locales.WslRefresh()).Clicked() {
						a.loadWSLDistros(ed)
					}
				})
				if !wsl.Supported() {
					ui.Text(c, locales.WslNotInstalled()).FontSize(12).TextColor(theme.TextMuted)
				} else if len(ed.wslDistros) == 0 {
					ui.Text(c, locales.WslNoneFound()).FontSize(12).TextColor(theme.TextMuted)
				}
			}).Description(locales.WslHint())
			ui.Field(c, locales.FieldUser(), func() {
				input(ui.TextInput(c, &ed.wslUser).Placeholder(locales.FieldWSLUserPlaceholder()))
			}).Description(locales.WslUserHint()).Error(errs[fieldWSLUser])
			ui.Field(c, locales.FieldWSLDirectory(), func() {
				input(ui.TextInput(c, &ed.wslDir).Placeholder("/home/me"))
			}).Description(locales.WslDirectoryHint()).Error(errs[fieldWSLDir])
			ui.Field(c, locales.FieldWSLCommand(), func() {
				input(ui.TextInput(c, &ed.wslCommand).Placeholder(locales.FieldWSLCommandPlaceholder()))
			}).Description(locales.WslCommandHint())
			ui.Field(c, locales.FieldNotes(), func() {
				ui.TextArea(c, &ed.notes).Lines(2, 4)
			})
		})
	})
}

// loadWSLDistros asks wsl.exe for the installed distributions off the
// window thread, and redraws the page when they arrive.
func (a *App) loadWSLDistros(ed *connEditor) {
	if ed.wslLoading {
		return
	}
	ed.wslLoading = true
	a.redraw()
	go func() {
		start := time.Now()
		distros := wsl.Distros(context.Background())
		// Keep the spinner up long enough to be seen when wsl.exe answers
		// at once.
		if wait := 220*time.Millisecond - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
		a.post(func() {
			ed.wslLoading = false
			ed.wslDistros = distros
			a.redraw()
		})
	}()
}

// wslProblems are what is wrong with the WSL page: an account or folder
// wsl.exe cannot take.
func (ed *connEditor) wslProblems(errs map[editorField]string) {
	if !wsl.ValidUser(strings.TrimSpace(ed.wslUser)) {
		errs[fieldWSLUser] = locales.ErrWSLUser()
	}
	if !wsl.ValidDirectory(strings.TrimSpace(ed.wslDir)) {
		errs[fieldWSLDir] = locales.ErrWSLDirectory()
	}
}

// saveWSL saves the WSL page into h: a local distribution, not a host
// reached over the network.
func (a *App) saveWSL(h *config.Host, ed *connEditor) {
	desktopHost(h, ed)
	h.Protocol = config.ProtocolWSL
	h.Name = strings.TrimSpace(ed.name)
	h.Notes = ed.notes
	h.Addr, h.Port, h.User = "", 0, strings.TrimSpace(ed.wslUser)
	h.Auth = config.AuthPassword
	h.NoMonitor = false
	h.KeyPath = ""
	h.Proxy, h.Tunnels = nil, nil
	h.WSL = &config.WSLSettings{
		Distro:    strings.TrimSpace(ed.wslDistro),
		User:      strings.TrimSpace(ed.wslUser),
		Directory: strings.TrimSpace(ed.wslDir),
		Command:   strings.TrimSpace(ed.wslCommand),
	}
}
