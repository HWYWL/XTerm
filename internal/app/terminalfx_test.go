package app

import (
	"testing"

	"finallyshell/locales"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/shader"
)

func TestTerminalFXCompiles(t *testing.T) {
	if _, err := shader.Compile(terminalFXSource); err != nil {
		t.Fatal(err)
	}
}

// The two effects draw the terminal through the layer shader, and the
// switches turn them off and on.
func TestTerminalEffects(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "term", "term.example")
	done := make(chan struct{})
	term, err := terminal.New(terminal.Options{Conn: idleConn{done}, Font: a.termFont, Theme: a.termTheme, DarkTheme: a.termThemeDark})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close(); close(done) })
	s.setTerm(term)
	term.Feed([]byte("INFO service started\n\x1b[31mERROR request failed\x1b[0m\nWARN retrying\n"))
	a.active = len(a.sessions) - 1
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	saveShot(t, tt, "terminal-effects-off-en.png")

	a.settings.TermCRT, a.settings.TermGlow = true, true
	tt.Frame()
	saveShot(t, tt, "terminal-effects-on-en.png")
	if terminalEffect(false, false, 0.5) != nil {
		t.Error("an effect with both switches off")
	}
	if terminalEffect(true, false, 0.5) == nil || terminalEffect(false, true, 0.5) == nil {
		t.Error("a switched-on effect did not compile")
	}
}

// The Text highlighting page keeps its rules but cannot turn them on:
// MyGo's terminal has no per-cell color yet, and the page says why.
func TestHighlightPageUnavailable(t *testing.T) {
	a, p := testApp(t)
	a.optionsNav.Page = pageHighlight
	a.openOptions()
	tt := p.show(t, WindowOptions)
	tt.Frame()
	if !tt.HasText(locales.HighlightUnavailable()) {
		t.Errorf("no reason; texts %q", tt.Texts())
	}
	for _, r := range a.highlight {
		if r.Enabled {
			t.Errorf("rule %q is on", r.ID)
		}
	}
	saveShot(t, tt, "options-highlight-unavailable-en.png")
}
