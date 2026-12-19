package app

import (
	"strings"

	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// aiPanel is the AI tab of the bottom panel: the turns of the session's
// conversation, the command the assistant waits to run, and the box the
// next question is typed in. Each session has a tab and a conversation of
// its own, so that the tabs of different hosts do not mix.
func (a *App) aiPanel() {
	s := a.connSession()
	if s == nil {
		return
	}
	st := &s.ai
	a.ensureAIKey()
	if st.openReasoning == nil {
		st.openReasoning = map[int]bool{}
	}
	if !a.settings.AI.Enabled {
		a.aiTurnedOff()
		return
	}
	ui.Column().Key(s.ID).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.aiHeader()
		a.aiTurns(s)
		if st.pending != nil {
			a.aiPendingRow(s)
		}
		a.aiComposer(s)
	})
}

// aiTurnedOff is the page before the assistant is turned on.
func (a *App) aiTurnedOff() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(16), style.Gap(10)).Children(func() {
		widgets.Muted(locales.AiEnableFirst()).Style(style.Wrap(true))
		ui.PrimaryButton(locales.AiOpenSettings()).OnClick(func() {
			defer touch()

			a.openAISettings()
		})
	})
}

// aiHeader is the top of the page: the model that answers, and the way to
// the options.
func (a *App) aiHeader() {
	label := a.settings.AI.ModelLabel()
	if label == "" {
		label = locales.AiNoModel()
	}
	ui.Row().Style(style.Padding(8, 10), style.Gap(6), style.Align(style.Center), style.NoShrink(true), style.BorderColor(theme.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		widgets.Muted(label).Style(style.FontSize(11), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		ui.Button(locales.AiSettingsShort()).Style(style.FontSize(10)).OnClick(func() {
			defer touch()

			a.openAISettings()
		})
	})
}

// aiTurns is s's conversation, from the oldest turn down.
func (a *App) aiTurns(s *Session) {
	st := &s.ai
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(st.turns) == 0 {
		ui.Column().Style(style.Grow(1), style.Padding(16), style.Gap(6)).Children(func() {
			widgets.Muted(locales.AiEmpty()).Style(style.Wrap(true))
			widgets.Muted(locales.AiEmptyHint()).Style(style.Wrap(true), style.FontSize(11))
		})
		return
	}
	st.list.FollowEnd = true
	st.list.Key = func(i int) any { return i }
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: listView(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	listView(&st.list, len(st.turns), func(i int) { a.aiTurnRow(s, i) }).Style(style.Grow(1), style.MinHeight(0))
}

// aiTurnRow is one question and its answer, with what it thought before the
// answer, and what can be done with it.
func (a *App) aiTurnRow(s *Session, i int) {
	st := &s.ai
	t := &st.turns[i]
	ui.Column().Style(style.Gap(6), style.Padding(8, 10), style.BorderColor(theme.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(t.prompt).Selectable().Style(style.FontSize(12), style.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.reasoning != "" {
			open := st.openReasoning[i]
			label := locales.AiReasoning()
			if open {
				label = locales.AiHideReasoning()
			}
			// TODO(mygo 1.0): this handler changes st.openReasoning[i], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(label).Style(style.FontSize(10)).OnClick(func() {
				defer touch()

				st.openReasoning[i] = !open
			})
			if open {
				ui.Text(t.reasoning).Selectable().Style(style.FontSize(11), style.TextColor(theme.TextMuted))
			}
		}
		if t.answer != "" {
			a.aiAnswer(t)
		}
		if t.stopped && t.answer == "" {
			widgets.Muted(locales.AiStopped()).Style(style.FontSize(11))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.failed != "" {
			ui.Text(t.failed).Style(style.TextColor(theme.Danger), style.FontSize(11))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.busy && i == len(st.turns)-1 {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Spinner().Style(style.FontSize(11))
				widgets.Muted(locales.AiThinking()).Style(style.FontSize(11))
			})
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Button(locales.AiCopy()).Style(style.FontSize(10)).Disabled(t.answer == "").OnClick(func() {
				defer touch()

				a.copyToClipboard(t.answer)
			})
			ui.Button(locales.AiInsert()).Style(style.FontSize(10)).Disabled(t.answer == "").OnClick(func() {
				defer touch()

				a.aiInsert(s, t.answer)
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if i == len(st.turns)-1 && !st.busy && t.answer != "" &&
				ui.Button(locales.AiRegenerate()).Style(style.FontSize(10)).Clicked() {
				a.aiRegenerate(s)
			}
		})
	})
}

// aiPendingRow is the command the assistant asked to run, and whether to.
func (a *App) aiPendingRow(s *Session) {
	p := s.ai.pending
	ui.Column().Style(style.Gap(6), style.Padding(8, 10), style.Background(theme.Surface), style.NoShrink(true), style.BorderColor(theme.Border), style.BorderWidth(1, 0, 1, 0)).Children(func() {
		ui.Text(locales.AiRunCommand()).Style(style.FontSize(11))
		ui.Text(p.cmd).Selectable().Style(style.FontSize(11.5))
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.PrimaryButton(locales.AiAllow()).Style(style.FontSize(11)).OnClick(func() {
				defer touch()

				a.aiAllow(s)
			})
			ui.Button(locales.AiDeny()).Style(style.FontSize(11)).OnClick(func() {
				defer touch()

				a.aiDeny(s)
			})
		})
	})
}

// aiComposer is the box the next question is typed in, with the button that
// sends it at its end, and the one that starts another conversation: Enter
// sends, and Ctrl+Enter breaks the line.
func (a *App) aiComposer(s *Session) {
	st := &s.ai
	ui.Column().Style(style.Gap(6), style.Padding(8), style.NoShrink(true), style.BorderColor(theme.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.err != "" {
			ui.Text(st.err).Style(style.FontSize(11), style.TextColor(theme.Danger))
		}
		var in ui.Element
		ui.Row().Style(style.Gap(8), style.Align(style.End)).Children(func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep st.input in a *ui.Signal and pass it
			in = textArea(&st.input).Lines(2, 5).
				Placeholder(locales.AiAskPlaceholder()).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12)).
				Label(locales.AiAskPlaceholder())
			ui.Column().Style(style.Gap(6), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.busy {
					ui.Button(locales.AiStop()).Style(style.FontSize(11)).OnClick(func() {
						defer touch()

						a.aiStop(s)
					})
				} else if ui.PrimaryButton(locales.AiSend()).Style(style.FontSize(11)).
					Disabled(strings.TrimSpace(st.input) == "").Clicked() {
					a.aiSend(s)
				}
				ui.Button(locales.AiNewChat()).Style(style.FontSize(10)).
					Disabled(!st.busy && len(st.turns) == 0).OnClick(func() {
					defer touch()

					a.aiClear(s)
				})
			})
		})
		in.OnTextKey(func(k ui.TextKey) bool {
			defer touch()
			return a.aiKey(s, k)
		})
		if st.caretSet {
			in.SetTextSelection(st.newCaret, st.newCaret)
			st.caret, st.caretSet = st.newCaret, false
		} else {
			_, st.caret = in.TextSelection()
		}
		st.lastInput = st.input
	})
}

// aiKey takes the composer's Enter: alone it sends the question, and with
// Ctrl it breaks the line where the caret is, as a text area does for
// Shift+Enter. Anything else goes on as it would.
func (a *App) aiKey(s *Session, k ui.TextKey) bool {
	st := &s.ai
	if k.Key != ui.KeyEnter {
		return false
	}
	switch k.Mods {
	case 0:
		text := strings.TrimSpace(k.Text())
		if text == "" || st.busy {
			return true
		}
		k.SetText("")
		a.aiAsk(s, text)
		return true
	case ui.Ctrl:
		text := []rune(k.Text())
		at := st.caretAt(len(text))
		line := string(text[:at]) + "\n" + string(text[at:])
		k.SetText(line)
		st.newCaret, st.caretSet = at+1, true
		return true
	}
	return false
}

// caretAt is where the caret is in text as a key comes: where the last
// frame had it, moved by what was typed since.
func (st *aiChat) caretAt(n int) int {
	c := st.caret
	if last := len([]rune(st.lastInput)); last != n {
		c += n - last
	}
	return min(max(c, 0), n)
}

// openAISettings opens the options on the AI page.
func (a *App) openAISettings() {
	a.openOptions()
	a.optionsNav.Page = pageAI
}

// aiInsert writes text in s's terminal, for the user to run it.
func (a *App) aiInsert(s *Session, text string) {
	if s == nil || s.term() == nil || text == "" {
		return
	}
	a.sendLine(s, text, false)
}
