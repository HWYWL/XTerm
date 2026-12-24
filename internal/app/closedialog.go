package app

import (
	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// closeAskView is the question the close button asks while the app does not
// know yet what closing means: quit, or keep running in the tray, with a
// box that remembers the answer for the next time. Escape, or a click
// outside it, cancels, and the window stays open.
func (a *App) closeAskView() {
	if !a.closeAsk {
		return
	}
	open := true
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&open, func() {
		ui.Column().Style(s.Width(400), s.Gap(12)).Children(func() {
			ui.Text(locales.CloseAskTitle()).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(locales.CloseAskBody())
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.closeAskRemember in a *ui.Signal and pass it
			checkbox(&a.closeAskRemember, locales.CloseAskRemember())
			widgets.Muted(locales.CloseAskNote()).Style(s.FontSize(12))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.Cancel()).OnClick(func() {
					defer touch()

					open = false
				})
				// A system without a tray has nowhere to keep the app.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.plat.HasTray() {
					ui.Button(locales.CloseAskTray()).OnClick(func() {
						defer touch()

						open = false
						a.closeChosen(config.CloseTray)
					})
				}
				ui.PrimaryButton(locales.CloseAskQuit()).OnClick(func() {
					defer touch()

					open = false
					a.closeChosen(config.CloseQuit)
				})
			})
		})
	})
	if !open {
		a.closeAsk = false
	}
}

// closeChosen does what the user answered the question with, remembering it
// when the box is checked: the tray keeps the app running, the window
// hidden; quit quits, asking about the sessions as it does.
func (a *App) closeChosen(action string) {
	remember := a.closeAskRemember
	a.closeAsk, a.closeAskRemember = false, false
	if remember {
		a.SetCloseAction(action)
	}
	if action == config.CloseTray && a.hideToTray() {
		return
	}
	a.plat.Quit()
}
