package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The glass panes keep cardGap of space from each other and from the edge
// of the window, and cardRadius rounds them, as QuickShell does.
const (
	cardGap    = 8
	cardRadius = 18
	// sessionTabRadius rounds the row of session tabs, which is too short
	// for the corners of a pane.
	sessionTabRadius = 10
)

// glassTone is the light a pane of glass catches, from its top to its
// bottom, in the night and in the day.
func glassTone() (top, bottom s.Color) {
	if theme.Dark {
		return s.RGBA(255, 255, 255, 0.075), s.RGBA(255, 255, 255, 0.032)
	}
	return s.RGBA(255, 255, 255, 0.74), s.RGBA(255, 255, 255, 0.52)
}

// card puts what fn builds in a pane of glass over the window's background:
// bg fills it where it is not transparent, else the light of glass.
//
// The pane keeps cardGap from the panes and the edge around it, which the
// splits of the window count in: panes inside it are that much smaller.
func card(bg s.Color, fn func()) ui.Element {
	return cardInset(cardGap, bg, fn)
}

// cardInset is card with gap in place of cardGap: the narrow column at the
// right keeps none, as its panes are tight already.
func cardInset(gap float32, bg s.Color, fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(gap)).Children(func() {
		// Clipped, so that what fills the pane keeps inside its round
		// corners, as a table's rows would square them off.
		pane := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(colors.frame), s.Overflow(s.Clip))
		if bg.A == 0 {
			top, bottom := glassTone()
			// TODO(mygo 1.0): .Gradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
			pane = pane.Gradient(top, bottom, 180)
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pane = pane.Background(bg)
		}
		pane.Children(fn)
	})
}
