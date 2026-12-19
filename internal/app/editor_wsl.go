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
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.name in a *ui.Signal and pass it
				input(ui.TextInput(&ed.name).Placeholder(locales.FieldWSLNamePlaceholder()))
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
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ui.Select(&choice, options).Style(s.Width(220)).Changed() {
						if choice == locales.WslDefaultDistro() {
							ed.wslDistro = ""
						} else {
							ed.wslDistro = choice
						}
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ed.wslLoading {
						ui.Row().Style(s.Gap(6), s.Height(28)).Children(func() {
							ui.Spinner().Style(s.FontSize(14), s.TextColor(theme.TextMuted))
							ui.Text(locales.WslScanning()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
						})
					} else if ui.Button(locales.WslRefresh()).Clicked() {
						a.loadWSLDistros(ed)
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !wsl.Supported() {
					ui.Text(locales.WslNotInstalled()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				} else if len(ed.wslDistros) == 0 {
					ui.Text(locales.WslNoneFound()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				}
			}).Description(locales.WslHint())
			ui.Field(locales.FieldUser(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.wslUser in a *ui.Signal and pass it
				input(ui.TextInput(&ed.wslUser).Placeholder(locales.FieldWSLUserPlaceholder()))
			}).Description(locales.WslUserHint()).Error(errs[fieldWSLUser])
			ui.Field(locales.FieldWSLDirectory(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.wslDir in a *ui.Signal and pass it
				input(ui.TextInput(&ed.wslDir).Placeholder("/home/me"))
			}).Description(locales.WslDirectoryHint()).Error(errs[fieldWSLDir])
			ui.Field(locales.FieldWSLCommand(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.wslCommand in a *ui.Signal and pass it
				input(ui.TextInput(&ed.wslCommand).Placeholder(locales.FieldWSLCommandPlaceholder()))
			}).Description(locales.WslCommandHint())
			ui.Field(locales.FieldNotes(), func() {
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.notes in a *ui.Signal and pass it
				ui.TextArea(&ed.notes).Lines(2, 4)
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
