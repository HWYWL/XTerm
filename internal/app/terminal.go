package app

import (
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// terminalArea shows the active session's terminal, its panes, or what
// keeps it from showing.
func (a *App) terminalArea(c *ui.Context) {
	s := a.current()
	if s == nil || s.isNewTab() {
		a.startPage(c, s)
		return
	}
	colors := a.termColors()
	termText := colors.Foreground
	// The night glass shows the window's background through the terminal, as
	// through the panes around it: its theme's background, a little
	// transparent. In the day the terminal keeps its own dark ground, which
	// the light of the panes would only wash out.
	bg := colors.Background
	if theme.Dark {
		bg.A = 176
	}
	area := card(c, bg, func() {
		if s.status != statusConnected {
			a.statusBanner(c, s)
		}
		if s.isDesktop() {
			a.desktopView(c, s)
			return
		}
		if s.term() != nil {
			a.paneArea(c, s)
			if s.isRaw() {
				a.rawBar(c, s)
			}
			if a.commandBarOn() && !s.isRedis() && !s.isRaw() {
				a.commandBar(c, s)
			}
			return
		}
		connecting := s.status == statusConnecting
		msg := ui.Column(c.Key(connecting)).Grow(1).Center().Gap(12)
		if !connecting {
			// For the key that connects again.
			msg.Focusable().FocusRing(false).AutoFocus()
		}
		msg.Children(func() {
			if s.status == statusConnecting {
				ui.Spinner(c).TextColor(termText).FontSize(22)
				ui.Text(c, locales.ConnectingTo(s.target())).TextColor(termText)
			} else {
				ui.Text(c, s.statusText()).TextColor(termText).FontSize(15)
			}
		})
		if a.commandBarOn() && !s.isRedis() && !s.isRaw() {
			a.commandBar(c, s) // disabled, until the shell is there
		}
	})
	area.Key(s.ID)
	a.reconnectShortcut(area, s)
}

// statusBanner is the bar over the terminal of a session that is not
// connected, with what went wrong and a button to connect again.
func (a *App) statusBanner(c *ui.Context, s *Session) {
	if s.status == statusConnecting && s.term() == nil {
		return
	}
	bg := ui.Hex("#7f1d1d")
	if s.status == statusConnecting {
		bg = ui.Hex("#713f12")
	}
	ui.Column(c).Background(bg).Children(func() {
		ui.Row(c).Padding(6, 10).Gap(10).Children(func() {
			msg := s.statusText()
			if s.err != nil {
				msg = describeError(s.err)
			}
			ui.Text(c, msg).TextColor(ui.Hex("#fef2f2")).Grow(1).MinWidth(0)
			if s.status != statusConnecting && isAgentError(s.err) && ui.Button(c, locales.AgentSettings()).Clicked() {
				a.openAgentSettings()
			}
			if s.status != statusConnecting && ui.Button(c, locales.Reconnect()).Clicked() {
				a.reconnect(s)
			}
			if s.status != statusConnecting && s.isDesktop() && ui.Button(c, locales.EditConnection()).Clicked() {
				a.editConnection(s.Host)
			}
		})
		// A device on a cable has no ADB server yet: platform-tools is a
		// download away, and the bar says how it is coming.
		if s.adbNeedsTools() {
			ui.Row(c).Padding(0, 10, 6, 10).Children(func() {
				a.adbToolsRow(c)
			})
		}
	})
}
