package app

import (
	"fmt"
	"iter"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unsafe"

	"finallyshell/internal/uikit"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file bridges the immediate-mode ui API the app was written for to
// MyGo 1.0's retained, signal-based ui. Every window's root view is a
// ui.Dynamic following uikit.Rev: a handler that changes app state calls
// touch (or a.redraw or a.post, which do), the view is made again, and
// focus and caret survive as MyGo carries them across a remake.

// dataView is uikit.DataView with the per-build site counters, so that
// the state keyed by siteKey (scroll offsets, text fields, lists) stays
// the same from one remake of a data part to the next.
func dataView(fn func()) {
	uikit.DataView(func() {
		if buildDepth > 0 {
			// Made as part of the view being made: the outer build's
			// counters are the ones it counts with.
			fn()
			return
		}
		buildDepth++
		buildOcc = map[string]int{}
		buildPost = buildPost[:0]
		fn()
		for i := len(buildPost) - 1; i >= 0; i-- {
			buildPost[i]()
		}
		buildPost = buildPost[:0]
		buildDepth--
	})
}

// resetUIBridge forgets the per-view state keyed by addresses, so that a
// new app does not meet state left by one before it in the same process.
func resetUIBridge() {
	scrollStates = map[string]*ui.ScrollState{}
	textSignals = map[string]*ui.Signal[string]{}
	lastTextEls = map[string]any{}
	prevTextEls = map[any]any{}
	modalStates = map[string]*modalState{}
	alertStates = map[string]*alertState{}
	selectOpens = map[string]*selectOpenState{}
	paneViewStates = map[*pane]*paneViewState{}
	splitLast = map[*float32]float32{}
}

// touch marks every open window as needing to be made again.
func touch() { uikit.Touch() }

var (
	buildDepth int
	buildOcc   = map[string]int{}
	buildPost  []func()
)

// dynamicView makes fn as the window's root view, and again whenever
// touch runs or the window is resized. onData, if not nil, runs after a
// data part of the view was made again (DataView), as stopUnseenPolls is
// after the whole view.
func dynamicView(fn func(), onData func()) {
	var prevFocus map[string]bool
	buildDepth++
	buildOcc = map[string]int{}
	buildPost = buildPost[:0]
	c := ui.Current()
	rev := ui.NewSignal(0)
	// dataRev follows the parts of the view that show live data: making
	// them again leaves the terminal's view alone, where making the whole
	// view again would tear the terminal down and flash it.
	dataRev := ui.NewSignal(0)
	uikit.BeginWindowData(c, dataRev)
	// Touch runs in whichever window's handler asked: post the remake to
	// each window, so that it is made and laid out in its own frame.
	// While the pointer holds a button or a drawn menu shows the view
	// waits: making it again would drop the drag or close the menu.
	update := func() { rev.Update(func(n int) int { return n + 1 }) }
	uikit.BeginWindow(c, update)
	ui.OnCleanup(func() {
		uikit.ForgetWindow(c)
		uikit.ForgetWindowData(c)
		delete(modalHosts, c)
	})
	off := uikit.OnTouch(func() {
		c.Post(func() { uikit.HoldUpdate(c, update) })
	})
	ui.OnCleanup(off)
	offData := uikit.OnDataTouch(func() {
		c.Post(func() {
			uikit.HoldDataUpdate(c, func() {
				dataRev.Update(func(n int) int { return n + 1 })
				if onData != nil {
					onData()
				}
			})
		})
	})
	ui.OnCleanup(offData)
	ui.Watch(func() bool { return c.PopoverMenuOpen() }, func(open, _ bool) {
		if !open {
			uikit.FlushUpdate(c)
		}
	})
	type viewKey struct {
		rev           int
		width, height float32
	}
	// DynamicOn tracks only the key: what the app's view reads while it
	// makes the elements (a binding's first run, a widget's list of rows)
	// must not remake the whole window.
	host := modalHosts[c]
	if host == nil {
		host = &modalHost{bodyRev: rev, rev: ui.NewSignal(0), recs: map[string]*modalRecord{}}
		modalHosts[c] = host
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.DynamicOn(func() viewKey {
			s := c.Size().Get()
			return viewKey{rev.Get(), s.Width, s.Height}
		}, func(viewKey) {
			buildDepth++
			buildOcc = map[string]int{}
			buildPost = buildPost[:0]
			autoFocusPrev, autoFocusCur = prevFocus, map[string]bool{}
			buildGen++
			fn()
			prevFocus = autoFocusCur
			for k, st := range modalStates {
				if st.ctx == c && st.gen != buildGen {
					delete(modalStates, k)
				}
			}
			for k, st := range alertStates {
				if st.ctx == c && st.gen != buildGen {
					delete(alertStates, k)
				}
			}
			host.forgetUnseen()
			for k, st := range selectOpens {
				if st.ctx == c && st.gen != buildGen {
					delete(selectOpens, k)
				}
			}
			for i := len(buildPost) - 1; i >= 0; i-- {
				buildPost[i]()
			}
			buildPost = buildPost[:0]
			buildDepth--
		})
		ui.DynamicOn(host.rev.Get, func(int) { host.render() })
	})
	buildDepth--
}

var (
	autoFocusPrev, autoFocusCur map[string]bool
	buildingModal               bool
)

// autoFocusOnce is AutoFocus for a view made after every touch: the old UI
// focused an element when it first showed, not anew each frame.
func autoFocusOnce[T any](el T) T {
	key := siteKey(2)
	if autoFocusCur != nil {
		if autoFocusCur[key] {
			return el
		}
		autoFocusCur[key] = true
		if autoFocusPrev[key] && (!buildingModal || ui.Current().FocusInOverlay()) {
			return el
		}
	}
	v := reflect.ValueOf(el)
	if !v.IsValid() {
		return el
	}
	focused := false
	if m := v.MethodByName("Focus"); m.IsValid() {
		m.Call(nil)
		if f := v.MethodByName("Focused"); f.IsValid() {
			if out := f.Call(nil); len(out) == 1 {
				focused, _ = out[0].Interface().(bool)
			}
		} else {
			focused = true
		}
	}
	if !focused {
		if m := v.MethodByName("AutoFocus"); m.IsValid() {
			m.Call(nil)
		}
	}
	return el
}

// siteKey names a helper call inside the current build, so that state the
// helper keeps (a scroll offset, an alert's result) belongs to it and
// survives the view being made again.
func siteKey(skip int) string {
	c := ui.Current()
	_, file, line, ok := runtime.Caller(skip)
	base := fmt.Sprintf("%p|%s:%d", c, file, line)
	if !ok {
		base = fmt.Sprintf("%p|?", c)
	}
	n := buildOcc[base]
	buildOcc[base] = n + 1
	return fmt.Sprintf("%s#%d", base, n)
}

// ---- scroll ----

var scrollStates = map[string]*ui.ScrollState{}

// scrollView is ui.ScrollView whose scroll offset survives the view being
// made again.
func scrollView() ui.Element {
	key := siteKey(2)
	st := scrollStates[key]
	if st == nil {
		st = ui.NewScrollState()
		scrollStates[key] = st
	}
	return ui.ScrollView().TrackScroll(st)
}

// ---- inputs ----

// textSignals are the signals behind text fields bound to strings, kept
// per site across remakes: MyGo carries the caret and selection of a
// field into the one that takes its place only while both edit the same
// signal.
var textSignals = map[string]*ui.Signal[string]{}

func stringSignal(key string, p *string) *ui.Signal[string] {
	sig := textSignals[key]
	if sig == nil {
		sig = ui.NewSignal(*p)
		textSignals[key] = sig
	} else if v := sig.Peek(); v != *p {
		sig.Set(*p)
	}
	return sig
}

// lastTextEls are the fields made at each site in the last build, so that
// a selection asked while the next build makes their successors reaches
// both: MyGo carries the caret of the one it replaces over the new one.
var (
	lastTextEls = map[string]any{}
	prevTextEls = map[any]any{}
)

func rememberTextEl(key string, el any) {
	if old := lastTextEls[key]; old != nil {
		prevTextEls[el] = old
	}
	lastTextEls[key] = el
}

// setTextSelection selects from to in el, and in the field el replaces in
// this build, whose caret MyGo carries into el as the frame lays out.
func setTextSelection(el any, start, end int) {
	set := func(v any) {
		switch e := v.(type) {
		case *ui.TextInputElement:
			e.SetTextSelection(start, end)
		case *ui.TextAreaElement:
			e.SetTextSelection(start, end)
		}
	}
	if old, ok := prevTextEls[el]; ok {
		set(old)
	}
	set(el)
}

// opaqueField gives a text field the surface color it shows, opaque,
// so that a frame repainting only the field for its blinking caret has
// a color of its own over what is behind it rather than a translucent
// fill the renderer's partial update can leave blinking.
func opaqueField(el interface{ Style(...style.Attr) ui.Element }) {
	bg := opaqueOver(theme.Surface, theme.Background)
	el.Style(style.Background(bg), style.BorderColor(opaqueOver(theme.Border, bg)))
}

// opaqueOver composites fg over the opaque bg, as the window paints it.
func opaqueOver(fg, bg style.Color) style.Color {
	a := float32(fg.A) / 255
	mix := func(f, b uint8) uint8 { return uint8(float32(f)*a + float32(b)*(1-a) + 0.5) }
	return style.RGBA(mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B), 1)
}

func textInput(v any) *ui.TextInputElement {
	switch p := v.(type) {
	case *string:
		key := siteKey(2)
		sig := stringSignal(key, p)
		el := ui.TextInput(sig)
		rememberTextEl(key, el)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		ui.Watch(sig.Get, func(v, prev string) {
			if v == *p {
				return
			}
			*p = v
			touch()
		})
		opaqueField(el)
		return el
	case *ui.Signal[string]:
		el := ui.TextInput(p)
		opaqueField(el)
		return el
	case string:
		el := ui.TextInput(ui.NewSignal(p))
		opaqueField(el)
		return el
	}
	panic(fmt.Sprintf("textInput: unsupported %T", v))
}

// textInputQuiet is a text field bound to p whose typing updates p
// without touching the view: for a bar where what is typed shows in the
// field itself, and only keys the app takes need a remake.
func textInputQuiet(p *string) (*ui.TextInputElement, *ui.Signal[string]) {
	key := siteKey(2)
	sig := stringSignal(key, p)
	el := ui.TextInput(sig)
	rememberTextEl(key, el)
	opaqueField(el)
	el.OnChange(func() { *p = sig.Peek() })
	ui.Watch(sig.Get, func(v, _ string) {
		if *p != v {
			*p = v
		}
	})
	return el, sig
}

func textArea(v any) *ui.TextAreaElement {
	switch p := v.(type) {
	case *string:
		key := siteKey(2)
		sig := stringSignal(key, p)
		el := ui.TextArea(sig)
		rememberTextEl(key, el)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		ui.Watch(sig.Get, func(v, prev string) {
			if v == *p {
				return
			}
			*p = v
			touch()
		})
		opaqueField(el)
		return el
	case *ui.Signal[string]:
		el := ui.TextArea(p)
		opaqueField(el)
		return el
	case string:
		el := ui.TextArea(ui.NewSignal(p))
		opaqueField(el)
		return el
	}
	panic(fmt.Sprintf("textArea: unsupported %T", v))
}

func searchField(v any) *ui.TextInputElement {
	switch p := v.(type) {
	case *string:
		key := siteKey(2)
		sig := stringSignal(key, p)
		el := ui.SearchField(sig)
		opaqueField(el)
		rememberTextEl(key, el)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		ui.Watch(sig.Get, func(v, prev string) {
			if v == *p {
				return
			}
			*p = v
			touch()
		})
		return el
	case *ui.Signal[string]:
		el := ui.SearchField(p)
		opaqueField(el)
		return el
	case string:
		el := ui.SearchField(ui.NewSignal(p))
		opaqueField(el)
		return el
	}
	panic(fmt.Sprintf("searchField: unsupported %T", v))
}

func checkbox(v any, label string) ui.Element {
	switch p := v.(type) {
	case *bool:
		sig := ui.NewSignal(*p)
		el := ui.Checkbox(sig, label)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[bool]:
		return ui.Checkbox(p, label)
	case bool:
		return ui.Checkbox(ui.NewSignal(p), label)
	}
	panic(fmt.Sprintf("checkbox: unsupported %T", v))
}

func switchToggle(v any) ui.Element {
	switch p := v.(type) {
	case *bool:
		sig := ui.NewSignal(*p)
		el := ui.Switch(sig, "")
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[bool]:
		return ui.Switch(p, "")
	case bool:
		return ui.Switch(ui.NewSignal(p), "")
	}
	panic(fmt.Sprintf("switchToggle: unsupported %T", v))
}

func radio[T comparable](v any, value T, label string) ui.Element {
	switch p := v.(type) {
	case *T:
		sig := ui.NewSignal(*p)
		el := ui.Radio(sig, value, label)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[T]:
		return ui.Radio(p, value, label)
	case T:
		return ui.Radio(ui.NewSignal(p), value, label)
	}
	panic(fmt.Sprintf("radio: unsupported %T", v))
}

type selectOpenState struct {
	sig *ui.Signal[bool]
	ctx *ui.Context
	gen int
}

var selectOpens = map[string]*selectOpenState{}

func selectOpenSignal(key string) *ui.Signal[bool] {
	c := ui.Current()
	st := selectOpens[key]
	if st == nil {
		st = &selectOpenState{sig: ui.NewSignal(false), ctx: c}
		selectOpens[key] = st
	}
	st.gen = buildGen
	return st.sig
}

func selectElement(sig *ui.Signal[string], options []string, open *ui.Signal[bool]) ui.Element {
	sel := ui.SelectBaseOpen(sig, open)
	el := sel.Trigger.Style(
		style.Padding(6, 10), style.MinHeight(28), style.MinWidth(140),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Radius(6), style.Justify(style.SpaceBetween), style.Cursor(style.CursorPointer),
		style.Hover(style.BorderColor(style.Palette.BorderStrong)),
	)
	el.Value(sig.Get)
	el.Children(func() {
		ui.Text(sig.Get()).Style(style.SingleLine(true))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(4), style.Gap(2), style.MinWidth(140), style.Radius(8),
			style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Shadow(style.BoxShadow{Y: 6, Blur: 18, Color: style.RGBA(0, 0, 0, 0.25)}))
		for _, o := range options {
			o := o
			item := sel.Item(o).Label(o).Style(style.Padding(6, 8), style.Radius(6),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Focused(style.Background(style.Palette.SurfaceHover)))
			item.Children(func() {
				ui.Text(o).Style(style.SingleLine(true))
			})
		}
	})
	return el
}

func selectInput(v any, options []string) ui.Element {
	key := siteKey(2)
	open := selectOpenSignal(key)
	switch p := v.(type) {
	case *string:
		sig := stringSignal(key, p)
		el := selectElement(sig, options, open)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[string]:
		return selectElement(p, options, open)
	case string:
		return ui.Select(ui.NewSignal(p), options)
	}
	panic(fmt.Sprintf("selectInput: unsupported %T", v))
}

func numberInput(v any, lo, hi, step float64) ui.Element {
	switch p := v.(type) {
	case *float64:
		sig := ui.NewSignal(*p)
		el := ui.NumberInput(sig, lo, hi, step)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[float64]:
		return ui.NumberInput(p, lo, hi, step)
	case float64:
		return ui.NumberInput(ui.NewSignal(p), lo, hi, step)
	}
	panic(fmt.Sprintf("numberInput: unsupported %T", v))
}

func slider(v any, lo, hi float64) ui.Element {
	switch p := v.(type) {
	case *float64:
		sig := ui.NewSignal(*p)
		el := ui.Slider(sig, lo, hi)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[float64]:
		return ui.Slider(p, lo, hi)
	case float64:
		return ui.Slider(ui.NewSignal(p), lo, hi)
	}
	panic(fmt.Sprintf("slider: unsupported %T", v))
}

// ---- dialogs ----

// modalState keeps a dialog's open value from the build before: a view
// made after a touch starts its local open true again, and a close that
// wrote the last build's value false must carry over.
type modalState struct {
	ptr    *bool
	closed bool
	gen    int
	ctx    *ui.Context
}

var modalStates = map[string]*modalState{}

var buildGen int

// carryClosed updates open from what became of the previous build's open,
// reporting whether it is still open.
func (st *modalState) carryClosed(open *bool) bool {
	st.gen = buildGen
	st.ctx = ui.Current()
	if st.ptr != nil && !*st.ptr {
		st.closed, st.ptr = true, nil
	}
	if *open && st.closed {
		*open, st.closed = false, false
	}
	if !*open {
		st.ptr = nil
		return false
	}
	st.ptr = open
	return true
}

// modalHost keeps a window's dialogs across remakes of its view: a
// dialog's layer is only made again as one opens or closes, while what
// it shows follows the view's revision, so that a remake keeps the
// layer, the focus and the text fields' state.
type modalHost struct {
	bodyRev *ui.Signal[int]
	rev     *ui.Signal[int]
	recs    map[string]*modalRecord
	order   []string
	changed bool
	posted  bool
}

type modalRecord struct {
	ptr     *bool
	fn      func()
	sig     *ui.Signal[bool]
	gen     int
	ctx     *ui.Context
	closed  bool
	dropped bool
}

var modalHosts = map[*ui.Context]*modalHost{}

// markChanged asks the host to make its dialogs again once this view is
// made.
func (h *modalHost) markChanged() {
	h.changed = true
	if h.posted {
		return
	}
	h.posted = true
	buildPost = append(buildPost, func() {
		h.posted = false
		if h.changed {
			h.changed = false
			h.rev.Update(func(n int) int { return n + 1 })
		}
	})
}

// remove forgets a record, closing its dialog if it shows.
func (h *modalHost) remove(key string, rec *modalRecord) {
	delete(h.recs, key)
	h.order = slices.DeleteFunc(h.order, func(k string) bool { return k == key })
	rec.dropped = true
	if rec.sig.Peek() {
		rec.sig.Set(false)
	}
	h.markChanged()
}

// forgetUnseen closes the dialogs the view did not ask for as it was
// made.
func (h *modalHost) forgetUnseen() {
	for key, rec := range h.recs {
		if rec.gen != buildGen {
			h.remove(key, rec)
		}
	}
}

// render makes a dialog for each open record, its content following the
// view's revision.
func (h *modalHost) render() {
	for _, key := range h.order {
		rec := h.recs[key]
		if rec == nil {
			continue
		}
		bodyRev := h.bodyRev
		ui.Watch(rec.sig.Get, func(on bool, _ bool) {
			if on || rec.dropped || rec.closed {
				return
			}
			rec.closed = true
			if rec.ptr != nil {
				*rec.ptr = false
			}
			touch()
		})
		ui.Dialog(rec.sig, func(panel ui.Element) {
			ui.DynamicOn(bodyRev.Get, func(int) {
				prev := buildingModal
				buildingModal = true
				rec.fn()
				buildingModal = prev
			})
		})
	}
}

// modal is modal(&open, fn) for MyGo 1.0's ui.Dialog.
func modal(open *bool, fn func()) {
	key := siteKey(2)
	c := ui.Current()
	host := modalHosts[c]
	if host == nil {
		// Outside a window made by dynamicView: make the dialog here, as
		// a view of its own.
		if !*open {
			return
		}
		sig := ui.NewSignal(true)
		ui.Watch(sig.Get, func(on bool, _ bool) {
			if !on {
				*open = false
				touch()
			}
		})
		ui.Dialog(sig, func(panel ui.Element) { fn() })
		return
	}
	rec := host.recs[key]
	if rec == nil {
		if !*open {
			return
		}
		rec = &modalRecord{ptr: open, fn: fn, sig: ui.NewSignal(true), gen: buildGen, ctx: c}
		host.recs[key] = rec
		host.order = append(host.order, key)
		host.markChanged()
		return
	}
	rec.gen = buildGen
	if rec.closed {
		if *open {
			*open = false
		}
		return
	}
	if !*open {
		host.remove(key, rec)
		return
	}
	rec.fn = fn
}

type alertState struct {
	result int
	ptr    *bool
	closed bool
	gen    int
	ctx    *ui.Context
}

var alertStates = map[string]*alertState{}

// alertDialog is the old ui.AlertDialog for MyGo 1.0's declarative one:
// it shows the alert while *open holds, returns the button chosen after a
// click (closing the alert), and sets *open false so the caller knows it
// closed.
func alertDialog(open *bool, title, message string, buttons ...string) int {
	key := siteKey(2)
	st := alertStates[key]
	if st == nil {
		st = &alertState{result: -1}
		alertStates[key] = st
	}
	st.gen, st.ctx = buildGen, ui.Current()
	if st.result >= 0 {
		r := st.result
		st.result, st.ptr = -1, nil
		*open = false
		return r
	}
	if st.ptr != nil && !*st.ptr {
		st.ptr, st.closed = nil, true
	}
	if *open && st.closed {
		*open, st.closed = false, false
	}
	if !*open {
		st.ptr = nil
		return -1
	}
	st.ptr = open
	sig := ui.NewSignal(true)
	ui.Watch(sig.Get, func(on bool, _ bool) {
		if !on && st.result < 0 {
			st.ptr, st.closed = nil, true
			*open = false
			touch()
		}
	})
	bs := make([]ui.AlertButton, len(buttons))
	for i, label := range buttons {
		i, label := i, label
		bs[i] = ui.AlertButton{Label: label, OnClick: func() {
			st.result, st.ptr, st.closed = i, nil, false
			*open = false
			touch()
		}}
	}
	ui.AlertDialog(sig, title, message, bs...)
	return -1
}

// ---- splits ----

// splitPanes is ui.Split for 1.0, keeping the size in a plain float32 as
// the pre-1.0 app did.
func splitPanes(size *float32, vertical, percent bool, first, second func()) *ui.SplitElement {
	sig := ui.NewSignal(*size)
	ui.Watch(sig.Get, func(v float32, _ float32) {
		*size = v
	})
	switch {
	case vertical && percent:
		return ui.SplitVerticalPercent(sig, first, second)
	case vertical:
		return ui.SplitVertical(sig, first, second)
	case percent:
		return ui.SplitPercent(sig, first, second)
	default:
		return ui.Split(sig, first, second)
	}
}

// tabsBase is ui.TabsBase keeping the chosen index in a plain int.
func tabsBase(v any) *ui.TabsParts {
	switch p := v.(type) {
	case *int:
		sig := ui.NewSignal(*p)
		tabs := ui.TabsBase(sig)
		ui.Watch(sig.Get, func(n int, _ int) {
			if n != *p {
				*p = n
				touch()
			}
		})
		return tabs
	case *ui.Signal[int]:
		return ui.TabsBase(p)
	}
	panic(fmt.Sprintf("tabsBase: unsupported %T", v))
}

// ---- lists, tables and trees ----

// Selection is the pre-1.0 selection set: keys chosen in a list: a click
// chooses one, Cmd-click adds one, and so on.
type Selection[K comparable] struct {
	set *ui.Set[any]
}

func (s *Selection[K]) ensureSet() *ui.Set[any] {
	if s.set == nil {
		s.set = ui.NewSet[any]()
	}
	return s.set
}

func (s *Selection[K]) Has(k K) bool { return s.ensureSet().Has(any(k)) }
func (s *Selection[K]) Len() int     { return s.ensureSet().PeekLen() }
func (s *Selection[K]) Add(k K)      { s.ensureSet().Add(any(k)) }
func (s *Selection[K]) Remove(k K)   { s.ensureSet().Delete(any(k)) }
func (s *Selection[K]) Clear()       { s.ensureSet().Clear() }
func (s *Selection[K]) All() iter.Seq[K] {
	return func(yield func(K) bool) {
		for _, k := range s.ensureSet().PeekKeys() {
			if v, ok := k.(K); ok {
				if !yield(v) {
					return
				}
			}
		}
	}
}

// ListState is the pre-1.0 state of a list, table or outline.
type ListState struct {
	Key                func(row int) any
	KeepOffset         bool
	FollowEnd          bool
	FollowAnimation    *ui.Animation
	MoveAnimation      *ui.Animation
	Selected           *int
	Selection          any
	MenuKeepsSelection bool
	Label              func(row int) string
	Header             func(row int) bool
	Reorder            func(rows []int, to int)
	DragRows           func(rows []int) any
	DragSelect         bool
	CellSelect         bool
	Cells              ui.ColumnRange
	CellsStyle         ui.CellsStyle
	Sort               *ui.SortOrder
	SortBy             *[]ui.SortOrder
	Columns            ui.TableLayout
	RoundRows          bool
	RowHeight          float32
	HeaderMenu         func(m *ui.Menu, col int)
	HeaderCell         func(cell ui.Element, col int)
	CellMenu           func(m *ui.Menu, row, col int)
	EndReached         func(last int)
	NearEnd            int

	changed, submitted bool
	chooseRow          int
	hasChoose          bool
	userKey            any
	hasUserKey         bool
	pivotKey           any
	hasPivot           bool
	clickMods          ui.Modifiers
	clicking           bool
	scrollRow          int
	scrollAlign        style.Alignment
	hasScroll          bool
	revealRow          int
	hasReveal          bool
	scrollEnd          bool
	scroll             *ui.ScrollState
	list               *ui.ListElement[int, any]
	scrollToFn         func(row int, align style.Alignment)
	scrollEndFn        func()
	visibleFn          func() (int, int)
	atEndFn            func() bool
}

func (s *ListState) Changed() bool   { return s.changed }
func (s *ListState) Submitted() bool { return s.submitted }

// Submit activates the row chosen in the next frame, as Enter or a
// double click does (Submitted).
func (s *ListState) Submit() {
	s.submitted = true
	touch()
}

func (s *ListState) Choose(row int) {
	s.chooseRow, s.hasChoose = row, true
	touch()
}
func (s *ListState) HoldPlace() {}
func (s *ListState) ScrollTo(row int, align style.Alignment) {
	s.scrollRow, s.scrollAlign, s.hasScroll = row, align, true
	if s.scrollToFn != nil {
		s.scrollToFn(row, align)
		return
	}
	// Called while the view is being made, before the list exists:
	// finishList applies the pending scroll in this build. Calling
	// touch() here would post a remake that can replace the list before
	// its first layout, losing the scroll.
}
func (s *ListState) ScrollIntoView(row int) {
	s.revealRow, s.hasReveal = row, true
	if s.scrollToFn != nil {
		s.scrollToFn(row, 0)
		return
	}
	touch()
}
func (s *ListState) ScrollToEnd() {
	s.scrollEnd = true
	if s.scrollEndFn != nil {
		s.scrollEndFn()
		return
	}
	touch()
}
func (s *ListState) Visible() (int, int) {
	if s.visibleFn != nil {
		return s.visibleFn()
	}
	return 0, 0
}
func (s *ListState) AtEnd() bool {
	if s.atEndFn != nil {
		return s.atEndFn()
	}
	return true
}

// Selection set of a state field, as *ui.Set[any].
type setHolder interface{ ensureSet() *ui.Set[any] }

func selectionSet(v any) *ui.Set[any] {
	if h, ok := v.(setHolder); ok {
		return h.ensureSet()
	}
	return nil
}

// These helpers reach the unexported parts of MyGo's lists, tables, trees
// and outline tables that 1.0 gives no public method for: the choice's
// Shift anchor, which a view made again would otherwise forget, and the
// outline table's rows, to wire dragging and reordering as a table does.

func fieldOf(v reflect.Value, name string) (reflect.Value, bool) {
	f := v.FieldByName(name)
	if !f.IsValid() {
		return reflect.Value{}, false
	}
	if f.CanInterface() {
		return f, true
	}
	if !f.CanAddr() {
		return reflect.Value{}, false
	}
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem(), true
}

// choiceOf returns the *choice behind el, a list, table, tree or outline
// table element.
func choiceOf(el any) (reflect.Value, bool) {
	var walk func(reflect.Value) (reflect.Value, bool)
	walk = func(v reflect.Value) (reflect.Value, bool) {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}
		if f, ok := fieldOf(v, "ch"); ok && f.Kind() == reflect.Pointer && !f.IsNil() {
			return f, true
		}
		for _, name := range []string{"ListElement", "Rows", "table"} {
			f, ok := fieldOf(v, name)
			if !ok {
				continue
			}
			if f.Kind() == reflect.Pointer || f.Kind() == reflect.Struct {
				if c, ok := walk(f); ok {
					return c, true
				}
			}
		}
		return reflect.Value{}, false
	}
	return walk(reflect.ValueOf(el))
}

// applyChoicePivot gives the element's choice the row Shift extends from.
func applyChoicePivot(el any, state *ListState, n int, key func(i int) any) {
	if !state.hasPivot || state.pivotKey == nil {
		return
	}
	ch, ok := choiceOf(el)
	if !ok || ch.IsNil() {
		return
	}
	cv := ch.Elem()
	idx := 0
	for i := range n {
		if key(i) == state.pivotKey {
			idx = i
			break
		}
	}
	set := func(name string, v reflect.Value) {
		f, ok := fieldOf(cv, name)
		if !ok {
			return
		}
		f.Set(v)
	}
	set("pivot", reflect.ValueOf(idx))
	set("pivotKey", reflect.ValueOf(&state.pivotKey).Elem())
	set("pivoted", reflect.ValueOf(true))
}

// trackListMods notes the modifiers of the click or key choosing a row, so
// listChange tells a plain choice (which becomes the Shift anchor) from a
// Shift extension (which keeps it).
func trackListMods(el ui.Element, state *ListState) {
	el.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				state.clicking, state.clickMods = true, ev.Mods
			}
		case ui.InputPointerUp:
			state.clicking = false
		case ui.InputKeyDown:
			state.clicking, state.clickMods = true, ev.Mods
		}
	})
}

// outlineTableOf returns the *TableElement inside an outline table.
func outlineTableOf(el any) (reflect.Value, bool) {
	v := reflect.ValueOf(el)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return reflect.Value{}, false
	}
	f, ok := fieldOf(v.Elem(), "table")
	if !ok || f.Kind() != reflect.Pointer || f.IsNil() {
		return reflect.Value{}, false
	}
	return f, true
}

// outlineDragRows wires an outline table's rows to drag and reorder, as a
// table's own DragRows and Reorder do.
func outlineDragRows(el any, state *ListState) {
	tbl, ok := outlineTableOf(el)
	if !ok {
		return
	}
	if fn := state.DragRows; fn != nil {
		if m := tbl.MethodByName("DragRows"); m.IsValid() {
			m.Call([]reflect.Value{reflect.ValueOf(func(rows []int) any { return fn(rows) })})
		}
	}
	if fn := state.Reorder; fn != nil {
		if m := tbl.MethodByName("Reorder"); m.IsValid() {
			m.Call([]reflect.Value{reflect.ValueOf(func(rows []int, to int) { fn(rows, to) })})
		}
	}
}

// chainPointerMove adds fn to el's pointer-move handler, keeping the one
// it already has: MyGo 1.0 lets one element follow the pointer, and the
// innermost such element wins, so an element around a terminal never
// hears the moves the terminal itself takes.
func chainPointerMove(el ui.Element, fn func(x, y float32)) ui.Element {
	v := reflect.ValueOf(&el).Elem()
	c, ok := fieldOf(v, "c")
	if !ok || c.IsNil() {
		return el
	}
	ctx := reflect.ValueOf(c.Interface()).Elem()
	e, ok := fieldOf(ctx, "e")
	if !ok || e.IsNil() {
		return el
	}
	ext, ok := fieldOf(e.Elem(), "ext")
	if !ok || ext.Kind() != reflect.Slice {
		return el
	}
	id, ok := fieldOf(v, "id")
	if !ok || id.Kind() != reflect.Uint32 {
		return el
	}
	i := int(id.Uint())
	if i < 0 || i >= ext.Len() || ext.Index(i).IsNil() {
		return el
	}
	move, ok := fieldOf(ext.Index(i).Elem(), "onMove")
	if !ok || move.Type() != reflect.TypeOf((func(float32, float32))(nil)) {
		return el
	}
	moved, _ := move.Interface().(func(x, y float32))
	wrapped := fn
	if moved != nil {
		wrapped = func(x, y float32) {
			fn(x, y)
			moved(x, y)
		}
	}
	move.Set(reflect.ValueOf(wrapped))
	return el
}

// itemKey is the key of row i of n rows in state.
func listKey(state *ListState, i int) any {
	if state.Key != nil {
		return state.Key(i)
	}
	return i
}

// listIndex finds the row whose key is k among n rows, -1 for none.
func listIndex(state *ListState, k any, n int) int {
	if k == nil {
		return -1
	}
	for i := 0; i < n; i++ {
		if listKey(state, i) == k {
			return i
		}
	}
	return -1
}

// beginList prepares the selection of a list or table being made for n
// rows, returning the selection signal and the set SelectMany takes, if
// any.
func beginList(state *ListState, n int) (*ui.Signal[any], *ui.Set[any]) {
	idx := -1
	switch {
	case state.hasChoose:
		idx, state.hasChoose = state.chooseRow, false
	case state.Selected != nil && *state.Selected >= 0 && *state.Selected < n:
		idx = *state.Selected
	}
	if state.hasUserKey {
		state.hasUserKey = false
		if i := listIndex(state, state.userKey, n); i >= 0 {
			idx = i
			if state.Selected != nil {
				*state.Selected = i
			}
		} else if state.Selected != nil {
			*state.Selected = -1
			idx = -1
		}
	}
	var key any
	if idx >= 0 {
		key = listKey(state, idx)
	}
	sig := ui.NewSignal[any](key)
	set := selectionSet(state.Selection)
	if state.scroll == nil {
		state.scroll = ui.NewScrollState()
	}
	buildPost = append(buildPost, func() {
		state.changed, state.submitted = false, false
	})
	return sig, set
}

// listChange records the user choosing row i (or none, -1), as the old
// list's Changed did.
func listChange(state *ListState, sig *ui.Signal[any], set *ui.Set[any], n int, i int) {
	if i >= 0 {
		key := listKey(state, i)
		state.userKey, state.hasUserKey = key, true
		if !state.clicking || state.clickMods&ui.Shift == 0 || !state.hasPivot {
			state.pivotKey, state.hasPivot = key, true
		}
	} else {
		state.userKey, state.hasUserKey = nil, false
	}
	state.clicking = false
	if state.Selected != nil {
		*state.Selected = i
	}
	state.changed = true
	touch()
}

// watchListSelection tells state of the row the user chose, as the list's
// selection signal changes.
func watchListSelection(state *ListState, sig *ui.Signal[any], set *ui.Set[any], n int) {
	ui.Watch(sig.Get, func(k, _ any) {
		i := listIndex(state, k, n)
		if state.hasUserKey && state.userKey == k {
			return
		}
		if state.Selected != nil {
			if i == *state.Selected && !state.hasUserKey {
				return
			}
		} else if k == nil {
			return
		}
		listChange(state, sig, set, n, i)
	})
}

// finishList applies the selections and scroll requests to l.
func finishList(state *ListState, n int, sig *ui.Signal[any], set *ui.Set[any], l *ui.ListElement[int, any]) {
	l.Select(sig)
	if set != nil {
		l.SelectMany(set)
	}
	if state.KeepOffset {
		l.KeepOffset(true)
	}
	if state.FollowEnd {
		l.FollowEnd()
	}
	if state.RowHeight > 0 {
		l.RowHeight(state.RowHeight)
	}
	if state.Header != nil {
		header := state.Header
		l.Header(func(i int) bool { return header(i) })
	}
	if state.Label != nil {
		label := state.Label
		l.RowLabel(func(i int) string { return label(i) })
	}
	if state.EndReached != nil {
		end := state.EndReached
		l.EndReached(func(last int) { end(last) })
	}
	l.OnActivate(func(i int) {
		if state.Selected != nil {
			*state.Selected = i
		}
		state.submitted = true
		touch()
	})
	if state.DragRows != nil {
		dr := state.DragRows
		l.DragRows(func(rows []int) any { return dr(rows) })
	}
	if state.Reorder != nil {
		re := state.Reorder
		l.Reorder(func(rows []int, to int) { re(rows, to) })
	}
	state.scrollToFn = func(row int, align style.Alignment) { l.ScrollTo(row, align) }
	state.scrollEndFn = func() { l.ScrollToEnd() }
	state.visibleFn = func() (int, int) { return l.Visible() }
	state.atEndFn = func() bool { return l.AtEnd() }
	if state.hasScroll || state.hasReveal || state.scrollEnd {
		state.scroll = ui.NewScrollState()
	}
	l.TrackScroll(state.scroll)
	applyListScroll(state, l)
	state.list = l
}

// applyListScroll applies the scroll requests made on state to l.
func applyListScroll[T any, K comparable](state *ListState, l *ui.ListElement[T, K]) {
	if state.hasScroll {
		l.ScrollTo(state.scrollRow, state.scrollAlign)
		state.hasScroll = false
	}
	if state.hasReveal {
		l.ScrollTo(state.revealRow, 0)
		state.hasReveal = false
	}
	if state.scrollEnd {
		l.ScrollToEnd()
		state.scrollEnd = false
	}
}

// listView is the old listView(&state, n, row) on MyGo 1.0's ui.List.
func listView(state *ListState, n int, row func(int)) ui.Element {
	if n < 0 {
		n = 0
	}
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	sig, set := beginList(state, n)
	l := ui.List[int, any](items, func(i int) any { return listKey(state, i) }, func(i int, _ ui.ListRow) {
		row(i)
	})
	// The app's rows color their chosen text with the accent's text,
	// as the old UI did: keep the accent without the focus too, so that
	// the text stays on the accent rather than on the gray the chosen
	// rows take while the list has no focus.
	l.KeepAccent()
	watchListSelection(state, sig, set, n)
	finishList(state, n, sig, set, l)
	applyChoicePivot(l, state, n, func(i int) any { return listKey(state, i) })
	trackListMods(l.Element, state)
	return l.Element
}

// tableView is the old tableView(&state, columns, n, cell) on MyGo 1.0's
// ui.Table.
func tableView(state *ListState, columns []ui.TableColumn, n int, cell func(row, col int)) ui.Element {
	if n < 0 {
		n = 0
	}
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	sig, set := beginList(state, n)
	t := ui.Table[int, any](items, func(i int) any { return listKey(state, i) }, columns, func(i int, col int) {
		cell(i, col)
	})
	t.Rows.KeepAccent()
	watchListSelection(state, sig, set, n)
	finishList(state, n, sig, set, t.Rows)
	if state.CellMenu != nil {
		cm := state.CellMenu
		t.CellMenu(func(m *ui.Menu, i int, col int) { cm(m, i, col) })
	}
	if state.HeaderMenu != nil {
		hm := state.HeaderMenu
		t.HeaderMenu(func(m *ui.Menu, col int) { hm(m, col) })
	}
	if state.HeaderCell != nil {
		hc := state.HeaderCell
		t.HeaderCell(func(cell ui.Element, col int) { hc(cell, col) })
	}
	if state.DragRows != nil {
		dr := state.DragRows
		t.DragRows(func(rows []int) any { return dr(rows) })
	}
	if state.Reorder != nil {
		re := state.Reorder
		t.Reorder(func(rows []int, to int) { re(rows, to) })
	}
	if state.DragSelect {
		t.DragSelect()
	}
	if state.RoundRows {
		t.RoundRows()
	}
	if len(state.Columns.Order) > 0 || len(state.Columns.Widths) > 0 {
		layout := ui.NewSignalFunc(state.Columns, ui.TableLayout.Equal)
		t.Columns(layout)
		ui.WatchFunc(layout.Get, func(v, _ ui.TableLayout) {
			state.Columns = v
		}, ui.TableLayout.Equal)
	}
	if state.Sort != nil {
		sortSig := ui.NewSignal(*state.Sort)
		t.Sort(sortSig)
		ui.Watch(sortSig.Get, func(v ui.SortOrder, _ ui.SortOrder) {
			if *state.Sort != v {
				*state.Sort = v
				touch()
			}
		})
	}
	if state.SortBy != nil {
		bySig := ui.NewSignalFunc(slices.Clone(*state.SortBy), func(a, b []ui.SortOrder) bool { return slices.Equal(a, b) })
		t.SortBy(bySig)
		ui.WatchFunc(bySig.Get, func(v, _ []ui.SortOrder) {
			*state.SortBy = v
			touch()
		}, func(a, b []ui.SortOrder) bool { return slices.Equal(a, b) })
	}
	applyChoicePivot(t, state, n, func(i int) any { return listKey(state, i) })
	trackListMods(t.Element, state)
	return t.Element
}

// OutlineState is the pre-1.0 state of a tree.
type OutlineState[K comparable] struct {
	List       ListState
	Open       Selection[K]
	Indent     float32
	Prefix     func(r OutlineRow)
	Generation uint64

	rows    []K
	depths  []int
	openSig string
}

// openSignature names what is open in s, so that the tree's view is made
// again when its arrow or keys open or close an item.
func openSignature[K comparable](s *ui.Set[K]) string {
	keys := s.PeekKeys()
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%T:%v", k, k)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\x00")
}

// Rows is how many rows the tree showed last.
func (s *OutlineState[K]) Rows() int { return len(s.rows) }

// Item is the item of row i of the tree shown last.
func (s *OutlineState[K]) Item(i int) K {
	if i < 0 || i >= len(s.rows) {
		var z K
		return z
	}
	return s.rows[i]
}

// Depth is how deep row i of the tree shown last is.
func (s *OutlineState[K]) Depth(i int) int {
	if i < 0 || i >= len(s.depths) {
		return 0
	}
	return s.depths[i]
}

func (s *OutlineState[K]) layout(roots []K, children func(K) []K) {
	s.rows, s.depths = s.rows[:0], s.depths[:0]
	open := s.Open.ensureSet()
	var walk func([]K, int)
	walk = func(ids []K, depth int) {
		for _, k := range ids {
			s.rows = append(s.rows, k)
			s.depths = append(s.depths, depth)
			if open.PeekHas(any(k)) {
				if kids := children(k); len(kids) > 0 {
					walk(kids, depth+1)
				}
			}
		}
	}
	walk(roots, 0)
}

// OutlineRow is what an outline row's prefix gets in MyGo 1.0.
type OutlineRow = ui.TreeRow

// outlineRowIndex finds the flat row of k, -1 for none.
func outlineRowIndex[K comparable](state *OutlineState[K], k any) int {
	key, ok := k.(K)
	if !ok {
		return -1
	}
	for i := range state.rows {
		if state.rows[i] == key {
			return i
		}
	}
	return -1
}

// outlineView is the old outlineView(&state, roots, children, row) on
// MyGo 1.0's ui.Tree.
func outlineView[K comparable](state *OutlineState[K], roots []K, children func(K) []K, row func(item K)) ui.Element {
	state.List.scroll = ensureScroll(state.List.scroll)
	open := state.Open.ensureSet()
	state.layout(roots, children)
	state.List.Key = func(i int) any {
		if i >= 0 && i < len(state.rows) {
			return any(state.rows[i])
		}
		return nil
	}
	sig, set := beginList(&state.List, len(state.rows))
	ui.Watch(func() string { return openSignature(open) }, func(now, _ string) {
		if now == state.openSig {
			return
		}
		state.openSig = now
		state.layout(roots, children)
		touch()
	})
	t := ui.Tree[K, any](roots, func(k K) any { return any(k) }, children, func(k K, _ ui.TreeRow) {
		row(k)
	}).Expanded(open)
	t.KeepAccent()
	if state.Indent > 0 {
		t.Indent(state.Indent)
	}
	if state.Prefix != nil {
		prefix := state.Prefix
		t.Prefix(func(r ui.TreeRow) { prefix(r) })
	}
	t.Select(sig)
	if set != nil {
		t.SelectMany(set)
	}
	if state.List.MenuKeepsSelection {
		t.MenuKeepsSelection()
	}
	if state.List.DragSelect {
		t.DragSelect()
	} else if state.List.DragRows != nil {
		dr := state.List.DragRows
		t.DragRows(func(rows []int) any { return dr(rows) })
	}
	if state.List.Reorder != nil {
		re := state.List.Reorder
		t.Reorder(func(rows []int, to int) { re(rows, to) })
	}
	if state.List.Label != nil {
		label := state.List.Label
		t.RowLabel(func(k K) string {
			if i := outlineRowIndex(state, any(k)); i >= 0 {
				return label(i)
			}
			return ""
		})
	}
	watchListSelection(&state.List, sig, set, len(state.rows))
	t.OnActivate(func(K) {
		state.List.submitted = true
		touch()
	})
	if state.List.KeepOffset {
		t.KeepOffset(true)
	}
	if state.List.RowHeight > 0 {
		t.RowHeight(state.List.RowHeight)
	}
	state.List.scrollToFn = func(row int, align style.Alignment) { t.ListElement.ScrollTo(row, align) }
	state.List.scrollEndFn = func() { t.ListElement.ScrollToEnd() }
	state.List.visibleFn = func() (int, int) { return t.ListElement.Visible() }
	state.List.atEndFn = func() bool { return t.ListElement.AtEnd() }
	if state.List.hasScroll || state.List.hasReveal || state.List.scrollEnd {
		state.List.scroll = ui.NewScrollState()
	}
	t.TrackScroll(state.List.scroll)
	applyListScroll(&state.List, t.ListElement)
	applyChoicePivot(t, &state.List, len(state.rows), func(i int) any { return any(state.rows[i]) })
	trackListMods(t.Element, &state.List)
	return t.Element
}

// outlineTableView is the old outlineTableView(&state, columns, roots,
// children, cell) on MyGo 1.0's ui.OutlineTable.
func outlineTableView[K comparable](state *OutlineState[K], columns []ui.TableColumn, roots []K, children func(K) []K, cell func(item K, col int)) ui.Element {
	state.List.scroll = ensureScroll(state.List.scroll)
	open := state.Open.ensureSet()
	state.layout(roots, children)
	state.List.Key = func(i int) any {
		if i >= 0 && i < len(state.rows) {
			return any(state.rows[i])
		}
		return nil
	}
	sig, set := beginList(&state.List, len(state.rows))
	ui.Watch(func() string { return openSignature(open) }, func(now, _ string) {
		if now == state.openSig {
			return
		}
		state.openSig = now
		state.layout(roots, children)
		touch()
	})
	t := ui.OutlineTable[K, any](roots, func(k K) any { return any(k) }, children, columns, cell).Expanded(open)
	keepAccentOutline(t)
	if state.List.Sort != nil {
		sortSig := ui.NewSignal(*state.List.Sort)
		t.Sort(sortSig)
		ui.Watch(sortSig.Get, func(v ui.SortOrder, _ ui.SortOrder) {
			if *state.List.Sort != v {
				*state.List.Sort = v
				touch()
			}
		})
	}
	if state.Indent > 0 {
		t.Indent(state.Indent)
	}
	if state.Prefix != nil {
		prefix := state.Prefix
		t.Prefix(func(r ui.TreeRow) { prefix(r) })
	}
	t.Select(sig)
	if set != nil {
		t.SelectMany(set)
	}
	if state.List.Label != nil {
		label := state.List.Label
		t.RowLabel(func(k K) string {
			if i := outlineRowIndex(state, any(k)); i >= 0 {
				return label(i)
			}
			return ""
		})
	}
	watchListSelection(&state.List, sig, set, len(state.rows))
	t.OnActivate(func(K) {
		state.List.submitted = true
		touch()
	})
	if state.List.KeepOffset {
		t.KeepOffset(true)
	}
	if state.List.RowHeight > 0 {
		t.RowHeight(state.List.RowHeight)
	}
	outlineDragRows(t, &state.List)
	applyChoicePivot(t, &state.List, len(state.rows), func(i int) any { return any(state.rows[i]) })
	trackListMods(t.Element, &state.List)
	return t.TrackScroll(state.List.scroll)
}

func ensureScroll(s *ui.ScrollState) *ui.ScrollState {
	if s == nil {
		return ui.NewScrollState()
	}
	return s
}

// keepAccentOutline shows the chosen rows of an outline table in the
// accent without the focus too, as listView, tableView and outlineView do:
// the app's chosen rows color their text with the accent's text.
func keepAccentOutline[T any, K comparable](o *ui.OutlineTableElement[T, K]) {
	v := reflect.ValueOf(o).Elem()
	table, ok := fieldOf(v, "table")
	if !ok || table.Kind() != reflect.Pointer || table.IsNil() {
		return
	}
	rows, ok := fieldOf(table.Elem(), "Rows")
	if !ok || rows.IsNil() {
		return
	}
	if m := rows.MethodByName("KeepAccent"); m.IsValid() {
		m.Call(nil)
	}
}
