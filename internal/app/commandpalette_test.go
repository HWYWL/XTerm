package app

import (
	"testing"

	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

func TestCommandPaletteOpensSettings(t *testing.T) {
	a, p := testApp(t)
	tt := ui.NewTester(a.View, float32(winW), float32(winH))
	p.tt = tt
	frame(tt)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyP)
	frame(tt)
	if !a.cmd.open || !tt.HasText(locales.CommandPalette()) {
		t.Fatalf("the palette did not open; texts %q", tt.Texts())
	}
	a.cmd.query = "font"
	frame(tt)
	saveShot(t, tt, "command-palette-en.png")
	if err := tt.Click(locales.OptionsFont()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	frame(tt)
	if a.cmd.open || !a.windowOpen(WindowOptions) || a.optionsNav.Page != pageFont {
		t.Fatalf("palette %v, options %v, page %q", a.cmd.open, a.windowOpen(WindowOptions), a.optionsNav.Page)
	}
}

func TestCtrlFOpensTerminalFind(t *testing.T) {
	a, _, tt, _, _ := panelApp(t)
	a.setLeftPage(leftSessions)
	frame(tt)
	tt.Key(ui.Ctrl, ui.KeyF)
	frame(tt)
	if p := a.current().pane(); p == nil || !p.find.open {
		t.Fatal("Ctrl+F did not open the terminal find bar")
	}
}
