package app

import (
	"regexp"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The danger rules window: the patterns a command is judged against before it
// runs, as the original's list has them: each rule named, explained, shown as
// the regular expression it is, tagged high or hint, and switched on or off
// one at a time. The rules are judged in the order the window lists them, the
// first that matches saying what kind of command it is (dangerguard.go holds
// the Enter it takes), and the assets window counts the commands they catch.

// dangerText is a rule the app ships: its name and note, in the language
// shown.
type dangerText struct {
	name, note func() string
}

// dangerTexts are the texts of the rules the app ships, by their ID.
var dangerTexts = map[string]dangerText{
	"rm-root":         {locales.DangerRuleRmRoot, locales.DangerRuleRmRootNote},
	"rm-home":         {locales.DangerRuleRmHome, locales.DangerRuleRmHomeNote},
	"rm-cwd":          {locales.DangerRuleRmCwd, locales.DangerRuleRmCwdNote},
	"disk-wipe":       {locales.DangerRuleDiskWipe, locales.DangerRuleDiskWipeNote},
	"fork-bomb":       {locales.DangerRuleFork, locales.DangerRuleForkNote},
	"overwrite-etc":   {locales.DangerRuleOverwrite, locales.DangerRuleOverwriteNote},
	"shutdown":        {locales.DangerRuleShutdown, locales.DangerRuleShutdownNote},
	"chmod-root":      {locales.DangerRuleChmod, locales.DangerRuleChmodNote},
	"drop-db":         {locales.DangerRuleDropDb, locales.DangerRuleDropDbNote},
	"redis-flush":     {locales.DangerRuleRedisFlush, locales.DangerRuleRedisFlushNote},
	"container-prune": {locales.DangerRuleContainerPrune, locales.DangerRuleContainerPruneNote},
	"git-force":       {locales.DangerRuleGitForce, locales.DangerRuleGitForceNote},
	"curl-pipe-sh":    {locales.DangerRuleCurlPipeSh, locales.DangerRuleCurlPipeShNote},
	"firewall-off":    {locales.DangerRuleFirewallOff, locales.DangerRuleFirewallOffNote},
}

// dangerMatch is a rule that switched on, with its pattern compiled: what a
// command that matches it is answered with.
type dangerMatch struct {
	rule config.DangerRule
	re   *regexp.Regexp
}

// dangerState is the rules, the ones switched on compiled for every command
// typed, the draft of a new rule, what adding failed with, and the commands
// the guard has held this run.
type dangerState struct {
	rules   []config.DangerRule
	hits    []dangerMatch
	inexact dangerMatch // a line the arrows went through; see dangerHit
	draft   string
	err     string
	blocked int
}

// loadDanger reads the rules and compiles them.
func (d *dangerState) load() {
	d.rules = config.LoadDangerRules()
	d.inexact = dangerMatch{rule: config.DangerRule{
		Name:  locales.DangerGuardInexact(),
		Note:  locales.DangerGuardInexactNote(),
		Level: config.DangerHint,
	}}
	d.compile()
}

// compile takes the patterns that are regular expressions and switched on:
// one hand-edited into a file that is not is left to the window to show, and
// matches nothing.
func (d *dangerState) compile() {
	d.hits = d.hits[:0]
	for _, r := range d.rules {
		if r.Off {
			continue
		}
		if re, err := regexp.Compile(r.Pattern); err == nil {
			d.hits = append(d.hits, dangerMatch{rule: r, re: re})
		}
	}
}

// destructiveVerb and destructiveTarget are how a line that the app could not
// follow whole is judged: both have to be there, as a line that only says `rm`
// or only has a slash is no command to ask about.
var (
	destructiveVerb   = regexp.MustCompile(`(?i)\b(rm|dd|mkfs|shred|truncate|drop|flushall|shutdown|reboot)\b`)
	destructiveTarget = regexp.MustCompile(`[/*~]|\$HOME`)
)

// dangerHit is the rule the line matches, nil for one nothing matches: the
// rules switched on in order, the first that matches the one reported. A line
// the arrows went through may not be what the shell has, so one that still
// looks destructive is asked about once, as a hint.
func (a *App) dangerHit(line string, edited bool) *dangerMatch {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	for i := range a.danger.hits {
		if a.danger.hits[i].re.MatchString(line) {
			return &a.danger.hits[i]
		}
	}
	if edited && destructiveVerb.MatchString(line) && destructiveTarget.MatchString(line) {
		return &a.danger.inexact
	}
	return nil
}

// risky tells whether line matches one of the rules switched on, for the
// assets window.
func (a *App) risky(line string) bool { return a.dangerHit(line, false) != nil }

// dangerName is the rule's name: the app's text for one of its own, the
// user's for one they added, the pattern for one that has neither.
func dangerName(r config.DangerRule) string {
	if t, ok := dangerTexts[r.ID]; ok && r.Name == "" {
		return t.name()
	}
	if r.Name != "" {
		return r.Name
	}
	return r.Pattern
}

// dangerNote is why the rule's commands are dangerous: the app's text for one
// of its own, the user's for one they added.
func dangerNote(r config.DangerRule) string {
	if t, ok := dangerTexts[r.ID]; ok && r.Note == "" {
		return t.note()
	}
	return r.Note
}

// dangerHigh tells whether the rule marks a command that loses data, rather
// than one that only interrupts what runs.
func dangerHigh(r config.DangerRule) bool { return r.Level != config.DangerHint }

// keepDanger saves the rules, and compiles them for the next command.
func (a *App) keepDanger() {
	if err := config.SaveDangerRules(a.danger.rules); err != nil {
		a.danger.err = err.Error()
	}
	a.danger.compile()
}

// addDangerRule adds the draft, which must be a regular expression.
func (a *App) addDangerRule() {
	pattern := strings.TrimSpace(a.danger.draft)
	if pattern == "" {
		return
	}
	if _, err := regexp.Compile(pattern); err != nil {
		a.danger.err = locales.DangerInvalid()
		return
	}
	a.danger.rules = append(a.danger.rules, config.DangerRule{Pattern: pattern, Level: config.DangerHigh})
	a.danger.draft, a.danger.err = "", ""
	a.keepDanger()
}

// removeDangerRule removes the rule at i.
func (a *App) removeDangerRule(i int) {
	if i < 0 || i >= len(a.danger.rules) {
		return
	}
	a.danger.rules = append(a.danger.rules[:i], a.danger.rules[i+1:]...)
	a.danger.err = ""
	a.keepDanger()
}

// setDangerOff switches the rule at i off, or on again.
func (a *App) setDangerOff(i int, off bool) {
	if i < 0 || i >= len(a.danger.rules) || a.danger.rules[i].Off == off {
		return
	}
	a.danger.rules[i].Off = off
	a.danger.err = ""
	a.keepDanger()
}

// toggleDangerLevel makes the rule at i high where it was a hint, and a hint
// where it was high, and marks the level as the user's: a later set of the
// app's rules keeps it.
func (a *App) toggleDangerLevel(i int) {
	if i < 0 || i >= len(a.danger.rules) {
		return
	}
	if dangerHigh(a.danger.rules[i]) {
		a.danger.rules[i].Level = config.DangerHint
	} else {
		a.danger.rules[i].Level = config.DangerHigh
	}
	a.danger.rules[i].LevelCustom = true
	a.keepDanger()
}

// switchAllDanger switches every rule on, or every one off.
func (a *App) switchAllDanger(on bool) {
	for i := range a.danger.rules {
		a.danger.rules[i].Off = !on
	}
	a.danger.err = ""
	a.keepDanger()
}

// restoreDangerRules puts the app's rules back.
func (a *App) restoreDangerRules() {
	a.danger.rules = config.DefaultDangerRules()
	a.danger.draft, a.danger.err = "", ""
	a.keepDanger()
}

// dangerWindow is the rules window: a list, so wider than the plugin center.
var dangerWindow = WindowSpec{
	Kind:      WindowDangerRules,
	Title:     locales.DangerTitle,
	Width:     780,
	Height:    620,
	MinWidth:  620,
	MinHeight: 420,
}

// openDangerRules opens the rules window, or brings it to the front.
func (a *App) openDangerRules() { a.openWindow(dangerWindow, a.dangerView) }

// dangerView is the window: the note, the count and the switches for all the
// rules, the input that adds one, and the rules themselves.
func (a *App) dangerView() {
	on := 0
	for _, r := range a.danger.rules {
		if !r.Off {
			on++
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14, 12, 14), s.Gap(10)).Children(func() {
		ui.Text(locales.DangerNote()).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.MaxLines(3))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			widgets.Muted(locales.DangerOn(on, len(a.danger.rules))).Style(s.FontSize(11))
			ui.Spacer()
			all := locales.DangerAllOff()
			if on == 0 && len(a.danger.rules) > 0 {
				all = locales.DangerAllOn()
			}
			ui.Button(all).Style(s.FontSize(11)).Disabled(len(a.danger.rules) == 0).OnClick(func() {
				defer touch()

				a.switchAllDanger(on == 0)
			})
			ui.Button(locales.DangerRestore()).Style(s.FontSize(11)).OnClick(func() {
				defer touch()

				a.restoreDangerRules()
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.danger.draft in a *ui.Signal and pass it
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			submitted := textInput(&a.danger.draft).Placeholder(locales.DangerPattern()).
				Style(s.Font("monospace"), s.Grow(1), s.MinWidth(0)).Label(locales.DangerPattern()).Submitted()
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Button(locales.DangerAdd()).Disabled(strings.TrimSpace(a.danger.draft) == "").Clicked() || submitted {
				a.addDangerRule()
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.danger.err != "" {
			ui.Text(a.danger.err).Style(s.FontSize(11), s.TextColor(theme.Danger))
		}
		// The guard asks for this note as much as the list does.
		if !a.pluginOn(pluginDanger) {
			widgets.Muted(locales.DangerGuardOff())
		}
		if len(a.danger.rules) == 0 {
			widgets.Muted(locales.DangerEmpty())
			return
		}
		// The rows are drawn from a copy: one of them may be deleted, or
		// moved, by the click it takes.
		rules := append([]config.DangerRule(nil), a.danger.rules...)
		scrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			for i, r := range rules {
				a.dangerRuleRow(i, r)
			}
		})
	})
}

// dangerRuleRow is one rule: its name and why it is dangerous, its pattern,
// the tag of its level and the switch that turns it off, over a rule that
// deletes it.
func (a *App) dangerRuleRow(i int, r config.DangerRule) {
	row := ui.Column().Key(i).Style(s.Gap(6), s.Padding(8, 10, 8, 10), s.Radius(6), s.BorderWidth(1), s.BorderColor(theme.Border))
	if r.Off {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		row.Border(1, theme.Border.Alpha(0.5))
	}
	row.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				name := ui.Text(dangerName(r)).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.MinWidth(0))
				if r.Off {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					name.TextColor(theme.TextMuted)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if note := dangerNote(r); note != "" {
					ui.Text(note).Style(s.FontSize(10), s.TextColor(theme.TextMuted), s.SingleLine(true), s.MinWidth(0), s.Ellipsis("…")).Tooltip(note)
				}
			})
			a.dangerLevelPill(i, r)
			on := !r.Off
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchToggle(on, "Label")
			switchToggle(&on).Label(dangerName(r)).Style(s.NoShrink(true))
			if on != !r.Off {
				a.setDangerOff(i, !on)
			}
			widgets.IconButton("trash-2", locales.Delete()).OnClick(func() {
				defer touch()

				a.removeDangerRule(i)
			})
		})
		// TODO(mygo 1.0): .Background(theme.Text.Alpha(0.04)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Padding(6, 8, 6, 8), s.Radius(4), s.Background(theme.Text.Alpha(0.04)), s.BorderWidth(1), s.BorderColor(theme.Border)).Children(func() {
			ui.Text(r.Pattern).Style(s.Font("monospace"), s.FontSize(10), s.SingleLine(true), s.MinWidth(0), s.Ellipsis("…")).Tooltip(r.Pattern)
		})
		if _, err := regexp.Compile(r.Pattern); err != nil {
			ui.Text(locales.DangerInvalid()).Style(s.FontSize(10), s.TextColor(theme.Danger))
		}
	})
}

// dangerLevelPill is the tag of the rule's level, which a click flips.
func (a *App) dangerLevelPill(i int, r config.DangerRule) {
	label, color := locales.DangerHigh(), assetRed
	if !dangerHigh(r) {
		label, color = locales.DangerHint(), assetOrange
	}
	// TODO(mygo 1.0): .Border(color.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(color.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pill := ui.Box().Key("level").Role(ui.RoleButton).Label(label).Style(s.NoShrink(true), s.Height(20), s.Padding(0, 8, 0, 8), s.Radius(10), s.BorderWidth(1), s.BorderColor(color.Alpha(0.45)), s.Background(color.Alpha(0.12)))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if pill.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pill.Background(color.Alpha(0.2))
	}
	pill.Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(color), s.SingleLine(true))
	})
	pill.OnClick(func() {
		defer touch()

		a.toggleDangerLevel(i)
	})
}
