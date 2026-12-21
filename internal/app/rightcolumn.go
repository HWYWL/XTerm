package app

import (
	"finallyshell/internal/config"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The right column is a column on the terminal's right, full height,
// that holds the bottom panel when it is moved there (bottomPanelSide
// "right"), the server monitor when it is (monitorSide "right"), or
// both: the monitor on top, the panel below, divided at
// rightMonitorPercent. Its width, rightPanelWidth, is kept from the
// window's right edge: a wider window gives the room to the terminal.
//
// Hidden on the right (panelhide.go), the panel goes away. Alone in the
// column, it takes the column with it, and a thin strip at the
// terminal's right edge keeps the button that shows it; under the
// monitor, it collapses to its row of tabs at the column's bottom, as
// under the terminal, and the monitor takes the height.
//
// With the monitor on the right, the session panel fills the left
// column. A panel row's panel has the monitor beside it, still
// following the current session; full screen shows neither.

// defaultRightWidth is the right column's width, in DIPs, when none is
// saved, and where a double click on its divider puts it back.
const defaultRightWidth = 460

// rightLimits keep the right column wide enough for the panes inside
// the panel to keep their own least sizes, the widest being the Processes
// details' fields beside the environment (procFieldsLimits, 200 DIPs
// each, and the divider), and the terminal a few words of a line.
var rightLimits = splitLimits{first: 410, second: 320}

// rightMonitorLimits keep the monitor its IP line above the panel, and
// the panel its tabs, path bar and a row of the table.
var rightMonitorLimits = splitLimits{first: 60, second: 120, vertical: true, percent: true}

// panelOnRight reports whether the bottom panel is in the right column.
func (a *App) panelOnRight() bool { return a.bottomSide == config.PanelRight }

// setPanelOnRight moves the bottom panel to the right column, or back
// under the terminal, and saves the choice. Whether it is hidden stays as
// it was.
func (a *App) setPanelOnRight(right bool) {
	side := ""
	if right {
		side = config.PanelRight
	}
	if a.bottomSide == side {
		return
	}
	a.bottomSide = side
	if right && a.rightWidth < rightLimits.first {
		a.rightWidth = defaultRightWidth
	}
	a.saveLayout()
}

// withRightColumn lays out main, the terminal, with the right column on
// its right holding top and bottom, either of which may be nil: with
// both, top is above bottom, divided at rightMonitorPct; with one, it
// fills the column; with neither, main takes the whole width.
func (a *App) withRightColumn(main, top, bottom func()) {
	if top == nil && bottom == nil {
		main()
		return
	}
	column := func() { a.rightColumn(top, bottom) }
	// A monitor alone in the right column is the same width as the left
	// column, and shares its divider width: moving it from one side to the
	// other changes where the panel is, not how much room it takes.
	width, reset, limits := &a.rightWidth, float32(defaultRightWidth), rightLimits
	if top != nil && bottom == nil && a.monitorOnRight() && !a.panelOnRight() {
		width, reset, limits = &a.sideWidth, defaultSideWidth, sidebarLimits
	}
	a.endSplit(width, reset, limits, main, column).Style(s.Width(s.Fill), s.Height(s.Fill))
}

// rightColumn is the right column's content: top over bottom, or the one
// of them that is there.
func (a *App) rightColumn(top, bottom func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case top != nil && bottom != nil:
			// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep a.rightMonitorPct in a *ui.Signal and pass it
			// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
			split := splitPanes(&a.rightMonitorPct, true, true, top, bottom).Reset(defaultRightMonitorPct)
			split.Style(s.Width(s.Fill), s.Height(s.Fill))
			a.splitMoved(split, &a.rightMonitorPct, rightMonitorLimits)
		case top != nil:
			top()
		default:
			bottom()
		}
	})
}

// hiddenPanelStrip is the thin strip at the terminal's right edge while
// the panel on the right is hidden: the button that shows it, and the
// panel's context menu.
func (a *App) hiddenPanelStrip() {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .PaddingY(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Height(s.Fill), s.NoShrink(true), s.Padding(t.Space(1), 2, t.Space(1), 2), s.Align(s.Center), s.Background(theme.Background), s.BorderColor(colors.line), s.BorderWidth(0, 0, 0, 1)).
		ContextMenu(a.bottomPanelMenu).Children(func() {
		a.bottomPanelButton()
	})
}

// hiddenRightMainArea is the main area while the panel on the right is
// hidden: the terminal, and the strip on its right.
func (a *App) hiddenRightMainArea() {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(theme.Background)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() { a.terminalArea() })
		a.hiddenPanelStrip()
	})
}

// monitorOnRight reports whether the server monitor is in the right
// column.
func (a *App) monitorOnRight() bool { return a.monitorSide == config.PanelRight }

// setMonitorOnRight moves the server monitor to the right column, or
// back to the left column, and saves the choice. Its page leaves the left
// column's tabs while it is in the right one.
func (a *App) setMonitorOnRight(right bool) {
	side := ""
	if right {
		side = config.PanelRight
	}
	if a.monitorSide == side {
		return
	}
	a.monitorSide = side
	if right && !a.panelOnRight() {
		a.rightWidth = a.sideWidth
	}
	if right {
		// The monitor is no longer on the left, so its page gives way to
		// the connections, the page that finds a host to open.
		a.setLeftPage(leftConnections)
	} else {
		// Back on the left, the monitor shows its own page.
		a.setLeftPage(leftSystem)
	}
	a.saveLayout()
}

// rightMonitor is the monitor in the right column, on the left column's
// color, as it is there.
func (a *App) rightMonitor() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(colors.sidebar)).Children(func() { a.monitorPanel() })
}

// monitorOverTabs is the right column with the monitor and the hidden
// panel: the monitor over the panel's row of tabs.
func (a *App) monitorOverTabs() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() { a.rightMonitor() })
		a.panelTabRow(a.bottomTabs(), &a.bottomTab, true)
	})
}

// moveMonitorLabel is the monitor's context menu's item that moves it to
// the other side.
func (a *App) moveMonitorLabel() string {
	if a.monitorOnRight() {
		return locales.MoveMonitorLeft()
	}
	return locales.MoveMonitorRight()
}

// movePanelLabel is the context menu's item that moves the panel to the
// other side.
func (a *App) movePanelLabel() string {
	if a.panelOnRight() {
		return locales.MovePanelBottom()
	}
	return locales.MovePanelRight()
}
