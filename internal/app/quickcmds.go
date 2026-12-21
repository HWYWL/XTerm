package app

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Commands tab of the bottom panel is FinalShell's quick command
// panel: the user's groups on the left, the commands of the group chosen
// as buttons on the right, a click on one sending it to the session
// shown. The commands are the same for every host, in quickcommands.json
// (config/quickcommands.go), read the first time the tab shows and
// written, as hosts.json is, on the UI thread as they change.
//
// A command is sent line by line through the command bar's sendLine, as
// if the bar sent each line: in the session's encoding, the folder
// follower told, and each line run kept in the host's history. With
// Enter off the last line goes without its carriage return, typed for
// the user to check; the lines before it still run.
//
// The editor of a command is a window of its own (quickcmds_editor.go).

// quickState is the Commands tab's state.
type quickState struct {
	// store is quickcommands.json's content: nil until read (quick).
	store *config.QuickCommands
	// loadErr is why the file could not be read, shown above the tab
	// until closed. noSave is set when it could not be copied aside
	// either: saving would replace it, so nothing is saved this run.
	loadErr error
	noSave  bool
	saveErr error // why the last save failed, nil once one works

	group  string // the group shown, "" for All
	query  string // the search
	naming *groupNaming
	ed     *quickEditor // the editor window's fields, while it is open
	box    cmdEditor    // the command editor beside the buttons (cmdeditor.go)

	// overGroup and overCmd are the group or command a drag is over,
	// and dragCmd the command being dragged.
	overGroup string
	overCmd   string
	dragCmd   string
}

// groupNaming is the group whose name is being typed in place, in the
// list of groups.
type groupNaming struct {
	id    string // the group renamed; "" for a new one
	text  string
	fresh bool // focus the field, its text selected, as it shows
}

// quickDrag is a command being dragged: onto another to move it there,
// onto a group to move it into it.
type quickDrag struct{ id string }

// quick returns the quick commands, reading quickcommands.json the first
// time. A file that cannot be read gives an empty list; LoadQuickCommands
// copies a broken one aside first, else nothing is saved over it.
func (a *App) quick() *config.QuickCommands {
	q := &a.quickUI
	if q.store == nil {
		var err error
		q.store, err = config.LoadQuickCommands()
		if err != nil {
			var broken *config.BrokenFileError
			q.loadErr, q.noSave = err, !errors.As(err, &broken)
		}
	}
	return q.store
}

// saveQuick writes the quick commands, and redraws the windows that show
// them. It keeps the error for the tab to show, and returns it.
func (a *App) saveQuick() error {
	q := &a.quickUI
	a.redraw()
	if q.noSave {
		return nil // the banner says so
	}
	q.saveErr = config.SaveQuickCommands(q.store)
	return q.saveErr
}

// quickSession is the session the tab belongs to, nil in a new tab,
// and whether it can send now: a session of the send target
// (sendtarget.go) is connected, its own for Current session.
func (a *App) quickSession() (*Session, bool) {
	s := a.connSession()
	if s == nil || s.isNewTab() {
		s = nil
	}
	return s, len(a.sendTargets(s)) > 0
}

// sendQuick sends cmd to the shell of each session of the send target,
// s's for Current session, line by line, as the bar does: each line
// followed by a carriage return, but the last when cmd's Enter is off.
// In the session's row the terminal then has the keyboard, to press
// Enter there or type on.
func (a *App) sendQuick(s *Session, cmd *config.QuickCommand) {
	lines := config.QuickCommandLines(cmd.Text)
	send := func(t *Session) {
		for i, line := range lines {
			a.sendLine(t, line, cmd.Enter || i < len(lines)-1)
		}
	}
	a.sendToTargets(s, send, func() {
		if s != nil && barLive(s) && !a.current().isPanelTab() {
			s.bar.popup, s.bar.toTerm = popupNone, true
		}
	})
	touch()
}

// barLine is the line "Put in the command bar" puts there: the command's
// only line, which the bar can hold; false for none.
func (a *App) barLine(s *Session, cmd *config.QuickCommand) (string, bool) {
	lines := config.QuickCommandLines(cmd.Text)
	if s == nil || !barLive(s) || !a.commandBarOn() || len(lines) != 1 || config.HasControl(lines[0], true) {
		return "", false
	}
	return lines[0], true
}

// putInBar puts line in s's command bar, without sending it, the caret
// at its end and the keyboard in the bar; from a panel row, the
// session's row shows again.
func (a *App) putInBar(s *Session, line string) {
	if p := a.current(); p.isPanelTab() {
		a.backToTerminal(p)
	}
	b := &s.bar
	b.popup = popupNone
	b.text, b.newCaret, b.caretSet, b.focus = line, utf8.RuneCountInString(line), true, true
	touch()
}

// quickPanel is the Commands tab.
func (a *App) quickPanel() {
	q := &a.quickUI
	store := a.quick()
	if store.Group(q.group) == nil {
		q.group = ""
	}
	s, live := a.quickSession()
	tab := ui.Column().Key("quick-commands").Style(style.Grow(1), style.MinHeight(0))
	tab.Children(func() {
		a.quickBanner()
		buttons := func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.quickToolbar(s, live)
				a.quickButtons(store, s, live)
			})
		}
		commands := func(buttons func()) {
			ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
				a.quickGroups(store)
				buttons()
			})
		}
		a.withCmdEditor(tab, s, live, commands, buttons)
	})
}

// quickBanner says why the file could not be read or saved.
func (a *App) quickBanner() {
	q := &a.quickUI
	var msg string
	var broken *config.BrokenFileError
	switch {
	case q.saveErr != nil:
		msg = locales.ErrSaveFailed(q.saveErr.Error())
	case errors.As(q.loadErr, &broken):
		msg = locales.QuickLoadBroken(filepath.Base(broken.Copy))
	case q.loadErr != nil:
		msg = locales.QuickLoadFailed(q.loadErr.Error())
	default:
		return
	}
	ui.Row().Style(style.Gap(8), style.Padding(4, 8), style.Align(style.Center), style.Background(colors.warningBanner)).Children(func() {
		ui.Icon(icons.Get("triangle-alert")).Style(style.FontSize(13), style.NoShrink(true))
		ui.Text(msg).Style(style.Grow(1), style.MinWidth(0))
		// The file not saved over stays said, as long as it is so.
		if !(q.saveErr == nil && q.noSave) {
			widgets.IconButton("x", locales.Close()).Style(style.Width(20), style.Height(20)).OnClick(func() {
				defer touch()
				if q.saveErr != nil {
					q.saveErr = nil
				} else {
					q.loadErr = nil
				}
			})
		}
	})
}

// quickGroupsWidth is the width of the list of groups, in DIPs.
const quickGroupsWidth = 170

// quickGroups is the list of groups at the tab's left: All, the user's
// groups, and New group.
func (a *App) quickGroups(store *config.QuickCommands) {
	q := &a.quickUI
	ui.Column().Style(style.Width(quickGroupsWidth), style.NoShrink(true), style.BorderColor(colors.line), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		scrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(6), style.Gap(2)).Children(func() {
			a.quickGroupRow(store, nil)
			for _, g := range store.Groups {
				a.quickGroupRow(store, g)
			}
			if q.naming != nil && q.naming.id == "" {
				a.groupNameField()
				return
			}
			add := ui.Row().Key("new-group").Style(style.Gap(4), style.Padding(6, 8), style.Align(style.Center), style.Cursor(style.CursorPointer), style.TextColor(theme.Accent)).Children(func() {
				ui.Icon(icons.Get("plus")).Style(style.FontSize(13))
				ui.Text(locales.QuickNewGroup()).Style(style.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes q.naming, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			add.OnClick(func() {
				defer touch()

				q.naming = &groupNaming{text: locales.QuickNewGroup(), fresh: true}
			})
		})
	})
}

// quickGroupRow is the row of g, or of All for nil: a click shows its
// commands, a command dropped on a group moves into it, and a group's
// context menu renames or deletes it.
func (a *App) quickGroupRow(store *config.QuickCommands, g *config.QuickGroup) {
	q := &a.quickUI
	id, name, count := "", locales.QuickAll(), len(store.Commands)
	if g != nil {
		id, name, count = g.ID, g.Name, len(store.InGroup(g.ID))
		if q.naming != nil && q.naming.id == id {
			a.groupNameField()
			return
		}
	}
	on := q.group == id
	rowAttrs := []style.Attr{style.Gap(6), style.Padding(5, 8), style.Radius(5), style.Align(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(style.Transparent)}
	if on {
		rowAttrs = append(rowAttrs, style.Background(theme.Selection), style.TextColor(theme.Accent))
	} else {
		rowAttrs = append(rowAttrs, style.Hover(style.Background(theme.SurfaceHover)))
	}
	if g != nil && q.overGroup == g.ID {
		rowAttrs = append(rowAttrs, style.BorderWidth(1), style.BorderColor(theme.Accent))
	}
	row := ui.Row().Key("group-" + id).Style(rowAttrs...).Label(name)
	if g != nil {
		row.OnDragOver(func(_ quickDrag, over bool) {
			if over {
				if q.overGroup != g.ID {
					q.overGroup = g.ID
					touch()
				}
				return
			}
			if q.overGroup == g.ID {
				q.overGroup = ""
				touch()
			}
		})
		row.OnDrop(func(d quickDrag, _ ui.Point) {
			defer touch()

			q.overGroup = ""
			if cmd := store.Command(d.id); cmd != nil && cmd.Group != g.ID {
				cmd.Group = g.ID
				a.saveQuick()
			}
		})
		row.ContextMenu(func(m *ui.Menu) {
			// TODO(mygo 1.0): this handler changes q.naming, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(locales.Rename()).OnClick(func() {
				defer touch()

				q.naming = &groupNaming{id: g.ID, text: g.Name, fresh: true}
			})
			m.Separator()
			m.Item(locales.Delete()).Danger().OnClick(func() {
				defer touch()

				a.askDeleteGroup(g)
			})
		})
	}
	row.Children(func() {
		textAttrs := []style.Attr{style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)}
		if on {
			textAttrs = append(textAttrs, style.FontWeight(style.Bold))
		}
		ui.Text(name).Style(textAttrs...)
		ui.Text(strconv.Itoa(count)).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.NoShrink(true))
	})
	row.OnClick(func() {
		defer touch()

		q.group = id
	})
}

// groupNameField is the field in place of a group's name, or of New
// group: Enter, or the focus going elsewhere, keeps the name typed, and
// Escape gives it up. An empty name keeps none.
func (a *App) groupNameField() {
	n := a.quickUI.naming
	if n == nil {
		return
	}
	field := textInput(&n.text)
	field.Key("group-name")
	field.Style(style.Width(style.Fill), style.MinWidth(0))
	field.Label(locales.QuickGroupName())
	field.OnSubmit(func() {
		defer touch()
		a.endGroupNaming(true)
	})
	in := field.Element
	in.OnShortcut(0, ui.KeyEscape, func() {
		defer touch()
		a.endGroupNaming(false)
	})
	in.OnPressOutside(func() {
		defer touch()
		a.endGroupNaming(true)
	})
	in.OnFocusLeave(func() {
		defer touch()
		a.endGroupNaming(true)
	})
	if n.fresh {
		n.fresh = false
		field.AutoFocus()
		setTextSelection(field, 0, utf8.RuneCountInString(n.text))
	}
}

// endGroupNaming hides the group name field, adding the group or
// renaming it when keep is set.
func (a *App) endGroupNaming(keep bool) {
	q := &a.quickUI
	n := q.naming
	if n == nil {
		return
	}
	q.naming = nil
	name := oneLine(n.text)
	if !keep || name == "" {
		return
	}
	store := a.quick()
	if n.id == "" {
		q.group = store.AddGroup(name).ID
	} else if g := store.Group(n.id); g != nil && g.Name != name {
		g.Name = name
	} else {
		return
	}
	a.saveQuick()
}

// oneLine is s trimmed, its control characters as blanks.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
}

// askDeleteGroup asks, then deletes g; its commands stay, in no group.
func (a *App) askDeleteGroup(g *config.QuickGroup) {
	q := Confirmation{
		Title:   locales.AppTitle(),
		Message: locales.QuickDeleteGroupTitle(g.Name),
		Detail:  locales.QuickDeleteGroupDetail(),
		OK:      locales.Delete(),
		Cancel:  locales.Cancel(),
	}
	id := g.ID
	go func() {
		if a.plat.Confirm(q) {
			a.post(func() {
				if a.quick().RemoveGroup(id) {
					a.saveQuick()
				}
			})
		}
	}()
}

// askDeleteQuick asks, then deletes cmd.
func (a *App) askDeleteQuick(cmd *config.QuickCommand) {
	q := Confirmation{
		Title:   locales.AppTitle(),
		Message: locales.QuickDeleteTitle(cmd.Title()),
		Detail:  locales.QuickDeleteDetail(),
		OK:      locales.Delete(),
		Cancel:  locales.Cancel(),
	}
	id := cmd.ID
	go func() {
		if a.plat.Confirm(q) {
			a.post(func() {
				if a.quick().RemoveCommand(id) {
					a.saveQuick()
				}
			})
		}
	}()
}

// quickToolbar is the row above the buttons: New command, the command
// editor's toggle, why the buttons are disabled, Send to and the search.
func (a *App) quickToolbar(s *Session, live bool) {
	// Narrow, as in the right column or beside the command editor, it
	// wraps: Send to and the search go to a row of their own, at its end.
	// While the command editor shows, Send to is the one by its Send.
	ui.Row().Style(style.Padding(6, 8), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		add := ui.Button("").Label(locales.QuickNewCommand()).Style(style.NoShrink(true)).Children(func() {
			ui.Icon(icons.Get("plus")).Style(style.FontSize(13))
			ui.Text(locales.QuickNewCommand()).Style(style.SingleLine(true))
		})
		add.OnClick(func() {
			defer touch()

			a.newQuickCommand()
		})
		a.cmdEditorToggle()
		if !live && s != nil {
			widgets.Muted(locales.QuickOffline()).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
		}
		ui.Row().Style(style.Grow(1), style.Basis(searchMinWidth), style.MinWidth(0), style.Gap(8), style.Wrap(true), style.Justify(style.End), style.Align(style.Center)).Children(func() {
			// Beside the command editor the search has little room: its
			// placeholder is the short one, which fits its least width.
			placeholder := locales.QuickSearch()
			if a.quickUI.box.shown {
				placeholder = locales.QuickSearchShort()
			} else {
				a.quickTarget("quick")
			}
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.quickUI.query in a *ui.Signal and pass it
			searchField(&a.quickUI.query).Placeholder(placeholder).Label(locales.QuickSearch()).Style(style.Basis(220), style.Shrink(1), style.MinWidth(searchMinWidth))
		})
	})
}

// searchMinWidth is the least width of the toolbar's search, in DIPs.
const searchMinWidth = 100

// shownQuick are the commands the buttons show: the group's, or every
// one under All, that the search finds in their names or their text,
// ignoring case.
func (a *App) shownQuick(store *config.QuickCommands) []*config.QuickCommand {
	cmds := store.InGroup(a.quickUI.group)
	query := strings.ToLower(strings.TrimSpace(a.quickUI.query))
	if query == "" {
		return cmds
	}
	var out []*config.QuickCommand
	for _, c := range cmds {
		if strings.Contains(strings.ToLower(c.Title()), query) || strings.Contains(strings.ToLower(c.Text), query) {
			out = append(out, c)
		}
	}
	return out
}

// quickButtons are the commands shown, as buttons in rows that wrap. A
// command dropped on another takes its place; dropped after the last, it
// goes to the end.
func (a *App) quickButtons(store *config.QuickCommands, s *Session, live bool) {
	q := &a.quickUI
	cmds := a.shownQuick(store)
	area := scrollView().Key("quick-buttons").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Row().Style(style.Wrap(true), style.Gap(6), style.Padding(2, 8, 8, 8)).Children(func() {
			for _, cmd := range cmds {
				a.quickButton(store, s, live, cmd)
			}
		})
		if len(cmds) == 0 {
			msg := locales.QuickNoneInGroup()
			switch {
			case len(store.Commands) == 0:
				msg = locales.QuickNone()
			case strings.TrimSpace(a.quickUI.query) != "":
				msg = locales.QuickNoMatches()
			}
			widgets.Muted(msg).Style(style.Padding(4, 10))
		}
	})
	area.OnDrop(func(d quickDrag, _ ui.Point) {
		defer touch()

		q.overCmd = ""
		if store.MoveCommand(d.id, "") {
			a.saveQuick()
		}
	})
}

// quickButton is cmd's button: its name and, in gray, its one line, or
// how many lines it has. A click sends it; it drags, and takes a command
// dropped on it; its context menu has the rest.
func (a *App) quickButton(store *config.QuickCommands, s *Session, live bool, cmd *config.QuickCommand) {
	q := &a.quickUI
	lines := config.QuickCommandLines(cmd.Text)
	title := cmd.Title()
	attrs := []style.Attr{style.MaxWidth(420), style.MinWidth(0), style.BorderWidth(1), style.BorderColor(theme.Border)}
	switch {
	case q.dragCmd == cmd.ID:
		attrs = append(attrs, style.Opacity(0.4))
	case !live:
		attrs = append(attrs, style.Opacity(0.5))
	}
	if q.overCmd == cmd.ID {
		attrs = append(attrs, style.BorderWidth(1), style.BorderColor(theme.Accent))
	}
	btn := ui.Button("").Key(cmd.ID).Label(title).Tooltip(cmd.Text).AccessDisabled(!live).
		Style(attrs...).Drag(quickDrag{cmd.ID})
	btn.OnDragging(func(dragging bool) {
		defer touch()
		if dragging {
			q.dragCmd = cmd.ID
		} else if q.dragCmd == cmd.ID {
			q.dragCmd = ""
		}
	})
	btn.OnDragOver(func(_ quickDrag, over bool) {
		if over {
			if q.overCmd != cmd.ID {
				q.overCmd = cmd.ID
				touch()
			}
			return
		}
		if q.overCmd == cmd.ID {
			q.overCmd = ""
			touch()
		}
	})
	btn.Children(func() {
		ui.Text(title).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case len(lines) > 1:
			ui.Text(locales.QuickLines(len(lines))).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.Padding(0, 4), style.BorderWidth(1), style.BorderColor(theme.Border), style.Radius(3), style.SingleLine(true), style.NoShrink(true))
		case len(lines) == 1 && strings.TrimSpace(cmd.Name) != "":
			ui.Text(strings.TrimSpace(lines[0])).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(theme.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
		}
	})
	btn.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.QuickSend()).Disabled(!live).OnClick(func() {
			defer touch()

			a.sendQuick(s, cmd)
		})
		line, ok := a.barLine(s, cmd)
		m.Item(locales.QuickPutInBar()).Disabled(!ok).OnClick(func() {
			defer touch()

			a.putInBar(s, line)
		})
		m.Separator()
		m.Item(locales.QuickEdit()).OnClick(func() {
			defer touch()

			a.editQuickCommand(cmd)
		})
		m.Item(locales.QuickDuplicate()).OnClick(func() {
			defer touch()

			dup := *cmd
			if n := strings.TrimSpace(cmd.Name); n != "" {
				dup.Name = locales.QuickCopyName(n)
			}
			store.AddCommand(&dup, cmd.ID)
			a.saveQuick()
		})
		m.Submenu(locales.QuickMoveTo(), func(m *ui.Menu) {
			to := func(group string) {
				if cmd.Group != group {
					cmd.Group = group
					a.saveQuick()
				}
			}
			m.Item(locales.QuickNoGroup()).ID("no-group").Radio(store.Group(cmd.Group) == nil).OnClick(func() {
				defer touch()

				to("")
			})
			for _, g := range store.Groups {
				m.Item(g.Name).ID("group-" + g.ID).Radio(cmd.Group == g.ID).OnClick(func() {
					defer touch()

					to(g.ID)
				})
			}
		})
		m.Separator()
		m.Item(locales.Delete()).Danger().OnClick(func() {
			defer touch()

			a.askDeleteQuick(cmd)
		})
	})
	btn.OnDrop(func(d quickDrag, _ ui.Point) {
		defer touch()

		q.overCmd = ""
		if store.MoveCommand(d.id, cmd.ID) {
			a.saveQuick()
		}
	})
	btn.OnClick(func() {
		defer touch()
		if live {
			a.sendQuick(s, cmd)
		}
	})
}
