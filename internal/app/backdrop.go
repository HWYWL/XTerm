package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// backdrop paints the background of the window of kind, behind everything
// else it builds: the main window's, and every secondary window's, in the
// theme's own background, so that a dialog is the app's color and not the
// system's.
func (a *App) backdrop(kind WindowKind) {
	w, h := a.plat.WindowSize(kind)
	if w <= 0 || h <= 0 {
		return
	}
	// TODO(mygo 1.0): .Size(float32(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Position(s.Absolute), s.ZIndex(-1), s.Left(0), s.Top(0), s.Width(float32(w)), s.Height(float32(h)), s.Background(theme.Background))
}
