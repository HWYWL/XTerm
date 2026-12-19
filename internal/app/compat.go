package app

import (
	"fmt"
	"iter"
	"runtime"
	"slices"

	"finallyshell/internal/uikit"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file bridges the immediate-mode ui API the app was written for to
// MyGo 1.0's retained, signal-based ui. Every window's root view is a
// ui.Dynamic following uikit.Rev: a handler that changes app state calls
// touch (or a.redraw or a.post, which do), the view is made again, and
// focus and caret survive as MyGo carries them across a remake.

// touch marks every open window as needing to be made again.
func touch() { uikit.Touch() }

var (
	buildDepth int
	buildOcc   = map[string]int{}
	buildPost  []func()
)

// dynamicView makes fn as the window's root view, and again whenever
// touch runs or the window is resized.
func dynamicView(fn func()) {
	buildDepth++
	buildOcc = map[string]int{}
	buildPost = buildPost[:0]
	ui.Dynamic(func() {
		uikit.Rev.Get()
		c := ui.Current()
		_ = c.Size().Get()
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
	buildDepth--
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

func textInput(v any) *ui.TextInputElement {
	switch p := v.(type) {
	case *string:
		sig := ui.NewSignal(*p)
		el := ui.TextInput(sig)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[string]:
		return ui.TextInput(p)
	case string:
		return ui.TextInput(ui.NewSignal(p))
	}
	panic(fmt.Sprintf("textInput: unsupported %T", v))
}

func textArea(v any) *ui.TextAreaElement {
	switch p := v.(type) {
	case *string:
		sig := ui.NewSignal(*p)
		el := ui.TextArea(sig)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[string]:
		return ui.TextArea(p)
	case string:
		return ui.TextArea(ui.NewSignal(p))
	}
	panic(fmt.Sprintf("textArea: unsupported %T", v))
}

func searchField(v any) *ui.TextInputElement {
	switch p := v.(type) {
	case *string:
		sig := ui.NewSignal(*p)
		el := ui.SearchField(sig)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[string]:
		return ui.SearchField(p)
	case string:
		return ui.SearchField(ui.NewSignal(p))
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

func selectInput(v any, options []string) ui.Element {
	switch p := v.(type) {
	case *string:
		sig := ui.NewSignal(*p)
		el := ui.Select(sig, options)
		el.OnChange(func() {
			*p = sig.Peek()
			touch()
		})
		return el
	case *ui.Signal[string]:
		return ui.Select(p, options)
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

// modal is modal(&open, fn) for MyGo 1.0's ui.Dialog.
func modal(open *bool, fn func()) {
	sig := ui.NewSignal(*open)
	ui.Watch(sig.Get, func(on bool, _ bool) {
		if on == *open {
			return
		}
		*open = on
		if !on {
			touch()
		}
	})
	ui.Dialog(sig, func(panel ui.Element) { fn() })
}

type alertState struct {
	result int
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
	if !*open {
		if st.result >= 0 {
			r := st.result
			st.result = -1
			return r
		}
		return -1
	}
	if st.result >= 0 {
		r := st.result
		st.result = -1
		*open = false
		return r
	}
	sig := ui.NewSignal(true)
	ui.Watch(sig.Get, func(on bool, _ bool) {
		if !on && *open && st.result < 0 {
			*open = false
			touch()
		}
	})
	bs := make([]ui.AlertButton, len(buttons))
	for i, label := range buttons {
		i, label := i, label
		bs[i] = ui.AlertButton{Label: label, OnClick: func() {
			st.result = i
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

func (s *Selection[K]) Has(k K) bool     { return s.ensureSet().Has(any(k)) }
func (s *Selection[K]) Len() int         { return s.ensureSet().PeekLen() }
func (s *Selection[K]) Add(k K)          { s.ensureSet().Add(any(k)) }
func (s *Selection[K]) Remove(k K)       { s.ensureSet().Delete(any(k)) }
func (s *Selection[K]) Clear()           { s.ensureSet().Clear() }
func (s *Selection[K]) All() iter.Seq[K] { return func(yield func(K) bool) {} }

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
	scrollRow          int
	scrollAlign        style.Alignment
	hasScroll          bool
	revealRow          int
	hasReveal          bool
	scrollEnd          bool
	scroll             *ui.ScrollState
	list               *ui.ListElement[int, any]
}

func (s *ListState) Changed() bool   { return s.changed }
func (s *ListState) Submitted() bool { return s.submitted }
func (s *ListState) Choose(row int)  { s.chooseRow, s.hasChoose = row, true }
func (s *ListState) HoldPlace()      {}
func (s *ListState) ScrollTo(row int, align style.Alignment) {
	s.scrollRow, s.scrollAlign, s.hasScroll = row, align, true
}
func (s *ListState) ScrollIntoView(row int) { s.revealRow, s.hasReveal = row, true }
func (s *ListState) ScrollToEnd()           { s.scrollEnd = true }
func (s *ListState) Visible() (int, int) {
	if s.list != nil {
		return s.list.Visible()
	}
	return 0, 0
}
func (s *ListState) AtEnd() bool {
	if s.list != nil {
		return s.list.AtEnd()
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
	if state.Selected != nil && idx != *state.Selected && !state.hasChoose {
		// The app set the row chosen; keep it.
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
	if state.Selected != nil {
		*state.Selected = i
	}
	state.changed = true
	touch()
}

// finishList applies the selections and scroll requests to l.
func finishList(state *ListState, n int, sig *ui.Signal[any], set *ui.Set[any], l *ui.ListElement[int, any]) {
	if set != nil {
		l.SelectMany(set)
	} else {
		l.Select(sig)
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
	state.list = l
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
	l.OnChange(func() {
		i := listIndex(state, sig.Peek(), n)
		listChange(state, sig, set, n, i)
	})
	finishList(state, n, sig, set, l)
	return l.TrackScroll(state.scroll)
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
	t.Rows.OnChange(func() {
		i := listIndex(state, sig.Peek(), n)
		listChange(state, sig, set, n, i)
	})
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
	t.Rows.TrackScroll(state.scroll)
	return t.Element
}

// OutlineState is the pre-1.0 state of a tree.
type OutlineState[K comparable] struct {
	List       ListState
	Open       Selection[K]
	Indent     float32
	Prefix     func(r OutlineRow)
	Generation uint64

	rows   []K
	depths []int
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

// outlineView is the old outlineView(&state, roots, children, row) on
// MyGo 1.0's ui.Tree.
func outlineView[K comparable](state *OutlineState[K], roots []K, children func(K) []K, row func(item K)) ui.Element {
	state.List.scroll = ensureScroll(state.List.scroll)
	sig, set := beginList(&state.List, len(roots))
	open := state.Open.ensureSet()
	state.layout(roots, children)
	t := ui.Tree[K, any](roots, func(k K) any { return any(k) }, children, func(k K, _ ui.TreeRow) {
		row(k)
	}).Expanded(open)
	if state.Indent > 0 {
		t.Indent(state.Indent)
	}
	if state.Prefix != nil {
		prefix := state.Prefix
		t.Prefix(func(r ui.TreeRow) { prefix(r) })
	}
	if set != nil {
		t.SelectMany(set)
	} else {
		t.Select(sig)
	}
	t.OnChange(func() {
		state.List.changed = true
		touch()
	})
	if state.List.KeepOffset {
		t.KeepOffset(true)
	}
	if state.List.RowHeight > 0 {
		t.RowHeight(state.List.RowHeight)
	}
	t.TrackScroll(state.List.scroll)
	return t.Element
}

// outlineTableView is the old outlineTableView(&state, columns, roots,
// children, cell) on MyGo 1.0's ui.OutlineTable.
func outlineTableView[K comparable](state *OutlineState[K], columns []ui.TableColumn, roots []K, children func(K) []K, cell func(item K, col int)) ui.Element {
	state.List.scroll = ensureScroll(state.List.scroll)
	sig, set := beginList(&state.List, len(roots))
	open := state.Open.ensureSet()
	state.layout(roots, children)
	t := ui.OutlineTable[K, any](roots, func(k K) any { return any(k) }, children, columns, cell).Expanded(open)
	if state.Indent > 0 {
		t.Indent(state.Indent)
	}
	if state.Prefix != nil {
		prefix := state.Prefix
		t.Prefix(func(r ui.TreeRow) { prefix(r) })
	}
	if set != nil {
		t.SelectMany(set)
	} else {
		t.Select(sig)
	}
	t.OnChange(func() {
		state.List.changed = true
		touch()
	})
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
	return t.TrackScroll(state.List.scroll)
}

func ensureScroll(s *ui.ScrollState) *ui.ScrollState {
	if s == nil {
		return ui.NewScrollState()
	}
	return s
}
