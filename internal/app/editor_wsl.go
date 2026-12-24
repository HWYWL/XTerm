package app

import (
	"context"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/wsl"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wslPage is the editor's page of a WSL host: the distribution on this
// computer, its account and folder, and a command before its shell.
func (a *App) wslPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				input(textInput(&ed.name).Placeholder(locales.FieldWSLNamePlaceholder()).Element)
			})
			ui.Field(locales.FieldWSLDistro(), func() {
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
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					selectInput(&choice, options).Style(s.Width(220)).OnChange(func() {
						defer touch()

						if choice == locales.WslDefaultDistro() {
							ed.wslDistro = ""
						} else {
							ed.wslDistro = choice
						}
					})
					if ed.wslLoading {
						ui.Row().Style(s.Gap(6), s.Height(28)).Children(func() {
							ui.Spinner().Style(s.FontSize(14), s.TextColor(theme.TextMuted))
							ui.Text(locales.WslScanning()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
						})
					} else {
						ui.Button(locales.WslRefresh()).OnClick(func() {
							defer touch()

							a.loadWSLDistros(ed)
						})
					}
				})
				if !wsl.Supported() {
					ui.Text(locales.WslNotInstalled()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				} else if len(ed.wslDistros) == 0 {
					ui.Text(locales.WslNoneFound()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				}
			}).Description(locales.WslHint())
			ui.Field(locales.FieldUser(), func() {
				input(textInput(&ed.wslUser).Placeholder(locales.FieldWSLUserPlaceholder()).Element)
			}).Description(locales.WslUserHint()).Error(errs[fieldWSLUser])
			ui.Field(locales.FieldWSLDirectory(), func() {
				input(textInput(&ed.wslDir).Placeholder("/home/me").Element)
			}).Description(locales.WslDirectoryHint()).Error(errs[fieldWSLDir])
			ui.Field(locales.FieldWSLCommand(), func() {
				input(textInput(&ed.wslCommand).Placeholder(locales.FieldWSLCommandPlaceholder()).Element)
			}).Description(locales.WslCommandHint())
			ui.Field(locales.FieldNotes(), func() {
				textArea(&ed.notes).Lines(2, 4)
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
