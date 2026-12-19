package app

import (
	"sync"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The terminal's effects: a CRT's scanlines and vignette, and a soft glow
// around bright text. They are one layer effect over the terminal's own
// drawing; the switches are in Options › Terminal.
var terminalFXSource = `
package main

var CRT float
var Glow float
var Intensity float

func LayerEffect(pos vec2) vec4 {
	c := layerSample(pos)
	col := c.rgb
	uv := pos / rectSize()
	if CRT > 0.5 {
		scan := 0.90 + 0.10 * cos(pos.y * 6.28318 / 3.0)
		col = col * scan
		d := uv - 0.5
		col = col * (1.0 - 0.35 * dot(d, d) * CRT * Intensity)
	}
	if Glow > 0.5 {
		g := vec3(0.0, 0.0, 0.0)
		for i := 0; i < 8; i++ {
			f := float(i)
			a := f * 0.785398
			s := layerSample(pos + vec2(cos(a), sin(a)) * 1.7)
			g += s.rgb
		}
		col += g * 0.055 * Glow * Intensity
	}
	return vec4(clamp(col, 0.0, 1.0), c.a)
}
`

var (
	terminalFXOnce sync.Once
	terminalFX     *shader.Shader
)

func terminalEffect(crt, glow bool, intensity float32) ui.ElementEffect {
	if (!crt && !glow) || intensity <= 0 {
		return nil
	}
	terminalFXOnce.Do(func() {
		s, err := shader.Compile(terminalFXSource)
		if err == nil {
			terminalFX = s
		}
	})
	if terminalFX == nil {
		return nil
	}
	return terminalFX.Effect(shader.Options{
		Uniforms:        map[string]any{"CRT": boolFloat(crt), "Glow": boolFloat(glow), "Intensity": intensity},
		MaxSampleOffset: ui.Point{X: 3, Y: 3},
	})
}

// terminalEffectsOption is the Terminal page's switches for the effects.
func (a *App) terminalEffectsOption() {
	ui.Column().Style(style.Gap(8), style.Padding(16, 0, 0, 0)).Children(func() {
		ui.Text(locales.OptionsTerminalEffects()).Style(style.FontWeight(style.Bold))
		preset := "off"
		switch {
		case a.settings.TermCRT && a.settings.TermGlow:
			preset = "both"
		case a.settings.TermCRT:
			preset = "crt"
		case a.settings.TermGlow:
			preset = "glow"
		}
		ui.RadioGroup(func() {
			// TODO(mygo 1.0): ui.Radio takes a signal in 1.0, not a pointer: keep preset in a *ui.Signal and pass it
			ui.Radio(&preset, "off", locales.TermEffectOff())
			// TODO(mygo 1.0): ui.Radio takes a signal in 1.0, not a pointer: keep preset in a *ui.Signal and pass it
			ui.Radio(&preset, "crt", locales.TermEffectCRT())
			// TODO(mygo 1.0): ui.Radio takes a signal in 1.0, not a pointer: keep preset in a *ui.Signal and pass it
			ui.Radio(&preset, "glow", locales.TermEffectGlow())
			// TODO(mygo 1.0): ui.Radio takes a signal in 1.0, not a pointer: keep preset in a *ui.Signal and pass it
			ui.Radio(&preset, "both", locales.TermEffectBoth())
		}).Style(style.Direction(style.Horizontal), style.Gap(16)).Label(locales.OptionsTerminalEffects())
		if preset != effectPreset(a.settings) {
			a.changeSettings(func() {
				a.settings.TermCRT = preset == "crt" || preset == "both"
				a.settings.TermGlow = preset == "glow" || preset == "both"
			})
		}
		intensity := float64(a.settings.TermEffectIntensity)
		if intensity <= 0 {
			intensity = 50
		}
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep intensity in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Slider(&intensity, 10, 100).Style(style.Width(220)).Label(locales.TermEffectIntensity()).Changed() {
			a.changeSettings(func() { a.settings.TermEffectIntensity = int(intensity) })
		}
		widgets.Muted(locales.OptionTermEffectsNote()).Style(style.FontSize(12), style.PaddingStart(18))
	})
}

func effectPreset(s config.Settings) string {
	switch {
	case s.TermCRT && s.TermGlow:
		return "both"
	case s.TermCRT:
		return "crt"
	case s.TermGlow:
		return "glow"
	}
	return "off"
}

func boolFloat(on bool) float32 {
	if on {
		return 1
	}
	return 0
}
