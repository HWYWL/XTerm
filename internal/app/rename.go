package app

import (
	"slices"
	"strings"
	"unicode"

	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A session tab can have a name of its own for this run (Session.name),
// which its row and everything that names the tab show instead of the
// host's title: the user renames it in place, as a file in Finder or
// Explorer, from the row's context menu or with F2 in the session list.
// The name is never saved; closing the tab forgets it.

// renameState is the session row being renamed: its session, nil when
// none, and the text of its field.
type renameState struct {
	s    *Session
	text string
	// fresh is set until the field has shown once: it then takes the
	// focus, with its text selected.
	fresh bool
}

// canRename reports whether s's tab can be renamed: a new tab has no host
// to name it after yet, and a panel row (paneltab.go) is named after its
// session and its tab.
func canRename(s *Session) bool { return !s.isNewTab() && !s.isPanelTab() }

// startRename shows the field in place of the name of s's row.
func (a *App) startRename(s *Session) {
	if !canRename(s) || a.rename.s == s {
		return
	}
	a.rename = renameState{s: s, text: s.label(), fresh: true}
}

// endRename hides the field, giving its session the name typed when keep
// is set.
func (a *App) endRename(keep bool) {
	if keep && a.rename.s != nil {
		a.rename.s.setName(a.rename.text)
	}
	a.rename = renameState{}
}

// renaming reports whether s's row shows the field. A session closed while
// it did shows none again.
func (a *App) renaming(s *Session) bool {
	if a.rename.s != nil && !slices.Contains(a.sessions, a.rename.s) {
		a.rename = renameState{}
	}
	return a.rename.s == s && s != nil
}

// setName names s's tab name for this run, trimmed and on one line: an
// empty name, or the host's title ("Local terminal" for a local
// terminal), gives it back the one it had.
func (s *Session) setName(name string) {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name))
	if s.Host != nil && name == s.Host.Title() || s.isLocal() && name == locales.LocalTerminal() {
		name = ""
	}
	s.name = name
}

// renameMenu is the items of a session row's context menu that rename it.
func (a *App) renameMenu(m *ui.Menu, s *Session) {
	if !canRename(s) {
		return
	}
	m.Item(locales.Rename()).Shortcut(0, ui.KeyF2).OnClick(func() {
		defer touch()

		a.startRename(s)
	})
	if s.name != "" {
		m.Item(locales.ResetName()).OnClick(func() {
			defer touch()
			a.endRename(false)
			s.name = ""
		})
	}
}

// renameKey renames the selected session with F2 while the session list
// has the keyboard focus. The terminal keeps F2 for its programs.
func (a *App) renameKey() {
	if a.rename.s != nil {
		return
	}
	l := a.sessList.list
	if l == nil {
		return
	}
	l.OnShortcut(0, ui.KeyF2, func() {
		defer touch()
		if a.rename.s == nil {
			if s := a.current(); s != nil {
				a.startRename(s)
			}
		}
	})
}

// focusSessionList gives the session list the keyboard again.
func (a *App) focusSessionList() {
	if a.sessList.list != nil {
		a.sessList.list.Focus()
	}
}

// renamedTooltip is the tooltip of the row of a session with a name of its
// own: the host it is a session of, or that it is a local terminal.
func renamedTooltip(s *Session) string {
	if s.isLocal() {
		return locales.LocalTerminal()
	}
	return s.Host.Title() + "\n" + s.Host.Target()
}

// renameField is the field in place of the name of the row being renamed:
// Enter keeps what was typed, and Escape, a click elsewhere or the focus
// moving away goes back to the name it had. It takes the keys the list
// would take (Up, Down, Page Up, Page Down) and the letters it chooses
// rows by; a press in it selects text rather than dragging the row.
func (a *App) renameField(active bool) {
	r := &a.rename
	pad := float32(2)
	attrs := []style.Attr{
		style.Width(style.Fill), style.MinWidth(0), style.Padding(pad, pad*2),
		style.Margin(-pad-1, -pad*2-1), style.Radius(4),
		style.Background(theme.Background), style.BorderWidth(1), style.BorderColor(theme.Accent),
		style.TextColor(theme.Text),
	}
	if active {
		attrs = append(attrs, style.FontWeight(style.Bold))
	}
	in := textInput(&r.text)
	in.Label(locales.Rename())
	in.Style(attrs...)
	for _, k := range []ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyPageUp, ui.KeyPageDown} {
		k := k
		in.OnShortcut(0, k, func() {})
	}
	in.OnShortcut(0, ui.KeyEscape, func() {
		defer touch()
		a.endRename(false)
		a.focusSessionList()
	})
	in.OnSubmit(func() {
		defer touch()
		a.endRename(true)
		a.focusSessionList()
	})
	in.OnPressOutside(func() {
		defer touch()
		a.endRename(false)
	})
	in.OnFocusLeave(func() {
		// The window losing the keyboard leaves the focus on the field,
		// which keeps it; only a move to something else ends renaming.
		if !in.Focused() {
			defer touch()
			a.endRename(false)
		}
	})
	if r.fresh {
		r.fresh = false
		setTextSelection(in, 0, len([]rune(r.text)))
	}
	in.AutoFocus()
}
