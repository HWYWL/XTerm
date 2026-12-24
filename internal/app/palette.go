package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The app has a light and a dark look, and shows the one of the system's
// appearance, or the one the user chose in Options › General, which
// forces the app's appearance (options_appearance.go). Each window picks
// its look at the start of each frame (useTheme), from the appearance
// MyGo gives the frame.

// newTheme is MyGo's theme t made compact, with fonts that cover Chinese,
// in the glass look the app shows: a deep blue night, and a soft blue-white
// day, of translucent surfaces, hairline strokes and a cyan accent.
func newTheme(t *ui.Theme) *ui.Theme {
	t.Spacing = 3
	t.FontSize = 13
	t.Font = "Microsoft YaHei UI, PingFang SC, Noto Sans CJK SC, WenQuanYi Zen Hei, system-ui"
	t.Radius = 10
	if t.Dark {
		t.Background = s.Hex("#070a13")
		t.Surface = s.RGBA(255, 255, 255, 0.055)
		t.SurfaceHover = s.RGBA(255, 255, 255, 0.085)
		t.SurfacePressed = s.RGBA(255, 255, 255, 0.115)
		t.Border = s.RGBA(255, 255, 255, 0.115)
		t.Text = s.Hex("#e9eefb")
		t.TextMuted = s.RGBA(233, 238, 251, 0.64)
		t.Accent = s.Hex("#63c8ff")
		t.AccentHover = s.Hex("#86d6ff")
		t.AccentPressed = s.Hex("#3aa9e0")
		t.AccentText = s.Hex("#04202e")
		t.Danger = s.Hex("#ff6b6b")
		t.Warning = s.Hex("#ffc861")
		t.Success = s.Hex("#3ddc97")
		t.Selection = s.RGBA(99, 200, 255, 0.30)
		t.Focus = s.Hex("#63c8ff")
		t.Inverse = s.Hex("#101422")
		t.InverseText = s.Hex("#e9eefb")
		t.Scrollbar = s.RGBA(255, 255, 255, 0.18)
		return t
	}
	t.Background = s.Hex("#eef2fa")
	t.Surface = s.RGBA(255, 255, 255, 0.62)
	t.SurfaceHover = s.RGBA(255, 255, 255, 0.78)
	t.SurfacePressed = s.RGBA(255, 255, 255, 0.90)
	t.Border = s.RGBA(13, 23, 40, 0.10)
	t.Text = s.Hex("#0d1728")
	t.TextMuted = s.RGBA(13, 23, 40, 0.64)
	t.Accent = s.Hex("#0a7cff")
	t.AccentHover = s.Hex("#2b8dff")
	t.AccentPressed = s.Hex("#0060d0")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#e0453f")
	t.Warning = s.Hex("#b8790a")
	t.Success = s.Hex("#12a878")
	t.Selection = s.RGBA(10, 124, 255, 0.22)
	t.Focus = s.Hex("#0a7cff")
	t.Inverse = s.Hex("#0d1728")
	t.InverseText = s.Hex("#ffffff")
	t.Scrollbar = s.RGBA(13, 23, 40, 0.22)
	return t
}

// The app's two themes, made once: the light one and the dark one.
var (
	lightTheme = newTheme(ui.LightTheme())
	darkTheme  = newTheme(ui.DarkTheme())
)

// theme and colors are the theme and the palette of the window being
// built. useTheme sets them at the start of each window's frame; every
// window builds on the UI thread, one at a time, and all show the same
// appearance.
var (
	theme  = lightTheme
	colors = &lightColors
)

// useTheme gives the frame c builds the app's theme for its appearance,
// and makes it, with its palette, theme and colors.
func useTheme() {
	c := ui.Current()
	c.SetThemes(lightTheme, darkTheme)
	theme, colors = lightTheme, &lightColors
	if c.Theme().Dark {
		theme, colors = darkTheme, &darkColors
	}
}

// palette is the app's colors besides its theme's, for one appearance.
type palette struct {
	// sidebar is the gray of the side panel, as FinalShell's, and of the
	// bars around the file editor's text.
	sidebar s.Color
	// line divides parts of a window: under tab strips and toolbars,
	// between toolbar groups, around the file editor's text.
	line s.Color
	// rowLine is the fainter line between the rows of a list.
	rowLine s.Color
	// frame outlines the side panel's tables and divides its halves.
	frame s.Color
	// procHeadText is the process table's header's text: the tables keep
	// no background, only their border.
	procHeadText s.Color
	// cpu, mem and swap fill the side panel's usage bars, with the
	// theme's text over them. cpuRing, memRing and diskRing stroke the
	// monitor's ring gauges, which need a color that reads on its own.
	cpu, mem, swap, disk       s.Color
	cpuRing, memRing, diskRing s.Color
	// tx and rx are the upload and download speeds.
	tx, rx s.Color
	// tableHead is the header row of the start page's table; note is the
	// box of details in a dialog.
	tableHead, note s.Color
	// dangerBanner and warningBanner fill the file editor's notes above
	// the text.
	dangerBanner, warningBanner s.Color
	// problemText and warningText are the shortcuts page's notes on a
	// key: one that cannot be used, and a conflict.
	problemText, warningText s.Color
	// activeLine is the line with the caret in the file editor, and
	// lineNumber its line numbers.
	activeLine, lineNumber s.Color
}

var lightColors = palette{
	sidebar:       s.RGBA(255, 255, 255, 0.55),
	line:          s.RGBA(13, 23, 40, 0.07),
	rowLine:       s.RGBA(13, 23, 40, 0.04),
	frame:         s.RGBA(13, 23, 40, 0.10),
	procHeadText:  s.Hex("#0d1728"),
	cpu:           s.Hex("#2F6BFF").Alpha(0.38),
	mem:           s.Hex("#8250DF").Alpha(0.34),
	swap:          s.Hex("#93A3B8").Alpha(0.45),
	cpuRing:       s.Hex("#2F6BFF"),
	memRing:       s.Hex("#8250DF"),
	diskRing:      s.Hex("#128A3E"),
	disk:          s.Hex("#128A3E").Alpha(0.34),
	tx:            s.Hex("#c2580a"),
	rx:            s.Hex("#0b8256"),
	tableHead:     s.RGBA(255, 255, 255, 0.60),
	note:          s.RGBA(13, 23, 40, 0.05),
	dangerBanner:  s.RGBA(224, 69, 63, 0.10),
	warningBanner: s.RGBA(184, 121, 10, 0.12),
	problemText:   s.Hex("#b3261e"),
	warningText:   s.Hex("#8a5f00"),
	activeLine:    s.RGBA(10, 124, 255, 0.07),
	lineNumber:    s.RGBA(13, 23, 40, 0.40),
}

// darkColors are lightColors for the dark theme's background (#18181b):
// the panels a little lighter than it, the tables in them darker, and
// the fills under text deep enough for the theme's light text.
var darkColors = palette{
	sidebar:       s.RGBA(255, 255, 255, 0.020),
	line:          s.RGBA(255, 255, 255, 0.060),
	rowLine:       s.RGBA(255, 255, 255, 0.035),
	frame:         s.RGBA(255, 255, 255, 0.115),
	procHeadText:  s.Hex("#e9eefb"),
	cpu:           s.Hex("#2F6BFF").Alpha(0.60),
	mem:           s.Hex("#8250DF").Alpha(0.60),
	swap:          s.Hex("#93A3B8").Alpha(0.60),
	cpuRing:       s.Hex("#2F6BFF"),
	memRing:       s.Hex("#8250DF"),
	diskRing:      s.Hex("#128A3E"),
	disk:          s.Hex("#128A3E").Alpha(0.60),
	tx:            s.Hex("#ffb37a"),
	rx:            s.Hex("#7ee0c0"),
	tableHead:     s.RGBA(255, 255, 255, 0.045),
	note:          s.RGBA(255, 255, 255, 0.055),
	dangerBanner:  s.RGBA(255, 107, 107, 0.13),
	warningBanner: s.RGBA(255, 200, 97, 0.13),
	problemText:   s.Hex("#ff8a8a"),
	warningText:   s.Hex("#ffcb6b"),
	activeLine:    s.RGBA(255, 255, 255, 0.045),
	lineNumber:    s.RGBA(233, 238, 251, 0.38),
}

// Colors that read on both backgrounds.
var (
	// folderColor is the app's own folder icon.
	folderColor = s.Hex("#eab308")
	// The side panel's charts: upload, download and latency.
	txChart, rxChart, latencyChart = s.Hex("#fb923c"), s.Hex("#60a5fa"), s.Hex("#4ade80")
)

// codeThemes are the file editor's colors on each theme: the editor's
// own, with the app's accent, and the line with the caret faint.
var codeThemes = [2]*editor.Theme{newCodeTheme(lightTheme, &lightColors), newCodeTheme(darkTheme, &darkColors)}

func newCodeTheme(t *ui.Theme, p *palette) *editor.Theme {
	th := editor.DefaultTheme(t)
	th.ActiveLine = p.activeLine
	th.LineNumber = p.lineNumber
	sel := float32(0.18)
	if t.Dark {
		sel = 0.35
	}
	th.Selection = t.Accent.Alpha(sel)
	th.InactiveSelection = t.Accent.Alpha(sel * 0.55)
	return th
}

// codeTheme is the file editor's colors in the window being built.
func codeTheme() *editor.Theme {
	if theme.Dark {
		return codeThemes[1]
	}
	return codeThemes[0]
}
