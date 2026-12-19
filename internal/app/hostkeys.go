package app

import (
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The host keys window: what sshx trusts in known_hosts, to look at and to
// forget, as QuickTerm's host keys plugin does. Forgetting a key makes the
// next connection to that server ask for it again: the way out of a key that
// changed after a reinstall, when the app refuses to connect.

// hostKeysState is the window's state: the entries read when it opened, the
// line whose deletion a click asked for, and what reading failed with.
type hostKeysState struct {
	entries []config.KnownHostEntry
	pending int
	err     string
}

// loadHostKeys reads the file again, as it opened or after a deletion.
func (a *App) loadHostKeys() {
	entries, err := config.LoadKnownHosts()
	a.hostKeys.entries, a.hostKeys.pending, a.hostKeys.err = entries, 0, ""
	if err != nil {
		a.hostKeys.err = err.Error()
	}
}

// hostKeysWindow is its spec: a list, so wider than the plugin center.
var hostKeysWindow = WindowSpec{
	Kind:      WindowHostKeys,
	Title:     locales.HostKeysTitle,
	Width:     780,
	Height:    560,
	MinWidth:  620,
	MinHeight: 400,
}

// openHostKeys opens the window, reading the file each time it opens.
func (a *App) openHostKeys() {
	if !a.windowOpen(WindowHostKeys) {
		a.loadHostKeys()
	}
	a.openWindow(hostKeysWindow, a.hostKeysView)
}

// hostKeysView is the window: the note, then the keys, one a row.
func (a *App) hostKeysView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14, 12, 14), s.Gap(10)).Children(func() {
		ui.Text(locales.HostKeysNote()).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.MaxLines(3))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.hostKeys.err != "" {
			ui.Text(a.hostKeys.err).Style(s.FontSize(11), s.TextColor(theme.Danger)).Selectable()
		}
		if len(a.hostKeys.entries) == 0 {
			widgets.Muted(locales.HostKeysEmpty())
			return
		}
		scrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			for _, e := range a.hostKeys.entries {
				a.hostKeyRow(e)
			}
		})
	})
}

// hostKeyRow is one line: its hosts, its key and fingerprint, and the button
// that forgets it, which asks once more with a second click.
func (a *App) hostKeyRow(e config.KnownHostEntry) {
	row := ui.Row().Key(e.Line).Style(s.Gap(10), s.Align(s.Center), s.Padding(6, 8, 6, 8), s.Radius(6), s.BorderWidth(1), s.BorderColor(theme.Border))
	row.Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			hosts := strings.Join(e.Hosts, ", ")
			if e.Hashed() {
				hosts = locales.HostKeysHashed()
			}
			if e.Marker != "" {
				hosts = e.Marker + " " + hosts
			}
			ui.Text(hosts).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0))
			ui.Text(e.KeyType+"  "+e.Fingerprint()).Style(s.FontSize(10), s.TextColor(theme.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.hostKeys.pending == e.Line {
			ui.PrimaryButton(locales.HostKeysConfirm()).OnClick(func() {
				defer touch()

				a.forgetHostKey(e.Line)
			})
			// TODO(mygo 1.0): this handler changes a.hostKeys.pending, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.hostKeys.pending = 0
			})
		} else if ui.Button(locales.HostKeysDelete()).Clicked() {
			a.hostKeys.pending = e.Line
		}
	})
}

// forgetHostKey deletes the line from known_hosts and reads the file again.
func (a *App) forgetHostKey(line int) {
	if err := config.DeleteKnownHosts(map[int]bool{line: true}); err != nil {
		a.hostKeys.err = err.Error()
		return
	}
	a.loadHostKeys()
}
