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
		checkbox(&enabled, locales.AiEnable()).OnChange(func() {
			defer touch()
			a.changeSettings(func() { a.settings.AI.Enabled = enabled })
		})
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
			textInput(&v).Style(s.Width(340)).Label(locales.AiBaseURL()).OnChange(func() {
				defer touch()
				url := strings.TrimSpace(v)
				a.changeSettings(func() { a.settings.AI.SetProviderURL(p.ID, url) })
			})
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
		selectInput(&chosen, names).Style(s.Width(240)).Label(locales.AiService()).OnChange(func() {
			defer touch()
			for _, p := range cfg.Providers {
				if p.Name == chosen {
					a.changeSettings(func() {
						a.settings.AI.Provider = p.ID
						a.ai.keyLoaded = false
					})
				}
			}
		})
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
			field := textInput(&v)
			if !show {
				field = field.Password(true)
			}
			field.Style(s.Width(340)).Label(locales.AiAPIKey()).OnChange(func() {
				defer touch()
				v = strings.TrimSpace(v)
				st.key, st.keyFor, st.keyLoaded = v, p.ID, true
				key := config.AIKeyName(p.ID)
				if v == "" {
					a.deleteSecret(key)
				} else {
					a.setSecret(key, v)
				}
			})
			eye := ui.Box().Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Text.Alpha(0.07)))).Label(locales.ShowPassword()).Tooltip(locales.ShowPassword())
			if show {
				eye.Label(locales.HidePassword()).Tooltip(locales.HidePassword())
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
			selectInput(&chosen, names).Style(s.Width(240)).Label(locales.AiModel()).OnChange(func() {
				defer touch()
				for _, m := range models {
					if m.Name == chosen {
						a.changeSettings(func() { a.settings.AI.Model = m.ID })
					}
				}
			})
		})
		ui.Field("", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				textInput(&a.ai.newModel).Placeholder(locales.AiNewModel()).Style(s.Width(200)).Label(locales.AiModel())
				ui.Button(locales.AiAdd()).Disabled(strings.TrimSpace(a.ai.newModel) == "").OnClick(func() {
					defer touch()

					name := strings.TrimSpace(a.ai.newModel)
					a.ai.newModel = ""
					a.changeSettings(func() { a.settings.AI.AddModel(p.ID, name) })
				})
				if hasCur {
					ui.Button(locales.AiDeleteModel()).OnClick(func() {
						defer touch()
						a.changeSettings(func() { a.settings.AI.DeleteModel(cur.ID) })
					})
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
			numberInput(&n, 20, 2000, 20).Style(s.Width(120)).Label(locales.AiContextLines()).OnChange(func() {
				defer touch()
				lines := int(n)
				a.changeSettings(func() { a.settings.AI.ContextLines = lines })
			})
		})
		ui.Field(locales.AiTimeout(), func() {
			sec := float64(a.settings.AI.Timeout().Seconds())
			numberInput(&sec, 10, 300, 10).Style(s.Width(120)).Label(locales.AiTimeout()).OnChange(func() {
				defer touch()
				seconds := int(sec)
				a.changeSettings(func() { a.settings.AI.TimeoutSeconds = seconds })
			})
		})
		ui.Field(locales.AiSystemPrompt(), func() {
			textArea(&a.settings.AI.SystemPrompt).Lines(3, 8).
				Placeholder(locales.AiDefaultSystemPrompt()).Style(s.Width(420)).
				OnChange(func() {
					defer touch()
					a.saveSettings(a.settings)
					a.redraw()
				})
		})
	})
}

// aiExecFields are what the assistant may do on the session's host.
func (a *App) aiExecFields() {
	cfg := &a.settings.AI
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.AiExec()).Style(s.FontWeight(s.Bold))
		allow := cfg.ExecTool()
		checkbox(&allow, locales.AiAllowExec()).OnChange(func() {
			defer touch()
			a.changeSettings(func() { a.settings.AI.NoExecTool = !allow })
		})
		confirm := cfg.ConfirmExec()
		checkbox(&confirm, locales.AiConfirmExec()).Disabled(!allow).OnChange(func() {
			defer touch()
			a.changeSettings(func() { a.settings.AI.NoExecConfirm = !confirm })
		})
		screen := cfg.ScreenContext
		checkbox(&screen, locales.AiScreenContext()).OnChange(func() {
			defer touch()
			a.changeSettings(func() { a.settings.AI.ScreenContext = screen })
		})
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
