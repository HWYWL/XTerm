package app

import (
	"slices"
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The left column has three pages, switched by the row of tabs at its top
// (leftTabs): the server monitor (sidebar.go), the session tabs
// (sidebar.go), and Connections, the saved hosts in their folders, as
// MobaXterm's session tree and Xshell's Sessions pane keep them in the
// main window. Connections is the connection manager's tree (manager.go),
// with its search, menus and dragging, in one column: the names, a dot on
// the hosts with a session open, and the rest in a tooltip. Opening a host
// there opens a session as the start page does, and the page stays, to
// open the next.
//
// Both trees read a.hosts, so a change in one shows in the other at once.
// Each has its own managerState: what is open, chosen and searched, and
// its questions, which this page asks in the main window. It never shows
// the deleted hosts, so it asks before deleting one, and has neither the
// manager's filter nor its sort.
//
// The page shown and the folders open are kept in the settings
// (leftPanelPage, connectionTreeExpanded), on this device only: the
// folders by their IDs, which stay as they are renamed and moved.

// The pages of the left panel, in its tabs' order. The sessions page is the
// one it opens on, and the system page the one a.hosts' monitor fills: the
// tabs leave the monitor out while it is in the right column.
const (
	leftSystem = iota
	leftSessions
	leftConnections
	leftNotes
)

// leftPanel is the page the left panel shows, and what its Connections
// page keeps besides its tree.
type leftPanel struct {
	page int
	// focusSearch gives the page's search the keyboard in the next frame
	// it shows.
	focusSearch bool
	// saved are the IDs of the folders open, as the settings have them.
	saved []string
}

// connIndent is how far each level of the tree is indented, in DIPs.
const connIndent = 14

// restoreLeftPanel shows the page and opens the folders the settings
// keep: every folder before the user opened or closed any.
func (a *App) restoreLeftPanel() {
	switch a.settings.LeftPanelPage {
	case config.LeftPanelConnections:
		a.left.page = leftConnections
	case config.LeftPanelSystem:
		a.left.page = leftSystem
	case config.LeftPanelNotes:
		a.left.page = leftNotes
	}
	open := &a.connTree.tree.Open
	if ids := a.settings.ConnectionTreeExpanded; ids != nil {
		for _, id := range *ids {
			open.Add(managerItem{folder: id})
		}
	} else {
		for _, f := range a.hosts.Folders {
			open.Add(managerItem{folder: f.ID})
		}
	}
	a.left.saved = a.openFolders()
}

// openFolders are the IDs of the folders open in the page's tree, each
// after the one it is in.
func (a *App) openFolders() []string {
	out := []string{}
	for _, f := range a.allFolders() {
		if a.connTree.tree.Open.Has(managerItem{folder: f.ID}) {
			out = append(out, f.ID)
		}
	}
	return out
}

// keepFoldersOpen saves the folders open in the page's tree as they
// change: not while searching, as the search opens those holding what it
// finds, and closes them again once it is cleared.
func (a *App) keepFoldersOpen() {
	if a.connTree.searching {
		return
	}
	ids := a.openFolders()
	if slices.Equal(ids, a.left.saved) {
		return
	}
	a.left.saved = ids
	a.settings.ConnectionTreeExpanded = &ids
	a.saveSettings(a.settings)
}

// setLeftPage shows page in the left panel, and keeps the choice.
func (a *App) setLeftPage(page int) {
	if page == leftSystem && a.monitorOnRight() {
		page = leftSessions // the monitor's page is the right column's
	}
	if page == a.left.page {
		return
	}
	a.left.page = page
	a.settings.LeftPanelPage = ""
	switch page {
	case leftConnections:
		a.settings.LeftPanelPage = config.LeftPanelConnections
	case leftSystem:
		a.settings.LeftPanelPage = config.LeftPanelSystem
	case leftNotes:
		a.settings.LeftPanelPage = config.LeftPanelNotes
	}
	if page != leftSessions {
		a.endRename(false) // its field is in a row no longer shown
	}
	a.saveSettings(a.settings)
}

// leftPage is the page the left column shows: the monitor's page is the
// right column's while the monitor is there, so the session list shows.
func (a *App) leftPage() int {
	if a.left.page == leftSystem && a.monitorOnRight() {
		return leftSessions
	}
	return a.left.page
}

// leftTabs are the pages the left column shows, in the tabs' order, and
// their labels: the server monitor is left out while it is in the right
// column.
func (a *App) leftTabs() (pages []int, labels []string) {
	pages = []int{leftSystem, leftSessions, leftConnections, leftNotes}
	labels = []string{locales.System(), locales.SessionsTab(), locales.ConnectionsPage(), locales.Notes()}
	if a.monitorOnRight() {
		return pages[1:], labels[1:]
	}
	return pages, labels
}

// switchLeftPanel is the shortcut's: the Connections page with the
// keyboard in its search, or back to the sessions, with the keyboard in
// the terminal.
func (a *App) switchLeftPanel() {
	if a.left.page == leftConnections {
		a.setLeftPage(leftSessions)
		if s := a.current(); s != nil && s.term() != nil {
			s.bar.toTerm = true
		}
		return
	}
	if a.fullScreen.on {
		a.setFullScreen(false) // to show it
	}
	a.setLeftPage(leftConnections)
	a.left.focusSearch = true
}

// leftTabBar is the pane at the top of the left column: its pages, in the
// order leftTabs gives them, as plain links, the one shown in the text's
// color and the others muted. It is a pane of its own, as the row of
// session tabs is, with the gap of the panes below it.
func (a *App) leftTabBar() {
	pages, labels := a.leftTabs()
	page := a.leftPage()
	if !slices.Contains(pages, page) {
		page = pages[0]
	}
	top, bottom := glassTone()
	// TODO(mygo 1.0): .Gradient(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(sessionTabBarHeight), style.Padding(0, 6, 0, 6), style.Gap(theme.Space(1.5)), style.Align(style.Center), style.Radius(sessionTabRadius), style.BorderWidth(1), style.BorderColor(colors.frame), style.Overflow(style.Clip), ui.GradientFill(ui.LinearGradient{From: top, To: bottom, Angle: 180}))
	bar.Children(func() {
		// Each page in a pill of its own, with its corners round as its
		// height, so that the links show their bounds apart. The pills
		// share the row alike, the labels centered, so that they fill it
		// and shrink together when more pages come.
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, p := range pages {
			pill := ui.Row().Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(22), style.Padding(0, theme.Space(1)), style.Radius(11), style.BorderWidth(1), style.BorderColor(theme.Border), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case p == page:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				pill.Background(theme.Background)
			case pill.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				pill.Background(theme.SurfaceHover)
			}
			pill.Children(func() {
				t := ui.Text(labels[i]).Style(style.FontSize(11), style.SingleLine(true), style.MinWidth(0))
				if p == page {
					// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(theme.Text).FontWeight(600)
				} else {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(theme.TextMuted)
				}
			})
			pill.OnClick(func() {
				defer touch()

				a.setLeftPage(p)
			})
		}
	})
}

// showMonitorOfConnection shows the server monitor's page when a session
// connects from the connections, the page the left column opens on: the
// monitor is what one wants to see next.
func (a *App) showMonitorOfConnection() {
	// With the monitor on the right, its page is not in the left column:
	// stay on the connections the user just picked a host from rather than
	// jumping to the session list.
	if a.left.page == leftConnections && !a.monitorOnRight() {
		a.setLeftPage(leftSystem)
	}
}

// leftToolBar is the row under the tabs, with the page's own buttons: a
// local terminal and a new tab over the session list, a new connection over
// the tree. A page with none has no row.
func (a *App) leftToolBar() {
	page := a.leftPage()
	if page != leftSessions && page != leftConnections {
		return
	}
	ui.Row().Style(style.Padding(0, theme.Space(2), theme.Space(0.5), theme.Space(2)), style.Gap(2), style.Align(style.Center)).Children(func() {
		ui.Spacer()
		a.leftPageButtons(page)
	})
}

// leftPageButtons are the buttons of page, in its row under the tabs: the
// local terminal and a new tab, or a new connection.
func (a *App) leftPageButtons(page int) {
	switch page {
	case leftConnections:
		headerButton("plus", locales.NewConnection()).OnClick(func() {
			defer touch()

			m := &a.connTree
			a.newConnectionIn(m, a.treeTarget(m))
		})
	case leftSessions:
		headerButton("square-terminal", locales.LocalTerminal()).OnClick(func() {
			defer touch()

			a.openLocal(nil)
		})
		headerButton("plus", locales.NewTab()).OnClick(func() {
			defer touch()

			a.NewTab()
		})
	}
}

// headerButton is a button of the left column's tool row, and of the row of
// tabs: an icon button a little narrower than the others, so that the row
// stays compact in a sidebar of the default width.
func headerButton(icon, label string) ui.Element {
	return widgets.IconButton(icon, label).Style(style.Width(20))
}

// connectionPage is the Connections page: the search over the tree.
func (a *App) connectionPage() {
	m := &a.connTree
	var later []func() // what changes the tree, once it is built
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Gap(4), style.Padding(0, 4, 4, 4)).Children(func() {
		// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep m.query in a *ui.Signal and pass it
		search := searchField(&m.query).Placeholder(locales.SearchConnections()).Label(locales.SearchConnections()).
			Style(style.Width(style.Fill), style.Margin(0, 2))
		if a.left.focusSearch {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			search.Focus()
			a.left.focusSearch = false
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if search.Changed() {
			a.searchChanged(m)
		}
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if search.Shortcut(0, ui.KeyDown) {
			m.focus = true
		}
		search.OnSubmit(func() {
			defer touch()

			a.connectFound(m)
		})
		a.connTreeView(m, &later)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.saveErr != nil {
			ui.Text(m.saveErr()).Style(style.TextColor(theme.Danger), style.FontSize(12), style.Padding(0, 6))
		}
	})
	for _, fn := range later {
		fn()
	}
	a.keepFoldersOpen()
}

// connTreeView is the page's tree: one column, as the rows of the
// session list are, with its own arrows (the Prefix of its rows), so
// that the whole row takes the menu and the drops.
func (a *App) connTreeView(m *managerState, later *[]func()) {
	t := a.newManagerTree(m)
	choose := a.treeFrame(m, t)
	over := managerItem{}
	drop := a.treeDropZone(m, later, &over)
	// TODO(mygo 1.0): ui.OutlineRow is ui.TreeRow in 1.0, the row function's second argument
	var prefix ui.OutlineRow
	m.tree.Prefix = func(r ui.OutlineRow) { prefix = r }
	// TODO(mygo 1.0): ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys
	tree := outlineView(&m.tree, t.roots(), t.children, func(it managerItem) {
		a.connTreeRow(m, it, prefix, drop, later)
	}).Style(style.Grow(1), style.MinHeight(0))
	drop(tree, managerItem{}, "")
	m.over = over
	tree.Children(func() {
		if t.search && len(t.roots()) == 0 {
			widgets.Muted(locales.NoMatchingHosts()).Style(style.Padding(8, 10))
		} else if len(a.hosts.Live()) == 0 && len(a.hosts.Folders) == 0 {
			widgets.Muted(locales.ConnTreeEmpty()).Style(style.Padding(8, 10))
		}
	})
	a.newItemsMenu(tree, m, "", later)
	a.finishTree(m, tree, choose, later)
}

// TODO(mygo 1.0): ui.OutlineRow is ui.TreeRow in 1.0, the row function's second argument
// connTreeRow is the row of it, a folder or a host, as deep and open as
// r says.
func (a *App) connTreeRow(m *managerState, it managerItem, r ui.OutlineRow, drop func(ui.Element, managerItem, string), later *[]func()) {
	var f *config.Folder
	var h *config.Host
	into := ""
	if it.isHost() {
		if h = a.hosts.Host(it.host); h == nil {
			return
		}
		into = a.folderOf(h)
	} else {
		if f = a.hosts.Folder(it.folder); f == nil {
			return
		}
		into = f.ID
	}
	color, muted := theme.Text, theme.TextMuted
	if m.isChosen(it) {
		color, muted = theme.AccentText, theme.AccentText.Alpha(0.75)
	}
	row := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.AlignSelf(style.Stretch), style.Gap(5), style.Align(style.Center), style.Padding(4, 8, 4, 4), style.Radius(4))
	if it == m.over {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.14))
	}
	drop(row, it, into)
	// A list choosing one row does not choose it on a right-click: the
	// menu acts on the row it was opened on, chosen for it.
	row.ContextMenu(func(menu *ui.Menu) {
		*later = append(*later, func() {
			if i := m.rowOfItem(it); i >= 0 {
				m.row = i
			}
		})
		a.managerItemMenu(m, menu, it, later)
	})
	if h != nil {
		row.Tooltip(hostTooltip(h))
	}
	row.Children(func() {
		if r.Depth > 0 {
			// TODO(mygo 1.0): .Width(float32(r.Depth) * connIndent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(r.Depth)*connIndent), style.NoShrink(true))
		}
		arrow := r.Arrow().Size(16, 16).Center()
		if r.Branch {
			icon := "chevron-right"
			if r.Open {
				icon = "chevron-down"
			}
			arrow.Children(func() {
				ui.Icon(icons.Get(icon)).Style(style.FontSize(13), style.TextColor(muted))
			})
		}
		if f != nil {
			ui.Icon(icons.Get("folder")).Style(style.FontSize(15), style.TextColor(folderColor))
			ui.Text(f.Name).Style(style.SingleLine(true), style.MinWidth(0), style.TextColor(color))
			return
		}
		a.hostIcon(h, 14, color)
		ui.Text(h.Title()).Style(style.SingleLine(true), style.MinWidth(0), style.TextColor(color))
		if dot, ok := a.sessionDot(h); ok {
			widgets.StatusDot(dot)
		}
	})
}

// hostTooltip is the tooltip of a host's row: where it connects, and the
// first line of its notes.
func hostTooltip(h *config.Host) string {
	s := h.User + "@" + h.Addr + ":" + strconv.Itoa(h.PortOr22())
	if notes, _, _ := strings.Cut(h.Notes, "\n"); strings.TrimSpace(notes) != "" {
		s += "\n" + notes
	}
	return s
}

// sessionDot is the color of the dot of h's row: the color of its
// sessions' dots in the session list, of one connected, else of one
// connecting. ok is false when none is.
func (a *App) sessionDot(h *config.Host) (color style.Color, ok bool) {
	for _, s := range a.sessions {
		if s.Host == nil || s.Host.ID != h.ID { // a new tab, a local terminal
			continue
		}
		switch s.status {
		case statusConnected:
			return s.statusColor(theme), true
		case statusConnecting:
			color, ok = s.statusColor(theme), true
		}
	}
	return color, ok
}
