package app

import (
	"sync"

	"finallyshell/internal/widgets"
	"finallyshell/locales"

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

func LayerEffect(pos vec2) vec4 {
	c := layerSample(pos)
	col := c.rgb
	uv := pos / rectSize()
	if CRT > 0.5 {
		scan := 0.90 + 0.10 * cos(pos.y * 6.28318 / 3.0)
		col = col * scan
		d := uv - 0.5
		col = col * (1.0 - 0.35 * dot(d, d) * CRT)
	}
	if Glow > 0.5 {
		g := vec3(0.0, 0.0, 0.0)
		for i := 0; i < 8; i++ {
			f := float(i)
			a := f * 0.785398
			s := layerSample(pos + vec2(cos(a), sin(a)) * 1.7)
			g += s.rgb
		}
		col += g * 0.055 * Glow
	}
	return vec4(clamp(col, 0.0, 1.0), c.a)
}
`

var (
	terminalFXOnce sync.Once
	terminalFX     *shader.Shader
)

func terminalEffect(crt, glow bool) ui.Effect {
	if !crt && !glow {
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
		Uniforms:        map[string]any{"CRT": boolFloat(crt), "Glow": boolFloat(glow)},
		MaxSampleOffset: ui.Point{X: 3, Y: 3},
	})
}

// terminalEffectsOption is the Terminal page's switches for the effects.
func (a *App) terminalEffectsOption(c *ui.Context) {
	ui.Column(c).Gap(8).Padding(16, 0, 0, 0).Children(func() {
		ui.Text(c, locales.OptionsTerminalEffects()).Bold()
		crt := a.settings.TermCRT
		if ui.Checkbox(c, &crt, locales.OptionTermCRT()).Changed() {
			a.changeSettings(func() { a.settings.TermCRT = crt })
		}
		glow := a.settings.TermGlow
		if ui.Checkbox(c, &glow, locales.OptionTermGlow()).Changed() {
			a.changeSettings(func() { a.settings.TermGlow = glow })
		}
		widgets.Muted(c, locales.OptionTermEffectsNote()).FontSize(12).PaddingStart(18)
	})
}

func boolFloat(on bool) float32 {
	if on {
		return 1
	}
	return 0
}
