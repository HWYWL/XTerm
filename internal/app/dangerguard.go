package app

import (
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The guard of the danger rules: the Enter that would run a command the rules
// catch is held until the user says yes, as the original holds it. A high
// rule's command asks for the rule's name to be typed out, a hint's for one
// confirmation. The keys typed so far have already gone to the shell, which
// is how a terminal works, so cancelling clears the line there with Ctrl+U
// rather than leaving it at the prompt for the next Enter.

// dangerGuardState is the command the guard holds: what it says, and how the
// two answers reach the shell.
type dangerGuardState struct {
	line string
	rule config.DangerRule
	// send runs the command the guard held: the Enter it took, and the count
	// for the assets window. clear takes the line back off the shell.
	send, clear func()
	// typed is what the user has typed of the rule's name, for a high rule.
	typed string
}

// dangerGuardWindow is the guard's window: modal to the main window, so that
// nothing goes on under it while the answer is pending.
var dangerGuardWindow = WindowSpec{
	Kind:      WindowDangerGuard,
	Title:     locales.DangerGuardTitle,
	Width:     520,
	Height:    300,
	MinWidth:  440,
	MinHeight: 280,
	Modal:     true,
}

// dangerKey holds the Enter that would run a command the rules catch, and
// reports whether it took the key.
func (a *App) dangerKey(s *Session, p *pane, mods ui.Modifiers, key ui.Key) bool {
	if mods != 0 || key != ui.KeyEnter || !a.pluginOn(pluginDanger) {
		return false
	}
	line := strings.TrimSpace(s.cmdLine)
	if line == "" {
		return false
	}
	m := a.dangerHit(line, s.cmdEdited)
	if m == nil {
		return false
	}
	// The line is the guard's now: the next Enter starts another one.
	s.cmdLine, s.cmdEdited = "", false
	a.askDanger(p, line, m)
	return true
}

// askDanger opens the guard's window on the command, which runs only if the
// user says yes.
func (a *App) askDanger(p *pane, line string, m *dangerMatch) {
	a.danger.blocked++
	a.guard = dangerGuardState{
		line: line,
		rule: m.rule,
		send: func() {
			a.assetCommand(line)
			if p != nil && p.term != nil {
				p.term.Send([]byte("\r"))
			}
		},
		clear: func() {
			if p != nil && p.term != nil {
				p.term.Send([]byte{0x15}) // Ctrl+U, which empties the line
			}
		},
	}
	spec := dangerGuardWindow
	// Closing the window in any way, Escape and the title bar's button
	// included, is a no: the line is cleared, never run.
	spec.Closed = func() {
		g := a.guard
		a.guard = dangerGuardState{}
		if g.clear != nil {
			g.clear()
		}
	}
	a.openWindow(spec, a.dangerGuardView)
}

// approveDanger runs the command the guard held.
func (a *App) approveDanger() {
	g := a.guard
	a.guard.clear = nil // it runs: nothing to clear
	a.closeWindow(WindowDangerGuard)
	if g.send != nil {
		g.send()
	}
}

// rejectDanger takes the held line back off the shell and runs nothing.
func (a *App) rejectDanger() { a.closeWindow(WindowDangerGuard) }

// dangerGuardView is the guard's window: the rule, why it caught the command,
// the command itself, and for a high rule the name to type out.
func (a *App) dangerGuardView() {
	r := a.guard.rule
	high := dangerHigh(r)
	color := assetRed
	if !high {
		color = assetOrange
	}
	name := dangerName(r)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16, 18, 16, 18), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(name).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(color), style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			widgets.Muted(locales.DangerGuardBlocked(a.danger.blocked)).Style(style.FontSize(10))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note := dangerNote(r); note != "" {
			ui.Text(note).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.MaxLines(2))
		}
		// TODO(mygo 1.0): .Background(theme.Text.Alpha(0.04)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Padding(8, 10, 8, 10), style.Radius(4), style.Background(theme.Text.Alpha(0.04)), style.BorderWidth(1), style.BorderColor(theme.Border)).Children(func() {
			ui.Text(a.guard.line).Style(style.Font("monospace"), style.FontSize(11), style.MaxLines(3)).Selectable().
				Tooltip(a.guard.line)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if high {
			ui.Text(locales.DangerGuardType(name)).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.MaxLines(2))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.guard.typed in a *ui.Signal and pass it
			textInput(&a.guard.typed).Style(style.Font("monospace"), style.Width(style.Fill)).Label(locales.DangerGuardType(name))
		}
		ui.Spacer()
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Spacer()
			ui.Button(locales.DangerGuardCancel()).OnClick(func() {
				defer touch()

				a.rejectDanger()
			})
			label := locales.DangerGuardRunAnyway()
			if high {
				label = locales.DangerGuardRun()
			}
			ready := !high || strings.TrimSpace(a.guard.typed) == name
			ui.PrimaryButton(label).Disabled(!ready).OnClick(func() {
				defer touch()

				a.approveDanger()
			})
		})
	})
}
