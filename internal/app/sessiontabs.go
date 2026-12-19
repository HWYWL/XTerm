package app

import (
	"slices"

	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sessionTabBarHeight is the height of the row of session tabs above the
// terminal, in DIPs.
const sessionTabBarHeight = 30

// sessionTabMaxWidth is how wide a session tab grows at most before its
// name is cut with an ellipsis, in DIPs.
const sessionTabMaxWidth = 180

// sessionTabs is the row of session tabs above the terminal, as
// FinalShell's: a tab for each session, the selected one raised, with a
// button that closes it, and, after the last tab, a + that opens a tab
// for the same connection as the tab before it. With no session at all
// there is no +: the panel's header has one.
//
// The row is the same list as the left panel's vertical one (sidebar.go):
// both select a.sessions[a.active], so choosing a session either way shows
// it, and a tab closed here goes through closeSession. The tabs scroll
// sideways where they do not fit, the + with them, as the bottom panel's
// do, and the wheel over them scrolls them (sessionTabsWheel).
func (a *App) sessionTabs() {
	top, bottom := glassTone()
	// TODO(mygo 1.0): .Gradient(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(sessionTabBarHeight), style.Padding(0, 6, 0, 6), style.Gap(2), style.Align(style.Center), style.Radius(sessionTabRadius), style.BorderWidth(1), style.BorderColor(colors.frame), style.Overflow(style.Clip), ui.GradientFill(ui.LinearGradient{From: top, To: bottom, Angle: 180})).
		ContextMenu(a.sidebarMenu)
	// What the tabs change runs once the row is built: closing a tab in
	// the tab would leave the tabs after it to build with fewer sessions
	// than the row was given.
	var closing *Session
	var after func()
	bar.Children(func() {
		// The button that hides the left side, and shows it again.
		a.sidebarButton()
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		scrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0)).Scrollbars(false).
			TrackScroll(&a.tabsScroll).HandleInput(a.sessionTabsWheel).Children(func() {
			ui.Row().Style(style.Gap(4), style.NoShrink(true), style.Align(style.Center)).Children(func() {
				for i, s := range a.sessions {
					if a.sessionTab(i, s, &after) {
						closing = s
					}
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if len(a.sessions) > 0 && widgets.IconButton("plus", locales.NewTabBeside()).Clicked() {
					a.newTabBeside()
				}
			})
		})
		// The plugin center, then the plugins pinned to the row, then the
		// options: the plugins not on the row have no icon but its entry
		// (plugins.go).
		headerButton("puzzle", locales.PluginsTitle()).OnClick(func() {
			defer touch()

			a.openPlugins()
		})
		for _, p := range a.plugins.pinned() {
			id := p.id
			headerButton(p.icon, p.name()).OnClick(func() {
				defer touch()

				a.openPlugin(id)
			})
		}
		// Light or dark: the icon says what the click gives, and the
		// choice is kept with the appearance setting.
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if a.dark {
			headerButton("sun", locales.AppearanceLight()).OnClick(func() {
				defer touch()

				a.toggleAppearance()
			})
		} else if headerButton("moon", locales.AppearanceDark()).Clicked() {
			a.toggleAppearance()
		}
		headerButton("settings", locales.Options()).OnClick(func() {
			defer touch()

			a.openOptions()
		})
	})
	if closing != nil {
		a.closeSession(closing)
	}
	if after != nil {
		after()
	}
}

// sessionTab is the tab of s, at index i of the sessions. It reports
// whether the user closed it, and sets after to what its context menu
// chose, which runs once the row is built.
func (a *App) sessionTab(i int, s *Session, after *func()) (closed bool) {
	active := i == a.active
	// Each tab in a pill of its own, its corners round as its height, so
	// that the tabs show their bounds apart.
	tab := ui.Row().Key(s.ID).Style(style.Gap(6), style.Padding(0, 8), style.Height(24), style.Radius(12), style.Align(style.Center), style.NoShrink(true), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(theme.Border)).Role(ui.RoleTab).Label(listLabel(s)).
		AccessSelected(active)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		tab.Background(theme.Background)
	case tab.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		tab.Background(theme.SurfaceHover)
	}
	// TODO(mygo 1.0): this handler changes a.active, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	tab.OnClick(func() {
		defer touch()

		a.active = i
		if a.leftPage() == leftNotes {
			a.setLeftPage(leftSessions)
		}
	})
	a.tabMenu(tab, s, &closed, after)
	tab.Children(func() {
		tabMark(s, active)
		name := ui.Text(listLabel(s)).Style(style.SingleLine(true), style.MaxWidth(sessionTabMaxWidth), style.Ellipsis("…"))
		if active {
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			name.Bold()
		}
		// As on the rows of the session list, the close button shows on
		// the selected tab and on the one hovered.
		closeBtn := widgets.IconButton("x", locales.CloseSession()).Style(style.Width(18), style.Height(18))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !active && !tab.Hovered() {
			// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(true) in the element's Style, given a signal or a function of the state
			closeBtn.Invisible()
		}
		// TODO(mygo 1.0): this handler changes closed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		closeBtn.OnClick(func() {
			defer touch()

			closed = true
		})
	})
	return closed
}

// tabMenu is the context menu of s's tab, as FinalShell's: duplicate the
// tab, connect it or every tab, disconnect it, close it, close the other
// tabs or all of them.
func (a *App) tabMenu(tab ui.Element, s *Session, closed *bool, after *func()) {
	tab.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.DuplicateTab()).Disabled(!canDuplicate(s)).OnClick(func() {
			defer touch()

			a.duplicateSession(s)
		})
		m.Separator()
		m.Item(locales.Connect()).Disabled(!canConnect(s)).OnClick(func() {
			defer touch()

			a.reconnect(s)
		})
		// TODO(mygo 1.0): this handler changes *after, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.ConnectAll()).Disabled(!a.anyTabToConnect()).OnClick(func() {
			defer touch()

			tabs := slices.Clone(a.sessions)
			*after = func() { a.connectTabs(tabs) }
		})
		m.Separator()
		m.Item(locales.Disconnect()).Disabled(s.status != statusConnected && s.status != statusConnecting).OnClick(func() {
			defer touch()

			a.disconnectSession(s)
		})
		m.Separator()
		// TODO(mygo 1.0): this handler changes *closed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.Close()).Danger().OnClick(func() {
			defer touch()

			*closed = true
		})
		m.Separator()
		m.Item(locales.CloseOtherTabs()).Disabled(s.isPanelTab() || len(a.sessions) < 2).OnClick(func() {
			defer touch()

			*after = func() { a.closeOtherTabs(s) }
		})
		m.Item(locales.CloseAllTabs()).OnClick(func() {
			defer touch()

			*after = func() { a.closeAllTabs() }
		})
	})
}

// tabMark is the icon or status dot at the left of a session tab: the
// program's icon of a local terminal, the app's window for a new tab, the
// tab's own icon for a panel row, and the status dot of a session.
func tabMark(s *Session, active bool) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case s.isPanelTab():
		icon := "app-window"
		if s.panelTab >= 0 && s.panelTab < len(panelTabIcons) {
			icon = panelTabIcons[s.panelTab]
		}
		ui.Icon(icons.Get(icon)).Style(style.FontSize(13), style.NoShrink(true), style.TextColor(theme.TextMuted))
	case s.isNewTab():
		ui.Box().Style(style.Width(8), style.Height(8), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			ui.Icon(icons.Get("app-window")).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
		})
	default:
		sessionMark(s, active)
	}
}

// newTabBeside opens a tab for the connection of the tab before the +:
// the last one, or the last one before it that has a connection, as
// FinalShell's + does. Without one, it opens an empty new tab.
func (a *App) newTabBeside() {
	for i := len(a.sessions) - 1; i >= 0; i-- {
		if s := a.sessions[i]; canDuplicate(s) {
			a.duplicateSession(s)
			return
		}
	}
	a.NewTab()
}

// canDuplicate reports whether a tab of s can be opened beside it: a
// session with a connection, of its own or local. A new tab, a panel row
// and no session at all cannot.
func canDuplicate(s *Session) bool {
	return s != nil && !s.isNewTab() && !s.isPanelTab()
}

// duplicateSession opens a tab for the connection of s, as "Duplicate
// session" and "Duplicate tab" do.
func (a *App) duplicateSession(s *Session) {
	if s.isLocal() {
		a.openLocal(nil)
		return
	}
	a.openSessionIn(nil, s.Host)
}

// canConnect reports whether the tab of s has a connection to open: a
// session with a host or a local program that is not connected, or
// connecting, already.
func canConnect(s *Session) bool {
	return canDuplicate(s) && s.status != statusConnected && s.status != statusConnecting
}

// anyTabToConnect reports whether some tab can be connected.
func (a *App) anyTabToConnect() bool {
	return slices.ContainsFunc(a.sessions, canConnect)
}

// connectTabs reconnects the sessions of tabs that can be connected, one
// after another, waiting for a password prompt's answer before the next,
// as connectEach does for the connections a folder holds.
func (a *App) connectTabs(tabs []*Session) {
	defer a.redraw()
	for len(tabs) > 0 {
		s := tabs[0]
		tabs = tabs[1:]
		if !canConnect(s) {
			continue
		}
		if s.isLocal() {
			a.reconnect(s)
			continue
		}
		again := func() { a.connectTabs(append([]*Session{s}, tabs...)) }
		if a.readChainSecrets(s.Host, again) {
			return
		}
		if need := a.missingSecret(s.Host); need != nil {
			rest := tabs
			a.askSecret(need, again)
			a.pwCancel = func() { a.connectTabs(rest) }
			return
		}
		a.reconnect(s)
	}
}

// disconnectSession ends the connection of s, as "Disconnect" in the
// session list does, and leaves the tab to reconnect.
func (a *App) disconnectSession(s *Session) {
	a.transfers.cancelSession(s)
	a.stopRecording(s, locales.RecordSessionEnded())
	if s.isLocal() {
		// The program ends with its terminal; the screen it showed is
		// kept for the run after (pane.keep).
		for _, p := range s.panes.panes() {
			p.keepHistory()
		}
		s.end()
	} else {
		// A server's terminal keeps the screen it shows, as the window of
		// a terminal app does: the connection is gone, not the output.
		s.disconnect()
		for _, p := range s.panes.panes() {
			p.sayEnd(locales.StatusDisconnected())
		}
	}
	s.status, s.err = statusClosed, nil
}

// closeOtherTabs closes every session but s, whose panel rows go with
// theirs, and keeps s selected.
func (a *App) closeOtherTabs(s *Session) {
	for _, o := range slices.Clone(a.sessions) {
		if o != s && !o.isPanelTab() {
			a.closeSession(o)
		}
	}
	if i := slices.Index(a.sessions, s); i >= 0 {
		a.active = i
	}
}

// closeAllTabs closes every session, which leaves the window on its start
// page, with no tab.
func (a *App) closeAllTabs() {
	for _, s := range slices.Clone(a.sessions) {
		if !s.isPanelTab() {
			a.closeSession(s)
		}
	}
}

// sessionTabsWheel has the vertical wheel, or a vertical swipe of a
// touchpad, over the session tabs scroll them sideways while they do not
// fit: down toward the last tab, as tabsWheel does for the bottom panel's.
func (a *App) sessionTabsWheel(ev ui.InputEvent) bool {
	s := &a.tabsScroll
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind != ui.InputScroll || ev.DX != 0 || ev.DY == 0 || s.MaxX <= 0 || ev.Mods&ui.Ctrl != 0 {
		return false
	}
	s.X = min(max(s.X+ev.DY, 0), s.MaxX)
	return true
}
