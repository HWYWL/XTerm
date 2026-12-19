// Package uikit holds the small bridge that lets XTerm's views, written
// for the immediate-mode UI of MyGo before 1.0, run on MyGo 1.0's
// retained, signal-based UI.
//
// Every window's root view is wrapped in a ui.Dynamic that reads Rev, the
// revision signal: touch bumps Rev and the window is made again, as a
// frame of the old engine was. Handlers run touch when they finish.
package uikit

import "github.com/egoist/mygo/ui"

// Rev is the revision signal every window's root view follows.
var Rev = ui.NewSignal(0)

// Touch marks every open window as needing to be made again.
func Touch() {
	Rev.Update(func(n int) int { return n + 1 })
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
