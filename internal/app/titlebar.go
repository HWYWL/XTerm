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
	bar := c.TitleBar()
	if bar.Get().Height <= 0 {
		return
	}
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(b.Height), s.Padding(0, b.Right, 0, b.Left), s.Align(s.Center))
	})).Children(func() {
		ui.Spacer()
		ui.Text(title).Style(s.FontSize(12), s.TextColor(theme.TextMuted), s.SingleLine(true))
		ui.Spacer()
	})
}
