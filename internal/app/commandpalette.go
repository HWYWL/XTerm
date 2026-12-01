package app

import (
	"runtime"
	"strings"

	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// commandPalette is the quick launcher: the actions and options pages,
// filtered as the query is typed.
type commandPalette struct {
	open  bool
	query string
}

type commandAction struct {
	label string
	run   func()
}

// commandPaletteShortcut opens it: Cmd+Shift+P on macOS, Ctrl+Shift+P
// elsewhere, as editors do.
func commandPaletteShortcut(c *ui.Context) bool {
	if runtime.GOOS == "darwin" {
		return c.Shortcut(ui.Super|ui.Shift, ui.KeyP)
	}
	return c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyP)
}

// commandActions are what the palette offers: a few actions, then every
// options page.
func (a *App) commandActions() []commandAction {
	actions := []commandAction{
		{locales.NewConnection(), a.newConnection},
		{locales.AppearanceDark() + " / " + locales.AppearanceLight(), a.toggleAppearance},
		{a.moveMonitorLabel(), func() { a.setMonitorOnRight(!a.monitorOnRight()) }},
		{a.movePanelLabel(), func() { a.setPanelOnRight(!a.panelOnRight()) }},
	}
	if s := a.current(); s != nil && !s.isNewTab() {
		actions = append(actions,
			commandAction{locales.Reconnect(), func() { a.reconnect(s) }},
			commandAction{locales.Disconnect(), func() { a.disconnectSession(s) }},
		)
	}
	for _, p := range optionPages {
		if p.view == nil {
			continue
		}
		page := p
		actions = append(actions, commandAction{
			label: page.title(),
			run: func() {
				a.openOptions()
				a.optionsNav.Page = page.id
			},
		})
	}
	return actions
}

// commandPalette draws the launcher over the window while it is open.
func (a *App) commandPaletteView(c *ui.Context) {
	if !a.cmd.open {
		return
	}
	actions := a.commandActions()
	query := strings.ToLower(strings.TrimSpace(a.cmd.query))
	var shown []commandAction
	for _, action := range actions {
		if query == "" || strings.Contains(strings.ToLower(action.label), query) {
			shown = append(shown, action)
		}
	}
	ui.Row(c).Key("command-palette").Absolute().Top(54).Left(0).Right(0).Justify(ui.Center).ZIndex(100).
		Children(func() {
			ui.Column(c).Width(560).MaxWidthPercent(92).Padding(10).Gap(8).Radius(10).
				Background(theme.Background).Border(1, theme.Border).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.28)).
				Children(func() {
					field := ui.TextInput(c, &a.cmd.query).Label(locales.CommandPalette()).Placeholder(locales.CommandSearch()).AutoFocus()
					if field.Submitted() {
						if len(shown) > 0 {
							a.cmd.open = false
							shown[0].run()
						}
					}
					if len(shown) == 0 {
						ui.Text(c, locales.CommandNoMatch()).FontSize(12).TextColor(theme.TextMuted).Padding(8, 4)
						return
					}
					for i, action := range shown {
						if i >= 8 {
							break
						}
						row := ui.Row(c).Height(28).Padding(0, 8).Radius(6).Gap(8).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(action.label)
						if row.Hovered() {
							row.Background(theme.SurfaceHover)
						}
						row.Children(func() {
							ui.Text(c, action.label).FontSize(12).SingleLine()
						})
						if row.Clicked() {
							a.cmd.open = false
							action.run()
						}
					}
				})
		})
}
