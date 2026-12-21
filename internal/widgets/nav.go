package widgets

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NavPage is a page of NavPages: an entry in its tree, and what it shows.
type NavPage struct {
	// ID names the page, unique among the pages.
	ID string
	// Parent is the ID of the page whose entry this one's sits under, ""
	// at the top. A parent comes before its children in the list.
	Parent string
	// Hidden leaves the page out of the tree: it shows only when Page asks
	// for it, as the connection editor's protocol page does.
	Hidden bool
	// Title is the entry's text and the page's heading, from locales:
	// asked each time it is drawn, so it follows the language.
	Title func() string
	// View builds the page, below its heading; nil shows nothing.
	View func()
}

// NavState is the state of NavPages, which the caller keeps: the page
// shown, and the tree's.
type NavState struct {
	// Page is the ID of the page shown: "", or an ID no page has, is the
	// first page. Setting it shows that page.
	Page string
	// Changed runs after the tree chooses another page, for a caller that
	// keeps Page in a signal or rebuilds its view.
	Changed func()

	expanded *ui.Set[string]
	opened   bool // the entries with children opened, the first time
	scrolls  map[string]*ui.ScrollState
}

// scrollState is where the page id scrolls, kept across views made anew.
func (s *NavState) scrollState(id string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	st := s.scrolls[id]
	if st == nil {
		st = ui.NewScrollState()
		s.scrolls[id] = st
	}
	return st
}

// NavWidth is the width of the tree of NavPages, in DIPs.
const NavWidth = 168

// NavPages is a window of pages, as a preferences window's: a tree of
// their titles on the left, the page chosen on the right, under its
// title. Every entry with children starts open.
func NavPages(s *NavState, pages []NavPage) ui.Element {
	byID := make(map[string]*NavPage, len(pages))
	children := map[string][]string{}
	var roots []string
	for i := range pages {
		p := &pages[i]
		byID[p.ID] = p
		if p.Hidden {
			continue
		}
		if p.Parent == "" {
			roots = append(roots, p.ID)
		} else {
			children[p.Parent] = append(children[p.Parent], p.ID)
		}
	}
	if s.expanded == nil {
		s.expanded = ui.NewSet[string]()
	}
	if !s.opened {
		s.opened = true
		for id := range children {
			s.expanded.Add(id)
		}
	}
	if byID[s.Page] == nil && len(pages) > 0 {
		s.Page = pages[0].ID
	}
	sel := ui.NewSignal(s.Page)

	return ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		// With no page in the tree, as a protocol's own page has none,
		// the page takes the width.
		if len(roots) > 0 {
			tree := ui.Tree(roots, func(id string) string { return id }, func(id string) []string {
				return children[id]
			}, func(id string, _ ui.TreeRow) {
				ui.Text(byID[id].Title()).Style(style.SingleLine(true))
			}).Expanded(s.expanded).Select(sel).Style(
				style.Width(NavWidth), style.NoShrink(true), style.Padding(6, 4),
				style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0),
			)
			_ = tree
			ui.Watch(sel.Get, func(id string, _ string) {
				if id == "" || id == s.Page {
					return
				}
				if byID[id] == nil {
					return
				}
				s.Page = id
				if s.Changed != nil {
					s.Changed()
				}
			})
		}
		page := byID[s.Page]
		ui.Column().Key(s.Page).Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			if page == nil {
				return
			}
			ui.Text(page.Title()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Padding(14, 18, 8, 18))
			ui.ScrollView().TrackScroll(s.scrollState(s.Page)).Style(style.Grow(1)).Children(func() {
				ui.Column().Style(style.Padding(4, 18, 14, 18), style.Gap(10)).Children(func() {
					if page.View != nil {
						page.View()
					}
				})
			})
		})
	})
}
