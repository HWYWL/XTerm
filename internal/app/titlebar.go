package app

import (
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window has no title bar of its own (mygo.WindowOptions.TitleBarStyle):
// the view draws one, so that the app's background shows behind the window's
// buttons too. MyGo tells where the buttons are
// (ui.Context.TitleBar): at the right on Windows and Linux, at its left, the
// traffic lights, on macOS. The row drags the window, and a double click
// maximizes it.

// titleBar draws the bar the window's buttons sit in, when the main window
// has no title bar of its own: nothing in a window that has one, or in full
// screen, where the buttons hide.
func (a *App) titleBar() { a.chromeBar(locales.AppTitle()) }

// chromeBar is the row of a window without a title bar of its own: its
// title, in the row that drags the window. Secondary windows draw it as the
// main one does (openWindow).
func (a *App) chromeBar(title string) {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	if bar.Height <= 0 {
		return
	}
	// TODO(mygo 1.0): .Height(bar.Height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(bar.Right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(bar.Height), s.Padding(0, bar.Right, 0, bar.Left), s.Align(s.Center)).DragWindow().
		Children(func() {
			ui.Spacer()
			ui.Text(title).Style(s.FontSize(12), s.TextColor(theme.TextMuted), s.SingleLine(true))
			ui.Spacer()
		})
}
