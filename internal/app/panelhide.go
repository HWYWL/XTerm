package app

import (
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The bottom panel under the terminal can collapse to its row of tabs,
// which stays at the bottom of the main area, and the terminal takes the
// rest of the height. A click on a tab's label opens the panel on that
// tab, at the height it had (terminalPct stays as it was); so do the
// button at the right end of the row, the row's context menu and the
// shortcut (scBottomPanel), which also collapse it.
//
// On the right of the terminal (rightcolumn.go), hiding the panel takes
// its column away, and a strip at the terminal's right edge keeps the
// button that shows it; under the monitor there, it collapses to its row
// of tabs at the column's bottom.
//
// The state is the settings' BottomPanelHidden, saved with the pane
// sizes. A panel row (paneltab.go) is the panel itself and ignores it, as
// full screen, which shows the terminal alone, does.

// noBottomPanel says why the tab has no bottom panel, "" when it has one:
// an object storage shows its files and has no shell's tabs, and a Redis
// server has none either.
func (a *App) noBottomPanel() string {
	switch s := a.current(); {
	case s.isObject():
		return locales.ObjectNoPanel()
	case s.isRedis():
		return locales.RedisNoPanel()
	case s.isDatabase():
		return locales.DatabaseNoPanel()
	case s.isRaw():
		return locales.RawNoPanel()
	}
	return ""
}

// setBottomPanelHidden collapses the bottom panel, or opens it, and
// saves the choice.
func (a *App) setBottomPanelHidden(hidden bool) {
	if !hidden {
		if why := a.noBottomPanel(); why != "" {
			a.notify(why)
			return
		}
	}
	if a.bottomHidden == hidden {
		return
	}
	a.bottomHidden = hidden
	a.saveLayout()
}

// toggleBottomPanel opens the collapsed bottom panel, or collapses it.
func (a *App) toggleBottomPanel() { a.setBottomPanelHidden(!a.bottomHidden) }

// openBottomTab shows tab in the bottom panel of the selected row: a
// panel row's own, else the one under the terminal, which opens if it
// was collapsed.
func (a *App) openBottomTab(tab int) {
	if why := a.noBottomPanel(); why != "" {
		a.notify(why)
		return
	}
	*a.shownBottomTab() = tab
	if !a.current().isPanelTab() {
		a.setBottomPanelHidden(false)
	}
}

// collapsedMainArea is the main area while the bottom panel is collapsed:
// the terminal over the panel's row of tabs.
func (a *App) collapsedMainArea() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() { a.terminalArea() })
		a.panelTabRow(a.bottomTabs(), &a.bottomTab, true)
	})
}

// panelTabRow is the bottom panel's row of tabs, on the tab *tab, with
// its buttons at the right end: over the panel's page, or, collapsed,
// alone under the terminal, where it shows no tab as chosen and a click
// on one opens the panel on it. Under the terminal it has the button
// that collapses and opens the panel, and the context menu
// (bottomPanelMenu); a panel row's has neither.
func (a *App) panelTabRow(tabs []bottomTab, tab *int, collapsed bool) {
	underTerminal := !a.current().isPanelTab()
	attrs := []style.Attr{style.Padding(0, 6, 0, 6), style.Align(style.Center), style.BorderColor(colors.line)}
	if collapsed {
		attrs = append(attrs, style.BorderWidth(1, 0, 0, 0))
	} else {
		attrs = append(attrs, style.BorderWidth(0, 0, 1, 0))
	}
	row := ui.Row().Style(attrs...)
	if underTerminal {
		row.ContextMenu(a.bottomPanelMenu)
	}
	row.Children(func() {
		labels := make([]string, len(tabs))
		for i, t := range tabs {
			labels[i] = t.label
		}
		// The tabs scroll sideways where they do not fit, as in the
		// right column, so that the buttons stay in view; the wheel
		// scrolls them too (tabsWheel).
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0)).Scrollbars(false).
			TrackScroll(a.panelTabsState()).OnScroll(a.tabsWheel).Children(func() {
			if collapsed {
				a.collapsedTabs(labels, tab)
			} else {
				a.tabsLine(tab, labels)
			}
		})
		if underTerminal {
			a.bottomPanelButton()
		}
		a.panelCornerButton(*tab)
	})
}

// collapsedTabs are the tabs of the collapsed bottom panel: ui.Tabs's
// look with none chosen, as no page shows, and a click on one, the tab
// of *tab's included, which ui.Tabs would not report, opens the panel on
// it.
func (a *App) collapsedTabs(labels []string, tab *int) {
	c := ui.Current()
	t := c.Theme()
	sig := ui.NewSignal(*tab)
	ui.Watch(sig.Get, func(n int, _ int) {
		if n != *tab {
			*tab = n
			a.setBottomPanelHidden(false)
			touch()
		}
	})
	tabs := ui.TabsBase(sig)
	tabs.List.Style(style.Gap(t.Space(1))).Children(func() {
		for _, label := range labels {
			el := tabs.Tab().Style(style.Padding(t.Space(2), t.Space(3)), style.TextColor(style.Palette.TextMuted), style.Hover(style.TextColor(style.Palette.Text))).FocusRing(false)
			el.Children(func() { ui.Text(label).Style(style.SingleLine(true)) })
		}
	})
}

// tabsLine is the row of tabs over the panel's page, on the tab *tab.
func (a *App) tabsLine(tab *int, labels []string) {
	sig := ui.NewSignal(*tab)
	ui.Watch(sig.Get, func(n int, _ int) {
		if n != *tab {
			*tab = n
			touch()
		}
	})
	ui.Tabs(sig, labels...)
}

// panelTabsStates keeps the scroll state of each window's panel tabs in
// MyGo 1.0's ScrollState.
var panelTabsStates = map[*App]*ui.ScrollState{}

// panelTabsState is the scroll state of the bottom panel's tabs.
func (a *App) panelTabsState() *ui.ScrollState {
	st := panelTabsStates[a]
	if st == nil {
		st = ui.NewScrollState()
		panelTabsStates[a] = st
	}
	return st
}

// bottomPanelButton is the button that collapses the bottom panel, a
// chevron down, or opens it, a chevron up; alone on the right, where it
// hides beside the terminal, the chevrons point right and left.
func (a *App) bottomPanelButton() {
	hide, show := "chevron-down", "chevron-up"
	if a.panelOnRight() && !a.monitorOnRight() {
		hide, show = "chevron-right", "chevron-left"
	}
	icon, label := hide, locales.HidePanel()
	if a.bottomHidden {
		icon, label = show, locales.ShowPanel()
	}
	widgets.IconButton(icon, label).OnClick(func() {
		defer touch()

		a.toggleBottomPanel()
	})
}

// bottomPanelMenu is the context menu of the bottom panel's row of tabs
// under the terminal: where the panel goes, and whether it shows.
func (a *App) bottomPanelMenu(m *ui.Menu) {
	label := locales.HidePanel()
	if a.bottomHidden {
		label = locales.ShowPanel()
	}
	m.Item(label).OnClick(func() {
		defer touch()

		a.toggleBottomPanel()
	})
	m.Separator()
	m.Item(a.movePanelLabel()).OnClick(func() {
		defer touch()

		a.setPanelOnRight(!a.panelOnRight())
	})
}

// tabsWheel has the vertical wheel, or a vertical swipe of a touchpad,
// over the panel's tabs scroll them sideways while they do not fit: down
// toward the last tab. Sideways scrolling, and any while they fit, goes on
// to the container as it would without it.
func (a *App) tabsWheel(ev ui.ScrollEvent) bool {
	s := a.panelTabsState()
	if ev.DX != 0 || ev.DY == 0 || s.MaxX() <= 0 || ev.Mods&ui.Ctrl != 0 {
		return false
	}
	s.ScrollTo(min(max(s.X()+ev.DY, 0), s.MaxX()), 0)
	return true
}
