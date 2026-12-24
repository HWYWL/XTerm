package app

import (
	"runtime"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// shortcutsPage is the state of Options › Terminal › Shortcuts: the row
// chosen, and the dialog that takes a new key for it.
type shortcutsPage struct {
	list ListState
	row  int
	// capturing shows the dialog for the action of capture.
	capturing bool
	capture   keyCapture
}

// keyCapture is what the dialog took: the key pressed last, for the
// action id.
type keyCapture struct {
	id    shortcutID
	key   keyCombo
	taken bool // a key was pressed
}

// optionAsAltShown tells whether the page has Option as Alt, which only
// macOS has.
var optionAsAltShown = runtime.GOOS == "darwin"

// shortcutsPageView is the Shortcuts page: the actions and their keys,
// as FinalShell's, with Change, Reset and Reset all, and Option as Alt on
// macOS.
func (a *App) shortcutsPageView() {
	p := &a.shortcutsUI
	goos := runtime.GOOS
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if optionAsAltShown {
		ui.Column().Style(s.Gap(4), s.Padding(0, 0, 6, 0)).Children(func() {
			on := a.settings.OptionAsAlt
			checkbox(&on, locales.OptionAsAlt()).OnChange(func() {
				defer touch()

				a.changeSettings(func() { a.settings.OptionAsAlt = on })
			})
			widgets.Muted(locales.OptionAsAltNote()).Style(s.FontSize(12), s.PaddingStart(18))
		})
	}
	head := func(title string, w float32, grow bool) {
		attrs := []s.Attr{s.FontSize(11.5), s.TextColor(theme.TextMuted), s.SingleLine(true)}
		if grow {
			attrs = append(attrs, s.Grow(1))
		} else {
			attrs = append(attrs, s.Width(w), s.NoShrink(true))
		}
		ui.Text(title).Style(attrs...)
	}
	ui.Column().Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(colors.line)).Children(func() {
		ui.Row().Style(s.Padding(4, 8)).Children(func() {
			head(locales.ShortcutColAction(), 0, true)
			head(locales.ShortcutColKey(), 130, false)
			head(locales.ShortcutColDefault(), 130, false)
		})
	})
	ui.Column().Style(s.Height(328), s.Padding(0, 0, 0, 6)).Children(func() {
		scrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for row := range shortcutActions {
					row := row
					act := &shortcutActions[row]
					attrs := []s.Attr{s.Padding(4, 8), s.Radius(4), s.Cursor(s.CursorPointer)}
					if row == p.row {
						attrs = append(attrs, s.Background(theme.Accent.Alpha(0.18)))
					} else {
						attrs = append(attrs, s.Hover(s.Background(theme.Text.Alpha(0.05))))
					}
					r := ui.Row().Key(row).Style(attrs...)
					r.OnClick(func() {
						defer touch()
						p.row = row
					})
					r.Children(func() {
						ui.Text(act.title()).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						keyAttrs := []s.Attr{s.SingleLine(true), s.Width(130), s.NoShrink(true)}
						if *act.field(&a.settings.Shortcuts) != "" {
							keyAttrs = append(keyAttrs, s.FontWeight(s.Bold))
						}
						ui.Text(a.shortcutLabel(act.id)).Style(keyAttrs...)
						defAttrs := []s.Attr{s.SingleLine(true), s.Width(130), s.NoShrink(true)}
						if row != p.row {
							defAttrs = append(defAttrs, s.TextColor(theme.TextMuted))
						}
						ui.Text(act.defaultKey(goos).label(goos, act.digits)).Style(defAttrs...)
					})
				}
			})
		})
	})
	chosen := p.row >= 0 && p.row < len(shortcutActions)
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Button(locales.ShortcutChange()).Disabled(!chosen).OnClick(func() {
			defer touch()

			a.startCapture(shortcutActions[p.row].id)
		})
		ui.Button(locales.ShortcutReset()).Disabled(!chosen || *shortcutActions[max(p.row, 0)].field(&a.settings.Shortcuts) == "").OnClick(func() {
			defer touch()

			act := &shortcutActions[p.row]
			a.changeSettings(func() { rebind(&a.settings.Shortcuts, goos, act.id, act.defaultKey(goos)) })
		})
		ui.Box().Style(s.Grow(1))
		ui.Button(locales.ShortcutResetAll()).Disabled(a.settings.Shortcuts == config.Shortcuts{}).OnClick(func() {
			defer touch()

			a.changeSettings(func() { a.settings.Shortcuts = config.Shortcuts{} })
		})
	})
	widgets.Muted(locales.ShortcutsNote()).Style(s.FontSize(12))
	a.captureDialog()
}

// startCapture opens the dialog that takes a new key for id.
func (a *App) startCapture(id shortcutID) {
	a.shortcutsUI.capturing = true
	a.shortcutsUI.capture = keyCapture{id: id}
}

// captureDialog takes a key for an action: the key pressed shows, with
// why it cannot be the action's (a key the shell or the system needs) or
// what it clashes with, and OK binds it.
func (a *App) captureDialog() {
	p := &a.shortcutsUI
	goos := runtime.GOOS
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep p.capturing in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&p.capturing, func() {
		cp := &p.capture
		act := actionOf(cp.id)
		ui.Column().Style(s.Width(420), s.Gap(10)).KeepFocus().Children(func() {
			ui.Text(locales.ShortcutCaptureTitle(act.title())).Style(s.FontSize(15), s.FontWeight(s.Bold))
			prompt := locales.ShortcutCapturePrompt()
			if act.digits {
				prompt = locales.ShortcutCaptureDigits()
			}
			widgets.Muted(prompt)
			text := locales.ShortcutCaptureWaiting()
			if cp.taken {
				text = cp.key.label(goos, act.digits)
			}
			field := autoFocusOnce(ui.Box().Style(s.Height(44), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.BorderWidth(1), s.BorderColor(theme.Border), s.Background(theme.Surface), s.Focused(s.BorderWidth(2), s.BorderColor(theme.Accent))).Focusable()).
				Label(locales.ShortcutCaptureTitle(act.title())).
				OnKey(func(ev ui.KeyEvent) bool {
					// Escape alone closes the dialog; the modifiers alone
					// wait for a key.
					if ev.Key == ui.KeyUnknown || ev.Key == ui.KeyEscape && ev.Mods == 0 {
						return false
					}
					k := keyCombo{ev.Mods, ev.Key}
					if act.digits && isDigit(k.Key) {
						k.Key = ui.Key1
					}
					cp.key, cp.taken = k, true
					touch()
					return true
				})
			field.Children(func() {
				attrs := []s.Attr{s.FontSize(16)}
				if !cp.taken {
					attrs = append(attrs, s.TextColor(theme.TextMuted))
				}
				ui.Text(text).Style(attrs...)
			})
			problem := keyOK
			if cp.taken {
				problem = checkShortcut(goos, cp.id, cp.key)
			}
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case problem != keyOK:
				ui.Text(problem.message(goos)).Style(s.TextColor(colors.problemText))
			case cp.taken:
				for _, id := range shortcutConflicts(&a.settings.Shortcuts, goos, cp.id, cp.key) {
					ui.Text(locales.ShortcutConflict(actionOf(id).title())).Style(s.TextColor(colors.warningText))
				}
				if terminalKeyClash(cp.key, act.digits) {
					ui.Text(locales.ShortcutTerminalKey()).Style(s.TextColor(colors.warningText))
				}
				if altShellKey(goos, cp.id, cp.key) {
					ui.Text(locales.ShortcutShellAltWarn()).Style(s.TextColor(colors.warningText))
				}
			}
			ui.Row().Style(s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): this handler changes cp.key, cp.taken, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.ShortcutUseDefault()).OnClick(func() {
					defer touch()

					cp.key, cp.taken = act.defaultKey(goos), true
				})
				ui.Box().Style(s.Grow(1))
				// TODO(mygo 1.0): this handler changes p.capturing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.Cancel()).OnClick(func() {
					defer touch()

					p.capturing = false
				})
				ui.PrimaryButton(locales.Ok()).Disabled(!cp.taken || problem != keyOK).OnClick(func() {
					defer touch()

					id, k := cp.id, cp.key
					a.changeSettings(func() { rebind(&a.settings.Shortcuts, goos, id, k) })
					p.capturing = false
				})
			})
		})
	})
}
