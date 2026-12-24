package app

import (
	"runtime"
	"strings"

	"finallyshell/locales"

	"github.com/egoist/mygo/style"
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
func (a *App) commandPaletteShortcut() {
	mods := ui.Ctrl | ui.Shift
	if runtime.GOOS == "darwin" {
		mods = ui.Super | ui.Shift
	}
	ui.Shortcut(mods, ui.KeyP, func() {
		defer touch()
		a.cmd.open = !a.cmd.open
		a.cmd.query = ""
	})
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
func (a *App) commandPaletteView() {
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
	ui.Row().Key("command-palette").Style(style.Position(style.Absolute), style.Top(54), style.Left(0), style.Right(0), style.Justify(style.Center), style.ZIndex(100)).
		Children(func() {
			ui.Column().Style(style.Width(560), style.MaxWidth(style.Percent(92)), style.Padding(10), style.Gap(8), style.Radius(10), style.Background(theme.Background), style.BorderWidth(1), style.BorderColor(theme.Border), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)})).
				Children(func() {
					field := textInput(&a.cmd.query).Placeholder(locales.CommandSearch())
					field.OnSubmit(func() {
						defer touch()

						if len(shown) > 0 {
							a.cmd.open = false
							shown[0].run()
						}
					})
					field.Label(locales.CommandPalette())
					autoFocusOnce(field)
					if len(shown) == 0 {
						ui.Text(locales.CommandNoMatch()).Style(style.FontSize(12), style.TextColor(theme.TextMuted), style.Padding(8, 4))
						return
					}
					for i, action := range shown {
						if i >= 8 {
							break
						}
						row := ui.Row().Style(style.Height(28), style.Padding(0, 8), style.Radius(6), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(theme.SurfaceHover))).Role(ui.RoleButton).Label(action.label)
						row.Children(func() {
							ui.Text(action.label).Style(style.FontSize(12), style.SingleLine(true))
						})
						row.OnClick(func() {
							defer touch()

							a.cmd.open = false
							action.run()
						})
					}
				})
		})
}
