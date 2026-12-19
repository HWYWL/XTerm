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
func commandPaletteShortcut() bool {
	c := ui.Current()
	if runtime.GOOS == "darwin" {
		// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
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
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.cmd.query in a *ui.Signal and pass it
					field := textInput(&a.cmd.query).Placeholder(locales.CommandSearch()).Label(locales.CommandPalette()).AutoFocus()
					// TODO(mygo 1.0): this handler changes a.cmd.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					field.OnSubmit(func() {
						defer touch()

						if len(shown) > 0 {
							a.cmd.open = false
							shown[0].run()
						}
					})
					if len(shown) == 0 {
						ui.Text(locales.CommandNoMatch()).Style(style.FontSize(12), style.TextColor(theme.TextMuted), style.Padding(8, 4))
						return
					}
					for i, action := range shown {
						if i >= 8 {
							break
						}
						row := ui.Row().Style(style.Height(28), style.Padding(0, 8), style.Radius(6), style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Label(action.label)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if row.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(theme.SurfaceHover)
						}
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
