package app

import (
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fontWeights are the weights the Font page offers, with their names.
var fontWeights = []struct {
	weight int
	name   func() string
}{
	{300, locales.FontWeightLight},
	{400, locales.FontWeightRegular},
	{500, locales.FontWeightMedium},
	{600, locales.FontWeightSemibold},
	{700, locales.FontWeightBold},
}

// fontPage is the Font page: the terminal's font family, size, line
// height, weight and ligatures, over a preview.
func (a *App) fontPage() {
	s := a.settings
	ui.Form(func() {
		ui.Field(locales.FontFamily(), func() {
			family := s.TermFontFamily
			sig := ui.NewSignal(family)
			in := ui.Autocomplete(sig, a.monoFamilies()).Placeholder(locales.FontFamilyPlaceholder())
			in.OnTextKey(func(k ui.TextKey) bool {
				return k.Key == ui.KeyEscape && k.Mods == 0
			})
			in.Style(style.Width(300))
			in.OnChange(func() {
				defer touch()
				a.changeTerminalSettings(func() { a.settings.TermFontFamily = strings.TrimSpace(sig.Peek()) })
			})
		}).Description(locales.FontFamilyHint())
		ui.Field(locales.FontSize(), func() {
			size := float64(a.termFont.Size)
			ni := numberInput(&size, 6, 48, 0.5).Style(style.Width(120))
			ni.OnChange(func() {
				defer touch()
				a.changeTerminalSettings(func() { a.settings.TermFontSize = orZero(float32(size), config.DefaultTermFontSize) })
			})
		})
		ui.Field(locales.FontLineHeight(), func() {
			lh := float64(orDefault(s.TermLineHeight, 1))
			ni := numberInput(&lh, 0.8, 2, 0.05).Style(style.Width(120))
			ni.OnChange(func() {
				defer touch()
				a.changeTerminalSettings(func() { a.settings.TermLineHeight = orZero(float32(lh), 1) })
			})
		}).Description(locales.FontLineHeightHint())
		ui.Field(locales.FontWeight(), func() {
			names := make([]string, len(fontWeights))
			chosen := locales.FontWeightRegular()
			for i, w := range fontWeights {
				names[i] = w.name()
				if w.weight == orDefault(s.TermFontWeight, 400) {
					chosen = names[i]
				}
			}
			sel := selectInput(&chosen, names).Style(style.Width(160))
			sel.OnChange(func() {
				defer touch()
				for _, w := range fontWeights {
					if w.name() == chosen {
						w := w
						a.changeTerminalSettings(func() { a.settings.TermFontWeight = orZero(w.weight, 400) })
					}
				}
			})
		}).Description(locales.FontWeightHint())
		ui.Field("", func() {
			ligatures := !s.TermNoLigatures
			cb := checkbox(&ligatures, locales.FontLigatures())
			cb.OnChange(func() {
				defer touch()
				a.changeTerminalSettings(func() { a.settings.TermNoLigatures = !ligatures })
			})
		}).Description(locales.FontLigaturesHint())
	})
	a.lookPreview(false)
	a.lookFooter(locales.LookAppliesNow(), func() {
		a.settings.TermFontFamily, a.settings.TermFontSize, a.settings.TermLineHeight = "", 0, 0
		a.settings.TermFontWeight, a.settings.TermNoLigatures = 0, false
	}, s.TermFontFamily == "" && s.TermFontSize == 0 && s.TermLineHeight == 0 && s.TermFontWeight == 0 && !s.TermNoLigatures)
}

// orDefault is v, or def when v is zero.
func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// orZero is v, or zero when it is def: a setting at its default is kept
// as zero.
func orZero[T comparable](v, def T) T {
	var zero T
	if v == def {
		return zero
	}
	return v
}

// lookFooter is the end of a page of the terminal's look: a note, and a
// button restoring the page's defaults with reset, disabled when they
// are the defaults already.
func (a *App) lookFooter(note string, reset func(), defaults bool) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Padding(4, 0, 0, 0)).Children(func() {
		widgets.Muted(note).Style(style.FontSize(12), style.Grow(1), style.MinWidth(0))
		ui.Button(locales.LookRestoreDefaults()).Disabled(defaults).OnClick(func() {
			defer touch()

			a.changeTerminalSettings(reset)
		})
	})
}

// lookPreview is a sample of what terminals show with the look the
// settings set: a prompt, a listing in color, and code that ligatures
// join, on the background; with palette, the theme's 16 colors under it.
func (a *App) lookPreview(palette bool) {
	th := a.termColors()
	f := a.termFont
	fg, pal := th.Foreground, th.Palette
	weight := orDefault(f.Weight, 400)
	bold := min(max(weight+300, 700), 900)
	features := []string{}
	if a.settings.TermNoLigatures {
		features = []string{"calt=0", "liga=0"}
	}
	span := func(text string, color style.Color, weight int) ui.Span {
		return ui.Span{Text: text, Style: style.Of(style.TextColor(color), style.FontWeight(style.Weight(weight)))}
	}
	lines := [][]ui.Span{
		{span("tester@web-1", pal[10], bold), span(":", fg, 0), span("~/deploy", pal[12], bold), span("$ ls --color", fg, 0)},
		{span("logs", pal[4], bold), span("  ", fg, 0), span("deploy.sh", pal[2], bold), span("  README.md  ", fg, 0), span("backup.tar.gz", pal[1], bold)},
		{span("if (a != b && c >= d) => x -> y   ", fg, 0), span("0O 1lI", pal[3], 0)},
		{span("WARN ", pal[11], bold), span("disk 81% ", fg, 0), span("ERROR ", pal[9], bold), span("中文 日本語 한국어", pal[6], 0)},
		{span("tester@web-1", pal[10], bold), span(":", fg, 0), span("~/deploy", pal[12], bold), span("$ ", fg, 0), span("█", orDefault(th.Cursor, fg), 0)},
	}
	ui.Text(locales.LookPreview()).Style(style.FontWeight(style.Bold), style.Padding(6, 0, 0, 0))
	a.terminalBackdrop(6).Style(style.Padding(8, 10)).Children(func() {
		ui.Column().Style(style.Gap(10)).Children(func() {
			ui.Column().Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, l := range lines {
					// TODO(mygo 1.0): .Font(f.Family) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontSize(f.Size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontWeight(weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .LineHeight(1.2 * orDefault(f.LineHeight, 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontFeatures() is gone: s.Columns(…) or s.Rows(…) in the element's Style make it a grid
					ui.Spans(l).Style(style.Font(f.Family), style.FontSize(f.Size), style.FontWeight(style.Weight(weight)), style.LineHeight(1.2*orDefault(f.LineHeight, 1)), style.SingleLine(true), style.FontFeatures(strings.Join(features, ",")))
				}
			})
			if palette {
				paletteSwatches(th)
			}
		})
	})
}
