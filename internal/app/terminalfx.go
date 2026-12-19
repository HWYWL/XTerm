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
		changed := func() {
			defer touch()
			if preset != effectPreset(a.settings) {
				a.changeSettings(func() {
					a.settings.TermCRT = preset == "crt" || preset == "both"
					a.settings.TermGlow = preset == "glow" || preset == "both"
				})
			}
		}
		ui.RadioGroup(func() {
			radio(&preset, "off", locales.TermEffectOff()).OnChange(changed)
			radio(&preset, "crt", locales.TermEffectCRT()).OnChange(changed)
			radio(&preset, "glow", locales.TermEffectGlow()).OnChange(changed)
			radio(&preset, "both", locales.TermEffectBoth()).OnChange(changed)
		}).Style(style.Direction(style.Horizontal), style.Gap(16)).Label(locales.OptionsTerminalEffects())
		intensity := float64(a.settings.TermEffectIntensity)
		if intensity <= 0 {
			intensity = 50
		}
		slider(&intensity, 10, 100).Style(style.Width(220)).Label(locales.TermEffectIntensity()).OnChange(func() {
			defer touch()
			a.changeSettings(func() { a.settings.TermEffectIntensity = int(intensity) })
		})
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
