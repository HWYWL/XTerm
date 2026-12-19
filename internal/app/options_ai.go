package app

import (
	"context"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// aiPage is Options › AI: the assistant of the sessions' AI tabs, where it
// talks to, what it says, and what it may do on the session's host.
func (a *App) aiPage() {
	a.ensureAIKey()
	ui.Column().Style(s.Gap(12)).Children(func() {
		widgets.Muted(locales.AiIntro()).Style(s.FontSize(12), s.Wrap(true))
		enabled := a.settings.AI.Enabled
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep enabled in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if checkbox(&enabled, locales.AiEnable()).Changed() {
			a.changeSettings(func() { a.settings.AI.Enabled = enabled })
		}
		a.aiServiceFields()
		a.aiModelFields()
		a.aiRequestFields()
		a.aiExecFields()
	})
}

// aiServiceFields are the provider the assistant talks to, its address and
// key, and the test of the connection.
func (a *App) aiServiceFields() {
	cfg := &a.settings.AI
	st := &a.ai
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.AiService()).Style(s.FontWeight(s.Bold))
		a.aiServiceSelect()
		p, ok := cfg.ChosenProvider()
		if !ok {
			return
		}
		ui.Field(locales.AiBaseURL(), func() {
			v := p.BaseURL
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if textInput(&v).Style(s.Width(340)).Label(locales.AiBaseURL()).Changed() {
				url := strings.TrimSpace(v)
				a.changeSettings(func() { a.settings.AI.SetProviderURL(p.ID, url) })
			}
		})
		a.aiKeyField(p)
		if st.testWaits && !st.testing {
			if client, _ := a.aiClient(); client != nil {
				st.testWaits = false
				a.aiTestConnection()
			}
		}
		ui.Field("", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button(locales.AiTestConnection()).Disabled(st.testing).OnClick(func() {
					defer touch()

					a.aiTestConnection()
				})
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case st.testing:
					ui.Spinner().Style(s.FontSize(11), s.TextColor(theme.TextMuted))
					widgets.Muted(locales.AiTesting()).Style(s.FontSize(11))
				case st.tested && st.testOK:
					ui.Text(locales.AiTestOK()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.Success))
				case st.tested:
					ui.Text(locales.AiTestFailedShort()).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.Danger)).Tooltip(st.testErr)
				}
				ui.Spacer()
				ui.Button(locales.AiDeleteProvider()).Disabled(len(cfg.Providers) <= 1).OnClick(func() {
					defer touch()

					a.changeSettings(func() { a.settings.AI.DeleteProvider(p.ID) })
				})
				ui.Button(locales.AiAddProvider()).OnClick(func() {
					defer touch()

					a.changeSettings(func() {
						a.settings.AI.AddProvider(locales.AiCustomProvider(), "https://")
					})
				})
			})
		})
	})
}

// aiServiceSelect chooses the provider of the list.
func (a *App) aiServiceSelect() {
	cfg := &a.settings.AI
	names := make([]string, len(cfg.Providers))
	chosen := ""
	cur, hasCur := cfg.ChosenProvider()
	for i, p := range cfg.Providers {
		names[i] = p.Name
		if hasCur && p.ID == cur.ID {
			chosen = p.Name
		}
	}
	ui.Field(locales.AiService(), func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selectInput(&chosen, names).Style(s.Width(240)).Label(locales.AiService()).Changed() {
			for _, p := range cfg.Providers {
				if p.Name == chosen {
					a.changeSettings(func() {
						a.settings.AI.Provider = p.ID
						a.ai.keyLoaded = false
					})
				}
			}
		}
	})
}

// aiKeyField is the provider's key, kept in the credential store as it is
// typed.
func (a *App) aiKeyField(p config.AIProvider) {
	st := &a.ai
	f := ui.Field(locales.AiAPIKey(), func() {
		show := st.showKeys[p.ID]
		ui.Row().Style(s.Grow(1), s.Gap(6), s.Align(s.Center)).Children(func() {
			v := ""
			if st.keyFor == p.ID && st.keyLoaded {
				v = st.key
			}
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
			field := textInput(&v).Style(s.Width(340)).Label(locales.AiAPIKey())
			if !show {
				field.Password()
			}
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if field.Changed() {
				v = strings.TrimSpace(v)
				st.key, st.keyFor, st.keyLoaded = v, p.ID, true
				key := config.AIKeyName(p.ID)
				if v == "" {
					a.deleteSecret(key)
				} else {
					a.setSecret(key, v)
				}
			}
			eye := ui.Box().Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.NoShrink(true), s.Cursor(s.CursorPointer)).Label(locales.ShowPassword()).Tooltip(locales.ShowPassword())
			if show {
				eye.Label(locales.HidePassword()).Tooltip(locales.HidePassword())
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if eye.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				eye.Background(theme.Text.Alpha(0.07))
			}
			eye.Children(func() {
				name := "eye"
				if show {
					name = "eye-off"
				}
				ui.Icon(icons.Get(name)).Style(s.FontSize(15), s.TextColor(theme.TextMuted))
			})
			// TODO(mygo 1.0): this handler changes st.showKeys, st.showKeys[p.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			eye.OnClick(func() {
				defer touch()

				if st.showKeys == nil {
					st.showKeys = map[string]bool{}
				}
				st.showKeys[p.ID] = !show
				a.redraw()
			})
		})
	})
	f.Description(locales.AiAPIKeyHint())
}

// aiModelFields are the model the assistant asks, and the list's models.
func (a *App) aiModelFields() {
	cfg := &a.settings.AI
	p, ok := cfg.ChosenProvider()
	if !ok {
		return
	}
	models := cfg.ModelsOf(p.ID)
	names := make([]string, len(models))
	chosen := ""
	cur, hasCur := cfg.ChosenModel()
	for i, m := range models {
		names[i] = m.Name
		if hasCur && m.ID == cur.ID {
			chosen = m.Name
		}
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.AiModel()).Style(s.FontWeight(s.Bold))
		ui.Field(locales.AiModel(), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if selectInput(&chosen, names).Style(s.Width(240)).Label(locales.AiModel()).Changed() {
				for _, m := range models {
					if m.Name == chosen {
						a.changeSettings(func() { a.settings.AI.Model = m.ID })
					}
				}
			}
		})
		ui.Field("", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ai.newModel in a *ui.Signal and pass it
				textInput(&a.ai.newModel).Placeholder(locales.AiNewModel()).Style(s.Width(200)).Label(locales.AiModel())
				// TODO(mygo 1.0): this handler changes a.ai.newModel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.AiAdd()).Disabled(strings.TrimSpace(a.ai.newModel) == "").OnClick(func() {
					defer touch()

					name := strings.TrimSpace(a.ai.newModel)
					a.ai.newModel = ""
					a.changeSettings(func() { a.settings.AI.AddModel(p.ID, name) })
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if hasCur && ui.Button(locales.AiDeleteModel()).Clicked() {
					a.changeSettings(func() { a.settings.AI.DeleteModel(cur.ID) })
				}
			})
		})
	})
}

// aiRequestFields are how much of the terminal a question carries, how long
// a request may take, and what the assistant is told.
func (a *App) aiRequestFields() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.AiRequest()).Style(s.FontWeight(s.Bold))
		ui.Field(locales.AiContextLines(), func() {
			n := float64(a.settings.AI.ContextLineCount())
			// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep n in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if numberInput(&n, 20, 2000, 20).Style(s.Width(120)).Label(locales.AiContextLines()).Changed() {
				lines := int(n)
				a.changeSettings(func() { a.settings.AI.ContextLines = lines })
			}
		})
		ui.Field(locales.AiTimeout(), func() {
			sec := float64(a.settings.AI.Timeout().Seconds())
			// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep sec in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if numberInput(&sec, 10, 300, 10).Style(s.Width(120)).Label(locales.AiTimeout()).Changed() {
				seconds := int(sec)
				a.changeSettings(func() { a.settings.AI.TimeoutSeconds = seconds })
			}
		})
		ui.Field(locales.AiSystemPrompt(), func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.settings.AI.SystemPrompt in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if textArea(&a.settings.AI.SystemPrompt).Lines(3, 8).
				Placeholder(locales.AiDefaultSystemPrompt()).Style(s.Width(420)).
				Changed() {
				a.saveSettings(a.settings)
				a.redraw()
			}
		})
	})
}

// aiExecFields are what the assistant may do on the session's host.
func (a *App) aiExecFields() {
	cfg := &a.settings.AI
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.AiExec()).Style(s.FontWeight(s.Bold))
		allow := cfg.ExecTool()
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep allow in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if checkbox(&allow, locales.AiAllowExec()).Changed() {
			a.changeSettings(func() { a.settings.AI.NoExecTool = !allow })
		}
		confirm := cfg.ConfirmExec()
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep confirm in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if checkbox(&confirm, locales.AiConfirmExec()).Disabled(!allow).Changed() {
			a.changeSettings(func() { a.settings.AI.NoExecConfirm = !confirm })
		}
		screen := cfg.ScreenContext
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep screen in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if checkbox(&screen, locales.AiScreenContext()).Changed() {
			a.changeSettings(func() { a.settings.AI.ScreenContext = screen })
		}
		widgets.Muted(locales.AiExecHint()).Style(s.FontSize(11), s.PaddingStart(18), s.Wrap(true))
	})
}

// aiTestConnection asks the provider whether it answers with this key at
// all, and says so on the page.
func (a *App) aiTestConnection() {
	st := &a.ai
	client, why := a.aiClient()
	if client == nil {
		st.tested, st.testOK, st.testErr = true, false, why
		st.testWaits = why == locales.AiKeyLoading()
		a.redraw()
		return
	}
	st.testWaits = false
	st.testing, st.tested, st.testOK, st.testErr = true, false, false, ""
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := client.Test(ctx)
		a.post(func() {
			st.testing, st.tested = false, true
			if err != nil {
				st.testOK, st.testErr = false, err.Error()
			} else {
				st.testOK, st.testErr = true, ""
			}
		})
	}()
}
