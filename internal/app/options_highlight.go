package app

import (
	"fmt"
	"regexp"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// highlightColors are the colors a rule may take, as QuickTerm's presets
// use them.
var highlightColors = []string{
	"#FF5555", "#E5C07B", "#3FB950", "#8B949E", "#56D4DD", "#BC8CFF",
	"#58A6FF", "#A5D6FF", "#F0883E", "#F778BA", "#7EE787", "#79C0FF",
}

// highlightPage is the Text highlighting page of the terminal's options:
// the presets with their switches, then the user's rules, which the editor
// below adds and changes.
func (a *App) highlightPage() {
	widgets.Muted(locales.HighlightIntro()).Style(s.FontSize(12))
	ui.Text(locales.HighlightUnavailable()).Style(s.FontSize(12), s.TextColor(theme.Warning))

	ui.Text(locales.HighlightPresets()).Style(s.FontWeight(s.Bold))
	for i := range a.highlight {
		if a.highlight[i].Builtin {
			a.highlightCard(i)
		}
	}

	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(locales.HighlightCustom()).Style(s.FontWeight(s.Bold), s.Grow(1))
		ui.Button(locales.HighlightAdd()).OnClick(func() {
			defer touch()

			a.startHighlightRule("")
		})
	})
	custom := 0
	for i := range a.highlight {
		if !a.highlight[i].Builtin {
			custom++
			a.highlightCard(i)
		}
	}
	if custom == 0 {
		widgets.Muted(locales.HighlightNoCustom()).Style(s.FontSize(12))
	}
	if a.hlOpen {
		a.highlightEditor()
	}
}

// highlightCard is a rule: its color, its name over its pattern, and its
// switch; a custom one has the way into the editor.
func (a *App) highlightCard(i int) {
	r := &a.highlight[i]
	ui.Row().Key(r.ID).Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 8), s.Radius(6), s.BorderWidth(1), s.BorderColor(theme.Border)).Children(func() {
		// TODO(mygo 1.0): .Background(highlightColor(r.Color)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(highlightColor(r.Color)), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(highlightName(*r)).Style(s.FontSize(12), s.SingleLine(true))
			ui.Text(r.Pattern).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !r.Builtin {
			ui.Button(locales.Edit()).Style(s.NoShrink(true)).OnClick(func() {
				defer touch()

				a.startHighlightRule(r.ID)
			})
		}
		on := r.Enabled
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchToggle(on, "Label")
		switchToggle(&on).Style(s.NoShrink(true)).Label(highlightName(*r)).Disabled(true)
	})
}

// highlightEditor is the form of a custom rule, open below the list while a
// rule is being added or changed.
func (a *App) highlightEditor() {
	d := &a.hlDraft
	invalid := highlightExpr(*d) == nil
	ui.Column().Style(s.Gap(8), s.Padding(10), s.Radius(8), s.BorderWidth(1), s.BorderColor(theme.Border)).Children(func() {
		ui.Text(a.highlightEditorTitle()).Style(s.FontWeight(s.Bold))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.Name in a *ui.Signal and pass it
		textInput(&d.Name).Label(locales.HighlightName()).Style(s.Width(320))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.Pattern in a *ui.Signal and pass it
		textInput(&d.Pattern).Label(locales.HighlightPattern())
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.IgnoreCase in a *ui.Signal and pass it
		checkbox(&d.IgnoreCase, locales.HighlightIgnoreCase())
		ui.Text(locales.HighlightColor()).Style(s.FontSize(12))
		ui.Row().Style(s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, col := range highlightColors {
				// TODO(mygo 1.0): .Background(highlightColor(col)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				sw := ui.Box().Style(s.Width(18), s.Height(18), s.Radius(4), s.Background(highlightColor(col)), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Label(col)
				if d.Color == col {
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					sw.Border(2, theme.Text)
				}
				// TODO(mygo 1.0): this handler changes d.Color, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				sw.OnClick(func() {
					defer touch()

					d.Color = col
				})
			}
		})
		if invalid {
			widgets.Muted(locales.HighlightInvalid()).Style(s.FontSize(12))
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.hlNew && ui.Button(locales.Delete()).Clicked() {
				a.deleteHighlightRule(d.ID)
				return
			}
			// TODO(mygo 1.0): this handler changes a.hlOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.hlOpen = false
			})
			save := ui.PrimaryButton(locales.Save()).Disabled(invalid)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !invalid && save.Clicked() {
				a.saveHighlightDraft()
			}
		})
	})
}

// startHighlightRule opens the editor on the rule of id, or on a new one
// when id is empty.
func (a *App) startHighlightRule(id string) {
	a.hlNew = id == ""
	a.hlDraft = config.HighlightRule{
		ID:      fmt.Sprintf("hl-custom-%d", time.Now().UnixNano()),
		Color:   highlightColors[0],
		Enabled: false,
	}
	if !a.hlNew {
		for _, r := range a.highlight {
			if r.ID == id {
				a.hlDraft = r
				break
			}
		}
	}
	a.hlOpen = true
}

// saveHighlightDraft puts the editor's rule in the list, and keeps it.
func (a *App) saveHighlightDraft() {
	draft := a.hlDraft
	draft.Builtin, draft.Enabled = false, false
	if a.hlNew {
		a.highlight = append(a.highlight, draft)
	} else {
		for i := range a.highlight {
			if a.highlight[i].ID == draft.ID {
				a.highlight[i] = draft
			}
		}
	}
	a.hlOpen = false
	a.saveHighlight()
}

// deleteHighlightRule drops the rule of id.
func (a *App) deleteHighlightRule(id string) {
	kept := a.highlight[:0]
	for _, r := range a.highlight {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	a.highlight = kept
	a.hlOpen = false
	a.saveHighlight()
}

// highlightEditorTitle is what the editor is about.
func (a *App) highlightEditorTitle() string {
	if a.hlNew {
		return locales.HighlightNewRule()
	}
	return locales.HighlightEditRule()
}

// highlightExpr compiles a rule's expression, error and all, for the
// editor to tell the user about a pattern that does not compile.
func highlightExpr(r config.HighlightRule) error {
	if r.Pattern == "" {
		return nil
	}
	_, err := regexp.Compile(highlightPattern(r))
	return err
}
