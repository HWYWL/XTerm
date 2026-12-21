// Package uikit holds the small bridge that lets XTerm's views, written
// for the immediate-mode UI of MyGo before 1.0, run on MyGo 1.0's
// retained, signal-based UI.
//
// Every window's root view is a ui.DynamicOn following a revision signal
// of its own: touch marks every open window as needing to be made again,
// each on its own frame, as a frame of the old engine was. Handlers run
// touch when they finish.
package uikit

import "github.com/egoist/mygo/ui"

// Rev is the revision signal every single-window bridge followed.
var Rev = ui.NewSignal(0)

var listeners []func()

// OnTouch adds fn to run when Touch runs, and returns its remover.
func OnTouch(fn func()) func() {
	id := len(listeners)
	listeners = append(listeners, fn)
	return func() {
		if id < len(listeners) {
			listeners[id] = nil
		}
	}
}

// Touch marks every open window as needing to be made again.
func Touch() {
	// Rev stays updated for code that still reads it.
	Rev.Update(func(n int) int { return n + 1 })
	for _, fn := range listeners {
		if fn != nil {
			fn()
		}
	}
}

// A window's view waits while the pointer holds a button or a drawn menu
// shows: making it again would drop a drag or close the menu. What asked
// for the remake runs once both are done.
type windowTouch struct {
	down, pending  bool
	scheduled      bool
	update         func()
}

var windowTouches = map[*ui.Context]*windowTouch{}

func windowTouchOf(c *ui.Context) *windowTouch {
	st := windowTouches[c]
	if st == nil {
		st = &windowTouch{}
		windowTouches[c] = st
	}
	return st
}

// BeginWindow registers c's update, run when the view is to be made
// again, and ForgetWindow forgets it as the window's view goes.
func BeginWindow(c *ui.Context, update func()) { windowTouchOf(c).update = update }

func ForgetWindow(c *ui.Context) {
	delete(windowTouches, c)
}

// HoldUpdate runs update now, or once the pointer lets go and no drawn
// menu shows.
func HoldUpdate(c *ui.Context, update func()) {
	st := windowTouchOf(c)
	st.update = update
	if st.down || c.PopoverMenuOpen() {
		st.pending = true
		return
	}
	update()
}

// FlushUpdate runs a held update once the pointer is up and no drawn
// menu shows, in the next frame after the event's handlers ran: a drop's
// takes the pointer's release first.
func FlushUpdate(c *ui.Context) {
	st := windowTouches[c]
	if st == nil || !st.pending || st.scheduled {
		return
	}
	st.scheduled = true
	c.Post(func() {
		st.scheduled = false
		if !st.pending || st.down || c.PopoverMenuOpen() {
			return
		}
		st.pending = false
		if st.update != nil {
			st.update()
		}
	})
}

// ObservePointer has el watch the pointer's presses and releases, so that
// a drag's updates wait for the release.
func ObservePointer(el ui.Element) {
	c := ui.Current()
	el.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			windowTouchOf(c).down = true
		case ui.InputPointerUp:
			windowTouchOf(c).down = false
			FlushUpdate(c)
		}
	})
}

// DynamicView makes fn, and makes it anew whenever Touch runs, keeping
// the focus and caret of a control that is replaced.
func DynamicView(fn func()) {
	ui.Dynamic(func() {
		Rev.Get()
		c := ui.Current()
		_ = c.Size().Get()
		fn()
	})
}
