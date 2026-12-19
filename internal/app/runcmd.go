package app

import (
	"slices"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The one-off command window: a script run on a host without a terminal. A
// session connected to the host runs it on a new channel of its connection;
// another host is dialed with the saved secret and closed after. The output
// is there to read, select and copy, as the terminal's is.

// runCmdState is the window's state: the host chosen, by ID, the script, what
// running wrote and failed with, and whether it runs now.
type runCmdState struct {
	host   string
	script string
	out    string
	err    string
	// who is the title of the host the output is from, "" before a run; clipped
	// says the output was cut to its last runCmdOutLimit bytes.
	who     string
	clipped bool
	busy    bool
}

// runCmdOutLimit is how much of a script's output the window shows: the end of
// it, as a terminal shows.
const runCmdOutLimit = 128 << 10

// runCmdWindow is its spec: the script and its output stack, so taller than
// the plugin center.
var runCmdWindow = WindowSpec{
	Kind:      WindowRunCmd,
	Title:     locales.RunCmdTitle,
	Width:     820,
	Height:    580,
	MinWidth:  640,
	MinHeight: 420,
}

// openRunCmd opens the window, choosing a host for it the first time: the one
// in front, or the first saved.
func (a *App) openRunCmd() {
	if !a.windowOpen(WindowRunCmd) {
		a.pickRunCmdHost()
	}
	a.openWindow(runCmdWindow, a.runCmdView)
}

// pickRunCmdHost keeps the host chosen while it is still saved, and chooses
// the one in front, or else the first saved, for a window that has none.
func (a *App) pickRunCmdHost() {
	if h := a.hosts.Host(a.runCmd.host); h != nil && !h.Deleted() {
		return
	}
	a.runCmd.host = ""
	if s := a.current(); s != nil && s.Host != nil {
		a.runCmd.host = s.Host.ID
		return
	}
	if live := a.hosts.Live(); len(live) > 0 {
		a.runCmd.host = live[0].ID
	}
}

// hostLabels are the hosts' titles as the window's list shows them: a title
// two hosts share takes their target too, so that a row picks one of them.
func hostLabels(hosts []*config.Host) []string {
	shared := map[string]int{}
	for _, h := range hosts {
		shared[h.Title()]++
	}
	labels := make([]string, len(hosts))
	for i, h := range hosts {
		labels[i] = h.Title()
		if shared[labels[i]] > 1 {
			labels[i] += " · " + h.Target()
		}
	}
	return labels
}

// runCmdView is the window: the note, the host and the script with the button
// that runs it, then the output.
func (a *App) runCmdView() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 14, 12, 14), style.Gap(10)).Children(func() {
		ui.Text(locales.RunCmdNote()).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.MaxLines(3))
		hosts := a.hosts.Live()
		if len(hosts) == 0 {
			widgets.Muted(locales.RunCmdNoHosts())
			return
		}
		a.runCmdHostRow(hosts)
		ui.Field(locales.RunCmdScript(), func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.runCmd.script in a *ui.Signal and pass it
			textArea(&a.runCmd.script).Lines(4, 8).Style(style.Font("monospace"), style.Width(style.Fill))
		})
		a.runCmdOutput()
	})
}

// runCmdHostRow is the host to run on and the button, which waits for a
// script and for the run before it.
func (a *App) runCmdHostRow(hosts []*config.Host) {
	labels := hostLabels(hosts)
	i := slices.IndexFunc(hosts, func(h *config.Host) bool { return h.ID == a.runCmd.host })
	if i < 0 {
		// The host chosen was deleted while the window was open.
		i = 0
		a.runCmd.host = hosts[0].ID
	}
	chosen := labels[i]
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selectInput(&chosen, labels).Label(locales.RunCmdHost()).Style(style.Width(320)).Changed() {
			if i := slices.Index(labels, chosen); i >= 0 {
				a.runCmd.host = hosts[i].ID
			}
		}
		ui.Spacer()
		label := locales.RunCmdRun()
		if a.runCmd.busy {
			label = locales.RunCmdRunning()
		}
		ready := !a.runCmd.busy && strings.TrimSpace(a.runCmd.script) != ""
		ui.PrimaryButton(label).Disabled(!ready).OnClick(func() {
			defer touch()

			a.runRunCmd()
		})
	})
}

// runCmdOutput is what the last run wrote, with its host, what it failed with,
// and the note of a clipped output.
func (a *App) runCmdOutput() {
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(locales.RunCmdOutput()).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.runCmd.who != "" {
			ui.Text(a.runCmd.who).Style(style.FontSize(11), style.SingleLine(true), style.MinWidth(0))
		}
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.runCmd.err != "" {
			ui.Text(a.runCmd.err).Style(style.FontSize(11), style.TextColor(theme.Danger), style.SingleLine(true))
		}
	})
	scrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		if a.runCmd.who == "" {
			widgets.Muted(locales.RunCmdIdle())
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.runCmd.clipped {
			ui.Text(locales.RunCmdClipped(formatSize(runCmdOutLimit))).Style(style.FontSize(10), style.TextColor(theme.TextMuted))
		}
		ui.Text(a.runCmd.out).Style(style.Font("monospace"), style.FontSize(11)).Selectable()
	})
}

// runRunCmd runs the script on the host chosen, and shows what it wrote when
// the goroutine that runs it calls back on the UI thread.
func (a *App) runRunCmd() {
	if a.runCmd.busy {
		return
	}
	script := a.runCmd.script
	if strings.TrimSpace(script) == "" {
		return
	}
	h := a.hosts.Host(a.runCmd.host)
	if h == nil || h.Deleted() {
		a.runCmd.err = locales.RunCmdNoHosts()
		return
	}
	a.runCmd.busy, a.runCmd.out, a.runCmd.err, a.runCmd.clipped = true, "", "", false
	a.runCmd.who = h.Title()
	a.runOnHost(h, script, func(out string, err error) {
		a.runCmd.busy = false
		a.runCmd.err = describeError(err)
		a.runCmd.out, a.runCmd.clipped = clipRunCmd(out)
	})
}

// clipRunCmd is the output the window shows: all of it, or its last
// runCmdOutLimit bytes from the start of a line, and whether it took any away.
func clipRunCmd(out string) (string, bool) {
	if len(out) <= runCmdOutLimit {
		return out, false
	}
	cut := out[len(out)-runCmdOutLimit:]
	if i := strings.IndexByte(cut, '\n'); i >= 0 && i+1 < len(cut) {
		cut = cut[i+1:]
	}
	// The cut may fall in the middle of a character: its tail goes with the
	// bytes left out.
	for len(cut) > 0 && cut[0]&0xC0 == 0x80 {
		cut = cut[1:]
	}
	return cut, true
}
