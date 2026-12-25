// Package uikit holds the small bridge that lets XTerm's views, written
// for the immediate-mode UI of MyGo before 1.0, run on MyGo 1.0's
// retained, signal-based UI.
//
// Every window's root view is a ui.DynamicOn following a revision signal
// of its own: touch marks every open window as needing to be made again,
// each on its own frame, as a frame of the old engine was. Handlers run
// touch when they finish.
package uikit

import (
	"reflect"
	"unsafe"

	"github.com/egoist/mygo/ui"
)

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
	down, pending bool
	scheduled     bool
	update        func()

	// The remake of the parts that show live data (DataView) waits the
	// same way, apart from the whole view's.
	dataPending bool
	dataUpdate  func()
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

// menuShowing reports whether a menu of c's window shows, drawn in the
// window or by the system: a remake would close either.
func menuShowing(c *ui.Context) bool {
	if c.PopoverMenuOpen() {
		return true
	}
	// The engine knows of a native menu too, in a field no public
	// method asks about.
	f, ok := engineField(c, "menuOpen")
	return ok && f.Kind() == reflect.Interface && !f.IsNil()
}

// engineField returns the field name of the engine behind c, which the
// engine keeps to itself: for what no public method asks about.
func engineField(c *ui.Context, name string) (reflect.Value, bool) {
	v := reflect.ValueOf(c).Elem()
	f := v.FieldByName("e")
	if !f.IsValid() || !f.CanAddr() {
		return reflect.Value{}, false
	}
	ef := reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
	if ef.IsNil() {
		return reflect.Value{}, false
	}
	ev := ef.Elem()
	if ev.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	m := ev.FieldByName(name)
	if !m.IsValid() || !m.CanAddr() {
		return reflect.Value{}, false
	}
	return reflect.NewAt(m.Type(), unsafe.Pointer(m.UnsafeAddr())).Elem(), true
}

// pointerHeld reports whether the engine still holds a pointer press: on
// an element, by a drag going on, on a scroll bar's thumb, or for the
// release a menu waits for. A system menu takes the release of the press
// that opened it, which the window then never sees: that press is over.
// ok is false when the engine's fields cannot be read.
func pointerHeld(c *ui.Context) (held, ok bool) {
	p, ok := engineField(c, "pressed")
	if !ok || p.Kind() != reflect.Uint32 && p.Kind() != reflect.Uintptr {
		return false, false
	}
	if p.Uint() != 0 {
		return true, true
	}
	// The engine keeps its drag gesture there, the dragger of the window's
	// drag sources, made once and kept: it drags while its active drag is.
	if g, ok := engineField(c, "gesture"); ok && g.Kind() == reflect.Interface && !g.IsNil() {
		gv := g.Elem()
		if gv.Kind() == reflect.Pointer && !gv.IsNil() {
			gv = gv.Elem()
		}
		if gv.Kind() == reflect.Struct {
			if a := gv.FieldByName("active"); a.IsValid() && !a.IsZero() {
				return true, true
			}
		}
	}
	if bd, ok := engineField(c, "barDrag"); ok && bd.Kind() == reflect.Struct {
		if id := bd.FieldByName("id"); id.IsValid() && id.Uint() != 0 {
			return true, true
		}
	}
	if mr, ok := engineField(c, "menuRelease"); ok && mr.Kind() == reflect.Func && !mr.IsNil() {
		return true, true
	}
	return false, true
}

// held reports whether the pointer still holds something an update waits
// for: a press the window saw down and the engine still holds.
func (st *windowTouch) held(c *ui.Context) bool {
	if !st.down {
		return false
	}
	held, ok := pointerHeld(c)
	if !ok || held {
		return true
	}
	st.down = false
	return false
}

// HoldUpdate runs update now, or once the pointer lets go and no drawn
// menu shows.
func HoldUpdate(c *ui.Context, update func()) {
	st := windowTouchOf(c)
	st.update = update
	if st.held(c) || menuShowing(c) {
		st.pending = true
		return
	}
	update()
}

// HoldDataUpdate runs update now, or once the pointer lets go and no
// drawn menu shows, as HoldUpdate does for the parts that show live data.
func HoldDataUpdate(c *ui.Context, update func()) {
	st := windowTouchOf(c)
	st.dataUpdate = update
	if st.held(c) || menuShowing(c) {
		st.dataPending = true
		return
	}
	update()
}

// FlushUpdate runs a held update once the pointer is up and no drawn
// menu shows, in the next frame after the event's handlers ran: a drop's
// takes the pointer's release first.
func FlushUpdate(c *ui.Context) {
	st := windowTouches[c]
	if st == nil || (!st.pending && !st.dataPending) || st.scheduled {
		return
	}
	st.scheduled = true
	c.Post(func() {
		st.scheduled = false
		if st.held(c) || menuShowing(c) {
			return
		}
		whole := st.pending
		if st.pending {
			st.pending = false
			if st.update != nil {
				st.update()
			}
		}
		// A remake of the whole view made the data parts again already.
		if st.dataPending {
			st.dataPending = false
			if !whole && st.dataUpdate != nil {
				st.dataUpdate()
			}
		}
	})
}

// dataSignals are the data revision signals of the windows made by
// dynamicView, which DataView follows.
var dataSignals = map[*ui.Context]*ui.Signal[int]{}

// BeginWindowData registers rev as the data revision signal of window c.
func BeginWindowData(c *ui.Context, rev *ui.Signal[int]) { dataSignals[c] = rev }

// ForgetWindowData forgets window c's data revision signal.
func ForgetWindowData(c *ui.Context) { delete(dataSignals, c) }

// DataView makes fn, and makes it again whenever TouchData runs, without
// making the window around it again: for the parts of a view that show
// live data, whose refresh must not remake the terminal's view.
func DataView(fn func()) {
	rev := dataSignals[ui.Current()]
	if rev == nil {
		fn()
		return
	}
	ui.DynamicOn(rev.Get, func(int) { fn() })
}

var dataListeners []func()

// OnDataTouch adds fn to run when TouchData runs, and returns its remover.
func OnDataTouch(fn func()) func() {
	id := len(dataListeners)
	dataListeners = append(dataListeners, fn)
	return func() {
		if id < len(dataListeners) {
			dataListeners[id] = nil
		}
	}
}

// TouchData marks the live data parts of every open window as needing to
// be made again, without making the whole view anew.
func TouchData() {
	for _, fn := range dataListeners {
		if fn != nil {
			fn()
		}
	}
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
