package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A dialog comes in over dialogIn, and goes out over dialogOut.
const (
	dialogIn  = 140 * time.Millisecond
	dialogOut = 100 * time.Millisecond
)

// dialogRise is how far, in DIPs, a dialog rises as it comes in.
const dialogRise = 8

// The dialog's glass: these round its corners, and blur what it shows of
// the window under it.
const (
	dialogRadius = 18
	dialogBlur   = 30
)

// dialogGlass is the fill and the stroke of a dialog in t: a sheet of
// light over the window, in the night and in the day.
func dialogGlass(t *ui.Theme) (from, to, stroke s.Color) {
	if t.Dark {
		return s.RGBA(20, 26, 44, 0.72), s.RGBA(16, 20, 34, 0.62), s.RGBA(255, 255, 255, 0.115)
	}
	return s.RGBA(255, 255, 255, 0.92), s.RGBA(255, 255, 255, 0.80), s.RGBA(255, 255, 255, 0.95)
}

// dialogMotion is how a dialog comes in, and goes out.
type dialogMotion struct {
	opened  time.Time // when it began to come in
	closing time.Time // when it began to go out, zero while it shows
}

// begin makes the dialog go out: it is gone dialogOut from now.
func (m *dialogMotion) begin(now time.Time) {
	if m.closing.IsZero() {
		m.closing = now
	}
}

// goingOut reports whether it goes out.
func (m *dialogMotion) goingOut() bool { return !m.closing.IsZero() }

// gone reports whether its way out is done.
func (m *dialogMotion) gone(now time.Time) bool {
	return m.goingOut() && now.Sub(m.closing) >= dialogOut
}

// fade reports how opaque the dialog is in this frame, from 0 to 1: it
// comes in as it opens, and goes out once it closes.
func (m *dialogMotion) fade(now time.Time) float32 {
	if m.goingOut() {
		return clamp01(1 - float32(now.Sub(m.closing))/float32(dialogOut))
	}
	if m.opened.IsZero() {
		m.opened = now
	}
	return clamp01(float32(now.Sub(m.opened)) / float32(dialogIn))
}

func clamp01(v float32) float32 { return max(0, min(v, 1)) }

// dialogModal shows the dialog fn builds over the window, as ui.Modal does,
// as a pane of glass that comes in and goes out as m says. The window
// behind it keeps its colors: it is not dimmed.
//
// ui.Modal's own panel cannot move: it sits on a backdrop that is new in
// every frame, so no Enter of a Transition plays for it, and it is gone in
// the frame it closes. The backdrop and the panel here are the same, with
// the glass look and the motion m gives: *open is cleared by Escape and by
// a click outside the panel, as before.
func (a *App) dialogModal(m *dialogMotion, open *bool, fn func()) {
	c := ui.Current()
	now := time.Now()
	p := m.fade(now)
	if p < 1 {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate() // the next frame shows it further in, or out
	}
	winW, winH := a.plat.WindowSize(WindowMain)
	t := theme
	from, to, stroke := dialogGlass(t)
	ui.DialogBase(open, func(back, panel ui.Element) {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		panel.Padding(t.Space(6)).Gap(t.Space(3)).Radius(dialogRadius).
			Gradient(from, to, 180).
			Border(1, stroke).
			Shadow(0, 20, 50, -18, s.RGBA(0, 0, 0, 0.72)).
			InsetShadow(0, 1, 0, 0, s.RGBA(255, 255, 255, 0.16)).
			Material(glass.Blur{Radius: dialogBlur}).
			MaxWidth(float32(winW)-t.Space(10)).MaxHeight(float32(winH)-t.Space(10)).
			Style(ui.LiveOpacity(p)).
			TransformOrigin(0.5, 0.5).
			Translate(0, (1-p)*dialogRise).
			Scale(0.98+0.02*p, 0.98+0.02*p).
			Role(ui.RoleDialog)
		fn()
	})
}
