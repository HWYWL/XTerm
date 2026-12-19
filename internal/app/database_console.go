package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// databaseArea is a database tab: the schema browser, the query tabs, the
// SQL editor and the result grid, with the assistant under them when it
// is open.
func (a *App) databaseArea(s *Session) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.status != statusConnected || (s.db == nil && s.dbState.mongo == nil) {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Padding(16), mygostyle.Gap(8)).Children(func() {
			widgets.Muted(s.statusText())
			if s.err != nil {
				ui.Text(s.err.Error()).Style(mygostyle.TextColor(theme.Danger)).Selectable()
			}
		})
		return
	}
	a.databaseConsole(s)
}

// databaseConsole is the schema browser beside the query tabs, the editor
// and the result grid, with the assistant's panel under them.
func (a *App) databaseConsole(s *Session) {
	st := &s.dbState
	s.databaseStateInit()
	a.saveDBQueriesAtRest(s)
	workspace := func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0), mygostyle.Gap(cardGap)).Children(func() {
			a.databaseSidebar(s)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
				a.dbQueryTabs(s)
				// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep st.pct in a *ui.Signal and pass it
				splitPanes(&st.pct, true, true, func() {
					a.dbEditor(s)
				}, func() {
					a.dbResult(s)
				}).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0))
			})
		})
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Padding(cardGap)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.aiOpen {
			// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep st.aiPct in a *ui.Signal and pass it
			// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
			splitPanes(&st.aiPct, true, true, workspace, func() {
				a.dbAIDock(s)
			}).Reset(68).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
			return
		}
		workspace()
	})
}

// dbAIDock is the assistant under the console, as SSH's bottom panel.
func (a *App) dbAIDock(s *Session) {
	cardInset(4, mygostyle.Color{}, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0)).Children(func() {
			ui.Row().Style(mygostyle.Height(33), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
				tab := ui.Row().Style(mygostyle.Height(23), mygostyle.Padding(0, 9), mygostyle.Gap(5), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.Background(theme.SurfaceHover))
				tab.Children(func() {
					ui.Icon(icons.Get("sparkles")).Style(mygostyle.FontSize(12), mygostyle.TextColor(theme.Accent))
					ui.Text(locales.Ai()).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(theme.Text))
				})
				ui.Spacer()
				// TODO(mygo 1.0): this handler changes s.dbState.aiOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				widgets.IconButton("x", locales.Close()).OnClick(func() {
					defer touch()

					s.dbState.aiOpen = false
				})
			})
			a.aiPanel()
		})
	})
}

// databaseSidebar is the 数据源 pane: the connection's schema, searchable,
// with a table's columns under it.
func (a *App) databaseSidebar(s *Session) {
	ui.Column().Style(mygostyle.Width(268), mygostyle.MinWidth(220), mygostyle.Height(mygostyle.Fill)).Children(func() {
		cardInset(0, mygostyle.Color{}, func() { a.databaseSidebarBody(s) })
	})
}

// databaseSidebarBody is the sidebar's content in its card.
func (a *App) databaseSidebarBody(s *Session) {
	st := &s.dbState
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(colors.sidebar)).Children(func() {
		ui.Row().Style(mygostyle.Height(34), mygostyle.Padding(0, 8, 0, 12), mygostyle.Align(mygostyle.Center), mygostyle.Grow(0), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(locales.DatabaseSources()).Style(mygostyle.FontSize(11), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(theme.TextMuted), mygostyle.Grow(1))
			widgets.IconButton("plus", locales.DatabaseNewConnection()).OnClick(func() {
				defer touch()

				a.newDatabaseConnection()
			})
			widgets.IconButton("refresh-cw", locales.DatabaseReload()).OnClick(func() {
				defer touch()

				a.dbReload(s)
			})
		})
		ui.Box().Style(mygostyle.Padding(6, 8, 7, 8)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep st.search in a *ui.Signal and pass it
			searchField(&st.search).Placeholder(locales.DatabaseSearch()).Style(mygostyle.Width(mygostyle.Fill))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.selectErr != "" {
			ui.Text(st.selectErr).Style(mygostyle.FontSize(10), mygostyle.TextColor(theme.Danger), mygostyle.Padding(0, 10))
		}
		scrollView().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Children(func() {
			ui.Column().Style(mygostyle.Gap(1), mygostyle.Padding(0, 0, 14, 0)).Children(func() {
				a.dbTree(s)
			})
		})
	})
}

// dbTree is the schema tree: the connection, its database, the groups of
// objects and the objects themselves.
func (a *App) dbTree(s *Session) {
	st := &s.dbState
	if !st.loaded {
		widgets.Muted(locales.DatabaseLoading()).Style(mygostyle.FontSize(11), mygostyle.Padding(6, 12))
		return
	}
	root := s.dbCurrentDatabase()
	if root == "" {
		root = locales.DatabaseDefault()
	}
	a.dbConnectionRow(s)
	if !st.rootOpen {
		return
	}
	dbTreeGroup(&st.dbOpen, 1, "database", mygostyle.Hex("#8fbcbb"), root, -1, true, false)
	if !st.dbOpen {
		return
	}
	// Presto's catalog holds schemas, each with its own tables and views.
	if len(st.schemas) > 0 {
		a.dbSchemaTree(s)
		return
	}

	tables := dbFiltered(st.tables, st.search)
	dbTreeGroup(&st.tablesOpen, 2, "folder", folderColor, locales.DatabaseTables(), len(tables), true, false)
	if st.tablesOpen {
		for _, table := range tables {
			a.dbTableNode(s, table, 3)
		}
		if len(tables) == 0 {
			dbTreeMuted(3, locales.DatabaseNoTables())
		}
	}

	views := dbFiltered(st.views, st.search)
	dbTreeGroup(&st.viewsOpen, 2, "eye", mygostyle.Hex("#b48ead"), locales.DatabaseViews(), len(views), true, false)
	if st.viewsOpen {
		for _, view := range views {
			dbTreeItem(3, "eye", mygostyle.Hex("#b48ead"), view, func() { a.dbOpenView(s, view) },
				func(m *ui.Menu) { a.dbViewMenu(m, s, view) })
		}
	}

	routines := dbFiltered(st.procedures, st.search)
	dbTreeGroup(&st.routinesOpen, 2, "braces", mygostyle.Hex("#c9a86a"), locales.DatabaseStoredProcedures(), len(routines), true, false)
	if st.routinesOpen {
		for _, routine := range routines {
			dbTreeItem(3, "braces", mygostyle.Hex("#c9a86a"), routine, func() {
				a.dbOpenRoutine(s, routine)
			}, func(m *ui.Menu) { a.dbRoutineMenu(m, s, routine) })
		}
	}

	users := dbFiltered(st.users, st.search)
	dbTreeGroup(&st.usersOpen, 2, "key-round", mygostyle.Hex("#c9a86a"), locales.DatabaseUsers(), len(users), true, false)
	if st.usersOpen {
		for _, user := range users {
			dbTreeItem(3, "key-round", mygostyle.Hex("#c9a86a"), user, nil, nil)
		}
	}
}

// dbSchemaTree is the tree under a Presto catalog: its schemas, and each
// schema's tables and views.
func (a *App) dbSchemaTree(s *Session) {
	st := &s.dbState
	query := strings.ToLower(strings.TrimSpace(st.search))
	for _, schema := range st.schemas {
		tables, views := st.schemaTables[schema], st.schemaViews[schema]
		matches := query != "" && strings.Contains(strings.ToLower(schema), query)
		if query != "" && !matches {
			tables, views = dbFiltered(tables, st.search), dbFiltered(views, st.search)
		}
		if query != "" && !matches && len(tables) == 0 && len(views) == 0 {
			continue
		}
		open := st.schemaOpen[schema]
		dbTreeGroup(&open, 2, "database", mygostyle.Hex("#8fbcbb"), schema, len(tables)+len(views), true, false)
		st.schemaOpen[schema] = open
		if !open {
			continue
		}

		tablesOpen, ok := st.schemaTablesOpen[schema]
		if !ok {
			tablesOpen = true
		}
		dbTreeGroup(&tablesOpen, 3, "folder", folderColor, locales.DatabaseTables(), len(tables), true, false)
		st.schemaTablesOpen[schema] = tablesOpen
		if tablesOpen {
			for _, table := range tables {
				a.dbTableNode(s, schema+"."+table, 4)
			}
			if len(tables) == 0 {
				dbTreeMuted(4, locales.DatabaseNoTables())
			}
		}

		if len(views) == 0 {
			continue
		}
		viewsOpen, ok := st.schemaViewsOpen[schema]
		if !ok {
			viewsOpen = true
		}
		dbTreeGroup(&viewsOpen, 3, "eye", mygostyle.Hex("#b48ead"), locales.DatabaseViews(), len(views), true, false)
		st.schemaViewsOpen[schema] = viewsOpen
		if viewsOpen {
			for _, view := range views {
				name := schema + "." + view
				dbTreeItem(4, "eye", mygostyle.Hex("#b48ead"), name, func() { a.dbOpenView(s, name) },
					func(m *ui.Menu) { a.dbViewMenu(m, s, name) })
			}
		}
	}
}

// dbTableNode is a table in the tree: its chevron opens its columns, and
// its name runs a SELECT of it.
func (a *App) dbTableNode(s *Session, table string, indent int) {
	st := &s.dbState
	info := st.tableColumns[table]
	open := st.expanded[table]
	if st.search != "" && info != nil && info.loaded {
		open = open || len(dbFilterColumns(info.cols, st.search)) > 0
	}
	row := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 10, 0, 6), mygostyle.Radius(4), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(table)
	selected := st.activeTable == table
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := row.Hovered()
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.26))
	case hovered:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.14))
	}
	toggled := false
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selected {
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Width(2), mygostyle.Background(theme.Accent))
		} else if hovered {
			// TODO(mygo 1.0): .Background(theme.Accent.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Width(2), mygostyle.Background(theme.Accent.Alpha(0.55)))
		}
		dbTreeIndent(indent)
		ch := ui.Box().Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if ch.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			ch.Background(theme.Text.Alpha(0.08))
		}
		ch.Children(func() {
			name := "chevron-right"
			if open {
				name = "chevron-down"
			}
			ui.Icon(icons.Get(name)).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted))
		})
		// TODO(mygo 1.0): this handler changes toggled, st.expanded[table], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ch.OnClick(func() {
			defer touch()

			toggled = true
			st.expanded[table] = !open
			if !open {
				a.dbLoadColumns(s, table)
			}
		})
		ui.Icon(icons.Get("table")).Style(mygostyle.FontSize(11), mygostyle.TextColor(theme.Accent), mygostyle.NoShrink(true))
		ui.Text(table).Style(mygostyle.Font("monospace"), mygostyle.FontSize(11), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.TextColor(theme.Text))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row.Clicked() && !toggled {
		a.dbOpenTable(s, table)
	}
	if !open {
		return
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case info == nil || info.loading:
		dbTreeMuted(indent+1, locales.DatabaseLoading())
	case info.err != "":
		ui.Text(info.err).Style(mygostyle.FontSize(10), mygostyle.TextColor(theme.Danger), mygostyle.Padding(0, 12))
	default:
		cols := info.cols
		if st.search != "" {
			cols = dbFilterColumns(cols, st.search)
		}
		for _, col := range cols {
			dbColumnNode(indent+1, col)
		}
	}
}

// dbColumnNode is a column under its table: its name, its type, and its
// primary key badge.
func dbColumnNode(indent int, col dbColumn) {
	ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, 10, 0, 6), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).Children(func() {
		dbTreeIndent(indent)
		ui.Box().Style(mygostyle.Width(14), mygostyle.NoShrink(true))
		if col.pk {
			ui.Icon(icons.Get("key-round")).Style(mygostyle.FontSize(10), mygostyle.TextColor(dbPKColor), mygostyle.NoShrink(true))
		} else {
			ui.Icon(icons.Get("hash")).Style(mygostyle.FontSize(10), mygostyle.TextColor(theme.TextMuted), mygostyle.NoShrink(true))
		}
		ui.Text(col.name).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.TextColor(theme.TextMuted))
		if col.pk {
			ui.Text("PK").Style(mygostyle.FontSize(8.5), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(dbPKColor), mygostyle.BorderWidth(1), mygostyle.BorderColor(dbPKColor.Alpha(0.6)), mygostyle.Radius(2), mygostyle.Padding(0, 2), mygostyle.NoShrink(true))
		}
		if col.typ != "" {
			ui.Text(col.typ).Style(mygostyle.Font("monospace"), mygostyle.FontSize(9.5), mygostyle.TextColor(theme.TextMuted), mygostyle.NoShrink(true))
		}
	})
}

// dbConnectionRow is the tree's root: the connection, the database
// picker of the databases the server offers, and its live dot.
func (a *App) dbConnectionRow(s *Session) {
	st := &s.dbState
	row := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 10, 0, 6), mygostyle.Radius(4), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).
		Role(ui.RoleButton).Label(s.Host.Title())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.10))
	}
	row.Children(func() {
		caret := ui.Box().Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if caret.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			caret.Background(theme.Text.Alpha(0.08))
		}
		caret.Children(func() {
			name := "chevron-right"
			if st.rootOpen {
				name = "chevron-down"
			}
			ui.Icon(icons.Get(name)).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted))
		})
		// TODO(mygo 1.0): this handler changes st.rootOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		caret.OnClick(func() {
			defer touch()

			st.rootOpen = !st.rootOpen
		})
		a.hostIcon(s.Host, 12, theme.Text)
		ui.Text(s.Host.Title()).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0))
		if st.loaded || st.switching {
			a.dbDatabasePicker(s)
		}
		ui.Box().Style(mygostyle.Width(5), mygostyle.Height(5), mygostyle.Radius(3), mygostyle.Background(theme.Success), mygostyle.NoShrink(true))
	})
}

// dbDatabasePicker selects one of the server's databases, checking the
// one the console shows.
func (a *App) dbDatabasePicker(s *Session) {
	st := &s.dbState
	label := s.dbCurrentDatabase()
	if label == "" {
		label = locales.DatabaseDefault()
	}
	// TODO(mygo 1.0): .Background(theme.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	p := ui.Row().Style(mygostyle.Height(20), mygostyle.Padding(0, 6), mygostyle.Gap(4), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Background(theme.Text.Alpha(0.05)), mygostyle.BorderWidth(1), mygostyle.BorderColor(colors.line), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(locales.DatabaseSelect()).Tooltip(locales.DatabaseSelect())

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if st.switching {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		p.Style(ui.LiveOpacity(0.6))
	} else if p.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		p.Background(theme.SurfaceHover)
	}
	p.Children(func() {
		ui.Text(label).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.MaxWidth(110), mygostyle.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.switching {
			ui.Spinner().Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted))
		} else {
			ui.Icon(icons.Get("chevron-down")).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted))
		}
	})
	if st.switching {
		return
	}
	p.Menu(func(m *ui.Menu) {
		if len(st.databases) == 0 {
			m.Item(locales.DatabaseNoDatabases()).Disabled(true)
			return
		}
		current := s.dbCurrentDatabase()
		for _, name := range st.databases {
			m.Item(name).Checked(name == current).OnClick(func() {
				defer touch()

				a.dbUseDatabase(s, name)
			})
		}
	})
}

// dbTreeGroup is a collapsible row of the schema tree with an icon, a
// label and a count.
func dbTreeGroup(open *bool, indent int, icon string, color mygostyle.Color, label string, count int, expandable, live bool) {
	row := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 10, 0, 6), mygostyle.Radius(4), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).
		Role(ui.RoleButton).Label(label)
	if expandable {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		row.Cursor(mygostyle.CursorPointer)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.10))
	}
	row.Children(func() {
		dbTreeIndent(indent)
		if expandable {
			name := "chevron-right"
			if *open {
				name = "chevron-down"
			}
			ui.Icon(icons.Get(name)).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted), mygostyle.NoShrink(true))
		} else {
			ui.Box().Style(mygostyle.Width(9), mygostyle.NoShrink(true))
		}
		ui.Icon(icons.Get(icon)).Style(mygostyle.FontSize(12), mygostyle.TextColor(color), mygostyle.NoShrink(true))
		ui.Text(label).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0))
		if count >= 0 {
			// TODO(mygo 1.0): .Background(theme.Text.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strconv.Itoa(count)).Style(mygostyle.FontSize(9.5), mygostyle.TextColor(theme.TextMuted), mygostyle.Background(theme.Text.Alpha(0.06)), mygostyle.Radius(3), mygostyle.Padding(0, 4), mygostyle.NoShrink(true))
		}
		if live {
			ui.Box().Style(mygostyle.Width(5), mygostyle.Height(5), mygostyle.Radius(3), mygostyle.Background(theme.Success), mygostyle.NoShrink(true))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if expandable && row.Clicked() {
		*open = !*open
	}
}

// dbTreeItem is a leaf of the tree, as a view or a routine.
func dbTreeItem(indent int, icon string, color mygostyle.Color, label string, open func(), menu func(*ui.Menu)) {
	row := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 10, 0, 6), mygostyle.Radius(4), mygostyle.Gap(5), mygostyle.Align(mygostyle.Center)).
		Role(ui.RoleButton).Label(label)
	if open != nil {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		row.Cursor(mygostyle.CursorPointer)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.14))
	}
	if menu != nil {
		row.ContextMenu(menu)
	}
	row.Children(func() {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if row.Hovered() {
			// TODO(mygo 1.0): .Background(theme.Accent.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Width(2), mygostyle.Background(theme.Accent.Alpha(0.55)))
		}
		dbTreeIndent(indent)
		ui.Box().Style(mygostyle.Width(9), mygostyle.NoShrink(true))
		ui.Icon(icons.Get(icon)).Style(mygostyle.FontSize(11), mygostyle.TextColor(color), mygostyle.NoShrink(true))
		ui.Text(label).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Grow(1), mygostyle.MinWidth(0))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if open != nil && row.Clicked() {
		open()
	}
}

// dbTreeMuted is a tree's note, as that a table's columns load.
func dbTreeMuted(indent int, text string) {
	ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, 10, 0, 6)).Children(func() {
		dbTreeIndent(indent)
		ui.Box().Style(mygostyle.Width(9), mygostyle.NoShrink(true))
		ui.Text(text).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(theme.TextMuted), mygostyle.SingleLine(true))
	})
}

func dbTreeIndent(indent int) {
	ui.Box().Style(mygostyle.Width(float32(indent*12)), mygostyle.NoShrink(true))
}

// dbFiltered keeps the names containing query, case-insensitively.
func dbFiltered(names []string, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return names
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if strings.Contains(strings.ToLower(name), query) {
			out = append(out, name)
		}
	}
	return out
}

func dbFilterColumns(cols []dbColumn, query string) []dbColumn {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return cols
	}
	out := make([]dbColumn, 0, len(cols))
	for _, col := range cols {
		if strings.Contains(strings.ToLower(col.name), query) {
			out = append(out, col)
		}
	}
	return out
}

// dbQueryTabs is the row of query tabs over the editor.
func (a *App) dbQueryTabs(s *Session) {
	st := &s.dbState
	ui.Column().Style(mygostyle.Grow(0), mygostyle.NoShrink(true), mygostyle.Padding(0, 4, 4, 4)).Children(func() {
		ui.Row().Style(mygostyle.Height(34), mygostyle.Radius(10), mygostyle.Overflow(mygostyle.Clip), mygostyle.Background(colors.sidebar), mygostyle.BorderWidth(1), mygostyle.BorderColor(colors.line), mygostyle.Padding(0, 6, 0, 6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, q := range st.queries {
				active := i == st.active
				tab := ui.Row().Style(mygostyle.Height(27), mygostyle.Padding(0, 6), mygostyle.Gap(5), mygostyle.Radius(5), mygostyle.Align(mygostyle.Center), mygostyle.MaxWidth(220), mygostyle.MinWidth(0), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(q.name)
				closed := false
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case active:
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					tab.Background(theme.Background).BorderWidth(1, 1, 0, 1).BorderColor(colors.line)
				case tab.Hovered():
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					tab.Background(theme.SurfaceHover)
				}
				tab.Children(func() {
					ui.Icon(icons.Get("square-terminal")).Style(mygostyle.FontSize(12), mygostyle.NoShrink(true), mygostyle.TextColor(theme.Accent))
					ui.Text(q.name).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Shrink(1), mygostyle.MinWidth(0))
					closeBox := ui.Box().Style(mygostyle.Width(16), mygostyle.Height(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(3), mygostyle.NoShrink(true)).
						Role(ui.RoleButton).Label(locales.DatabaseCloseQuery()).Tooltip(locales.DatabaseCloseQuery())
					// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
					closeBox.Cursor(mygostyle.CursorPointer)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if closeBox.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						closeBox.Background(theme.Text.Alpha(0.10))
					}
					closeBox.Children(func() {
						ui.Icon(icons.Get("x")).Style(mygostyle.FontSize(10), mygostyle.TextColor(theme.TextMuted))
					})
					// TODO(mygo 1.0): this handler changes closed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					closeBox.OnClick(func() {
						defer touch()

						closed = true
						a.dbCloseQuery(s, i)
					})
				})
				tab.ContextMenu(func(m *ui.Menu) {
					// TODO(mygo 1.0): this handler changes st.active, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					m.Item(locales.DatabaseRun()).Disabled(q.busy || s.db == nil).OnClick(func() {
						defer touch()

						st.active = i
						a.dbRun(s)
					})
					m.Separator()
					m.Item(locales.DatabaseCloseQuery()).OnClick(func() {
						defer touch()

						a.dbCloseQuery(s, i)
					})
					m.Item(locales.CloseOtherTabs()).Disabled(len(st.queries) == 1).OnClick(func() {
						defer touch()

						a.dbCloseOtherQueries(s, i)
					})
					m.Item(locales.CloseAllTabs()).OnClick(func() {
						defer touch()

						a.dbCloseAllQueries(s)
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if !closed && tab.Clicked() {
					st.active = i
					st.resultTab = 0
					st.resetGridSelection(st.queries[i].row)
				}
			}
			plus := ui.Box().Style(mygostyle.Width(26), mygostyle.Height(26), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(4), mygostyle.NoShrink(true), mygostyle.Margin(2, 0, 0, 2), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(locales.DatabaseNewQuery()).Tooltip(locales.DatabaseNewQuery())

			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if plus.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				plus.Background(theme.Text.Alpha(0.07))
			}
			plus.Children(func() {
				ui.Icon(icons.Get("plus")).Style(mygostyle.FontSize(13), mygostyle.TextColor(theme.TextMuted))
			})
			plus.OnClick(func() {
				defer touch()

				a.dbAddQuery(s)
			})
		})
	})
}

// dbEditor is the card of run controls over the SQL editor.
func (a *App) dbEditor(s *Session) {
	c := ui.Current()
	st := &s.dbState
	q := st.currentQuery()
	if q == nil {
		return
	}
	cardInset(4, mygostyle.Color{}, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0)).Children(func() {
			ui.Row().Style(mygostyle.Height(34), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
				if dbRunButton(q.busy) {
					a.dbRun(s)
				}
				if dbToolButton("stop", "", locales.DatabaseStop(), q.busy) {
					if q.cancel != nil {
						q.cancel()
					}
				}
				if st.mongo == nil {
					dbToolSeparator()
					if dbToolButton("wrap-text", locales.DatabaseFormat(), "", !q.busy) {
						q.code.Buffer.Set(formatSQL(q.code.Buffer.String()))
					}
					if dbToolButton("columns-2", locales.DatabaseExplain(), "", !q.busy) {
						a.dbExplain(s)
					}
					if q.object != nil && dbToolButton("save", locales.Save(), "", !q.busy) {
						a.dbSaveObject(s, q)
					}
				}
				ui.Spacer()
				if st.gridWidth == 0 || st.gridWidth >= 620 {
					dbStatementBadge(q)
				}
			})
			q.code.Theme = codeTheme()
			q.code.OnCompletion = func(req editor.CompletionRequest) { a.dbComplete(s, q, req) }
			if st.mongo == nil {
				q.code.OnHover = func(req editor.HoverRequest) { a.dbTableHover(s, q, req) }
				q.code.HoverDelay = 350 * time.Millisecond
			}
			// The editor's own menu comes first; these follow it, and the
			// run item says it runs just the selection when there is one.
			q.code.ContextMenu = func(m *ui.Menu) {
				label := locales.DatabaseRun()
				if strings.TrimSpace(q.code.SelectedText()) != "" {
					label = locales.DatabaseRunSelection()
				}
				m.Item(label).Disabled(q.busy).OnClick(func() {
					defer touch()

					a.dbRun(s)
				})
				m.Item(locales.DatabaseFormat()).Disabled(q.busy).OnClick(func() {
					defer touch()

					q.code.Buffer.Set(formatSQL(q.code.Buffer.String()))
				})
			}
			q.code.RenderHover = func(panel ui.Element, h *editor.HoverCard) {
				editor.DefaultHover(panel, h)
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				panel.Background(theme.Background)
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			code := editor.View(c.Key("sql"), q.code).Grow(1).MinHeight(0).FillWidth()
			if st.focus {
				st.focus = false
				code.Focus()
			}
			if code.Shortcut(ui.Cmd, ui.KeyEnter) && !q.busy {
				a.dbRun(s)
			}
		})
	})
}

// dbTableHover shows a table's structure where its name is under the
// pointer: its source, schema and columns, in a scrollable card whose
// text can be selected and copied.
func (a *App) dbTableHover(s *Session, q *dbQuery, req editor.HoverRequest) {
	text := q.code.Buffer.String()
	start, end, word := dbWordAt(text, req.Offset)
	table := dbTableNamed(&s.dbState, word)
	if table == "" {
		return
	}
	if info := s.dbState.tableColumns[table]; info == nil || !info.loaded {
		a.dbLoadColumns(s, table)
	}
	q.code.ShowHover(start, end, "", func() {
		a.dbTableCard(s, table)
	})
}

// dbWordAt is the identifier under offset, with the offsets of its edges.
func dbWordAt(text string, offset int) (int, int, string) {
	if len(text) == 0 {
		return 0, 0, ""
	}
	if offset >= len(text) {
		offset = len(text) - 1
	}
	if offset < 0 {
		offset = 0
	}
	inWord := func(c byte) bool {
		return isSQLWordByte(c) || c == '.' || c == '`' || c == '"' || c == '[' || c == ']'
	}
	start, end := offset, offset+1
	for start > 0 && inWord(text[start-1]) {
		start--
	}
	for end < len(text) && inWord(text[end]) {
		end++
	}
	if start == end {
		return 0, 0, ""
	}
	return start, end, text[start:end]
}

// dbTableNamed is the table or view word names, as the schema browser
// spells it, or "".
func dbTableNamed(st *databaseState, word string) string {
	parts := strings.Split(word, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		part := strings.Trim(parts[i], "`\"[]")
		if part == "" {
			continue
		}
		for _, name := range append(append([]string{}, st.tables...), st.views...) {
			if strings.EqualFold(name, part) ||
				strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(part)) {
				return name
			}
		}
	}
	return ""
}

// dbTableCard is the hover's content: what the table is, its comment, and
// the CREATE TABLE the console builds from its columns.
func (a *App) dbTableCard(s *Session, table string) {
	st := &s.dbState
	database := s.dbCurrentDatabase()
	if database == "" {
		database = locales.DatabaseDefault()
	}
	schema := st.schema
	if schema == "" {
		if s.Host.IsMySQL() {
			schema = database
		} else {
			schema = "public"
		}
	}
	ui.Column().Style(mygostyle.Width(430), mygostyle.Gap(3)).Children(func() {
		dbHoverLine(locales.DatabaseSources(), s.Host.Title())
		dbHoverLine(locales.FieldDatabase(), database)
		dbHoverLine(locales.DatabaseSchema(), schema)
		dbHoverLine(locales.DatabaseTable(), table)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if comment := st.tableComments[table]; comment != "" {
			ui.Text("-- "+comment).Style(mygostyle.FontSize(10.5), mygostyle.Italic(true), mygostyle.TextColor(theme.TextMuted)).
				Selectable()
		}
		ui.Box().Style(mygostyle.Height(1), mygostyle.Background(colors.frame))
		info := st.tableColumns[table]
		ddl := dbTableDDL(s, table)
		height := float32(80)
		if info != nil {
			lines := len(info.cols) + len(st.tableIndexes[table]) + 3
			if st.tableComments[table] != "" {
				lines += 2
			}
			height = min(330, 44+float32(lines)*17)
		}
		scrollView().Style(mygostyle.Height(height)).ScrollbarAxes(false, true).Children(func() {
			if info == nil || !info.loaded {
				widgets.Muted(locales.DatabaseLoading()).Style(mygostyle.FontSize(11))
				return
			}
			ui.Spans(dbDDLSpans(ddl, codeTheme())).Style(mygostyle.Font("monospace"), mygostyle.FontSize(11), mygostyle.TextColor(theme.Text), mygostyle.Wrap(true)).Selectable()
		})
	})
}

func dbHoverLine(label, value string) {
	ui.Row().Style(mygostyle.Gap(6)).Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(theme.TextMuted), mygostyle.Width(78), mygostyle.NoShrink(true))
		ui.Text(value).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.MinWidth(0)).Selectable()
	})
}

// dbTableDDL is a CREATE TABLE from the columns the schema browser read.
func dbTableDDL(s *Session, table string) string {
	st := &s.dbState
	info := st.tableColumns[table]
	if info == nil || !info.loaded {
		return ""
	}
	schema := st.schema
	if schema == "" {
		if s.Host.IsMySQL() {
			schema = s.dbCurrentDatabase()
		} else {
			schema = "public"
		}
	}
	h := s.Host
	tableName := table
	if i := strings.LastIndexByte(table, '.'); i >= 0 {
		schema, tableName = table[:i], table[i+1:]
	}
	name := dbQuoteName(h, tableName)
	if schema != "" {
		name = dbQuoteName(h, schema) + "." + name
	}
	var b strings.Builder
	b.WriteString("-- auto-generated definition\n")
	fmt.Fprintf(&b, "create table %s\n(\n", name)
	var primary []string
	for i, col := range info.cols {
		line := "    " + dbInsertIdent(h, col.name) + " " + col.typ
		if col.notNull {
			line += " not null"
		}
		if i < len(info.cols)-1 || dbPrimaryCount(info.cols) > 0 {
			line += ","
		}
		if col.comment != "" {
			line += " -- " + strings.Join(strings.Fields(col.comment), " ")
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if col.pk {
			primary = append(primary, dbInsertIdent(h, col.name))
		}
	}
	if len(primary) > 0 {
		b.WriteString("    primary key (" + strings.Join(primary, ", ") + ")\n")
	}
	b.WriteString(")")
	comment := strings.ReplaceAll(st.tableComments[table], "'", "''")
	switch {
	case s.Host.IsMySQL():
		if comment != "" {
			b.WriteString(" COMMENT='" + comment + "'")
		}
		b.WriteString(";")
	case s.Host.IsSQLServer():
		b.WriteString(";")
	default:
		b.WriteString(";")
		if comment != "" {
			fmt.Fprintf(&b, "\n\nCOMMENT ON TABLE %s IS '%s';", name, comment)
		}
	}
	if indexes := st.tableIndexes[table]; len(indexes) > 0 {
		b.WriteString("\n\n-- " + locales.DatabaseIndexes() + "\n")
		b.WriteString(strings.Join(indexes, "\n"))
	}
	return b.String()
}

func dbPrimaryCount(cols []dbColumn) int {
	n := 0
	for _, col := range cols {
		if col.pk {
			n++
		}
	}
	return n
}

// The words the definition highlights as SQL keywords and as types.
var (
	dbDDLKeywords = map[string]bool{
		"ADD": true, "ALTER": true, "AS": true, "ASC": true, "AUTO_INCREMENT": true,
		"BEGIN": true, "CASCADE": true, "CHECK": true, "COLLATE": true,
		"COMMENT": true, "CONCURRENTLY": true, "CONSTRAINT": true, "CREATE": true,
		"DECLARE": true, "DEFAULT": true, "DEFERRABLE": true, "DEFERRED": true,
		"DELETE": true, "DESC": true, "DROP": true, "END": true,
		"ENGINE": true, "EXEC": true, "EXECUTE": true, "EXISTS": true,
		"FIRST": true, "FOREIGN": true, "FROM": true, "GENERATED": true,
		"IF": true, "IMMEDIATE": true, "IN": true, "INCLUDE": true, "INDEX": true,
		"INITIALLY": true, "INSERT": true, "INTO": true, "IS": true,
		"KEY": true, "LAST": true, "NOT": true, "NULL": true, "NULLS": true,
		"ON": true, "ONLY": true, "OR": true, "PRIMARY": true,
		"REFERENCES": true, "RENAME": true, "REPLACE": true, "RESTRICT": true,
		"SELECT": true, "SET": true, "TABLE": true, "TO": true, "UNIQUE": true,
		"UPDATE": true, "USING": true, "VALUES": true, "VIEW": true,
		"WHERE": true, "WITH": true,
	}
	dbDDLTypes = map[string]bool{
		"ARRAY": true, "BIGINT": true, "BIGSERIAL": true, "BINARY": true,
		"BINARY_DOUBLE": true, "BINARY_FLOAT": true, "BIT": true, "BLOB": true,
		"BOOL": true, "BOOLEAN": true, "BYTEA": true, "CHARACTER": true,
		"CHAR": true, "CLOB": true, "DATE": true, "DATETIME": true,
		"DATETIME2": true, "DECIMAL": true, "DOUBLE": true, "ENUM": true,
		"FLOAT": true, "IMAGE": true, "INT": true, "INTEGER": true,
		"INTERVAL": true, "JSON": true, "JSONB": true, "LOCAL": true,
		"LONG": true, "MEDIUMINT": true, "MONEY": true, "NCHAR": true,
		"NCLOB": true, "NTEXT": true, "NUMBER": true, "NUMERIC": true,
		"NVARCHAR": true, "NVARCHAR2": true, "PRECISION": true, "RAW": true,
		"REAL": true, "SERIAL": true, "SET": true, "SMALLDATETIME": true,
		"SMALLINT": true, "SMALLMONEY": true, "TEXT": true, "TIME": true,
		"TIMESTAMP": true, "TINYINT": true, "UNSIGNED": true, "UUID": true,
		"VARBINARY": true, "VARCHAR": true, "VARCHAR2": true, "VARYING": true,
		"WITHOUT": true, "XML": true, "YEAR": true, "ZONE": true,
	}
)

// dbDDLSpans colors a table definition the way the SQL editor colors SQL:
// keywords, types, strings, comments, quoted names and numbers each in
// their token's color.
func dbDDLSpans(ddl string, th *editor.Theme) []ui.Span {
	var spans []ui.Span
	kinds := []editor.TokenKind{}
	add := func(kind editor.TokenKind, text string) {
		if text == "" {
			return
		}
		if n := len(spans); n > 0 && kinds[n-1] == kind {
			spans[n-1].Text += text
			return
		}
		style := th.Tokens[kind]
		span := ui.Span{Text: text, Style: mygostyle.Of(mygostyle.TextColor(style.Color), mygostyle.Italic(style.Italic))}
		if style.Bold {
			span.Weight = 600
		}
		spans = append(spans, span)
		kinds = append(kinds, kind)
	}
	wordStart := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_' || b == '$'
	}
	wordPart := func(b byte) bool {
		return wordStart(b) || b >= '0' && b <= '9'
	}
	for i := 0; i < len(ddl); {
		c := ddl[i]
		switch {
		case c == '-' && i+1 < len(ddl) && ddl[i+1] == '-':
			j := strings.IndexByte(ddl[i:], '\n')
			if j < 0 {
				j = len(ddl)
			} else {
				j += i
			}
			add(editor.TokenComment, ddl[i:j])
			i = j
		case c == '\'':
			j := i + 1
			for j < len(ddl) {
				if ddl[j] == '\'' {
					if j+1 < len(ddl) && ddl[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			add(editor.TokenString, ddl[i:j])
			i = j
		case c == '"' || c == '`':
			j := i + 1
			for j < len(ddl) {
				if ddl[j] == c {
					j++
					break
				}
				j++
			}
			add(editor.TokenProperty, ddl[i:j])
			i = j
		case c == '[':
			j := i + 1
			if k := strings.IndexByte(ddl[i:], ']'); k >= 0 {
				j = i + k + 1
			}
			add(editor.TokenProperty, ddl[i:j])
			i = j
		case wordStart(c):
			j := i + 1
			for j < len(ddl) && wordPart(ddl[j]) {
				j++
			}
			word := ddl[i:j]
			kind := editor.TokenText
			if up := strings.ToUpper(word); dbDDLKeywords[up] {
				kind = editor.TokenKeyword
			} else if dbDDLTypes[up] {
				kind = editor.TokenType
			}
			add(kind, word)
			i = j
		case c >= '0' && c <= '9':
			j := i + 1
			for j < len(ddl) && (ddl[j] >= '0' && ddl[j] <= '9' || ddl[j] == '.') {
				j++
			}
			add(editor.TokenNumber, ddl[i:j])
			i = j
		default:
			add(editor.TokenText, ddl[i:i+1])
			i++
		}
	}
	return spans
}

// dbRunButton is the editor's primary button, with its shortcut.
func dbRunButton(busy bool) bool {
	b := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 9), mygostyle.Gap(6), mygostyle.Radius(5), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Background(theme.Accent), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(locales.DatabaseRun()).Tooltip(locales.DatabaseRun())

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if busy {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.55))
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.AccentHover)
	}
	b.Children(func() {
		ui.Icon(icons.Get("play")).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.AccentText))
		ui.Text(locales.DatabaseRun()).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(theme.AccentText))
		// TODO(mygo 1.0): .TextColor(theme.AccentText.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("Ctrl ↵").Style(mygostyle.FontSize(9.5), mygostyle.TextColor(theme.AccentText.Alpha(0.65)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return !busy && b.Clicked()
}

// dbToolButton is a flat button of the editor's toolbar.
func dbToolButton(icon, label, tooltip string, enabled bool) bool {
	if tooltip == "" {
		tooltip = label
	}
	b := ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(0, 7), mygostyle.Gap(5), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).
		Role(ui.RoleButton).Label(tooltip).Tooltip(tooltip)
	if enabled {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		b.Cursor(mygostyle.CursorPointer)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(theme.SurfaceHover)
		}
	} else {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.4))
	}
	b.Children(func() {
		if icon == "stop" {
			ui.Box().Style(mygostyle.Width(8), mygostyle.Height(8), mygostyle.Radius(1), mygostyle.Background(theme.TextMuted))
		} else {
			ui.Icon(icons.Get(icon)).Style(mygostyle.FontSize(12), mygostyle.TextColor(theme.TextMuted))
		}
	})
	if label != "" {
		b.Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(theme.TextMuted))
		})
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return enabled && b.Clicked()
}

func dbToolSeparator() {
	ui.Box().Style(mygostyle.Width(1), mygostyle.Height(14), mygostyle.NoShrink(true), mygostyle.Background(colors.line), mygostyle.Margin(0, 2))
}

// dbStatementBadge says what the last run executed and how long it took.
func dbStatementBadge(q *dbQuery) {
	text := ""
	switch {
	case q.busy:
		text = locales.DatabaseRunning()
	case q.total > 0:
		text = fmt.Sprintf("%s %d / %d", locales.DatabaseExecuted(), q.executed, q.total)
		if q.elapsed > 0 {
			text += fmt.Sprintf(" · %d ms", q.elapsed.Milliseconds())
		}
	default:
		n := len(splitSQL(q.code.Buffer.String()))
		if n == 0 {
			return
		}
		text = fmt.Sprintf(locales.DatabaseStatements(), n)
	}
	// TODO(mygo 1.0): .Background(theme.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(mygostyle.Height(20), mygostyle.Padding(0, 7), mygostyle.Gap(5), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Background(theme.Text.Alpha(0.05)), mygostyle.BorderWidth(1), mygostyle.BorderColor(colors.line)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if q.busy {
			ui.Spinner().Style(mygostyle.FontSize(10), mygostyle.TextColor(theme.TextMuted))
		} else if q.failed == "" {
			ui.Box().Style(mygostyle.Width(4), mygostyle.Height(4), mygostyle.Radius(2), mygostyle.Background(theme.Success))
		}
		ui.Text(text).Style(mygostyle.Font("monospace"), mygostyle.FontSize(9.5), mygostyle.SingleLine(true), mygostyle.TextColor(theme.TextMuted))
	})
}

// dbResult is the result pane: the tabs over the grid.
func (a *App) dbResult(s *Session) {
	st := &s.dbState
	q := st.currentQuery()
	if q == nil {
		return
	}
	cardInset(4, mygostyle.Color{}, func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.MinHeight(0)).Children(func() {
			ui.Row().Style(mygostyle.Height(33), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
				if dbResultTab(locales.DatabaseResults(), len(q.rows), st.resultTab == 0, false) {
					st.resultTab = 0
				}
				if dbResultTab(locales.DatabaseMessages(), -1, st.resultTab == 1, q.failed != "") {
					st.resultTab = 1
				}
				if dbResultTab(locales.DatabaseExplain(), len(q.explainRows), st.resultTab == 2, q.explainFailed != "") {
					st.resultTab = 2
				}
				if dbAITab(st.aiOpen) {
					st.aiOpen = !st.aiOpen
				}
				ui.Spacer()
				a.dbResultMeta(s, q, st.gridWidth > 0 && st.gridWidth < 640)
			})
			if q.limitEdit {
				a.dbLimitEditor(s, q)
			}
			switch st.resultTab {
			case 1:
				a.dbMessages(s, q)
			case 2:
				a.dbExplainView(s, q)
			default:
				a.dbResultsView(s, q)
			}
		})
	})
}

// dbResultTab is one of the result pane's tabs, its count in a badge.
func dbResultTab(label string, count int, active, danger bool) bool {
	row := ui.Row().Style(mygostyle.Height(23), mygostyle.Padding(0, 9), mygostyle.Gap(6), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.SurfaceHover)
	case row.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Text.Alpha(0.04))
	}
	row.Children(func() {
		color := theme.TextMuted
		if active {
			color = theme.Text
		}
		text := ui.Text(label).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.TextColor(color))
		if active {
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			text.Bold()
		}
		if count >= 0 {
			// TODO(mygo 1.0): .Background(theme.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strconv.Itoa(count)).Style(mygostyle.FontSize(9.5), mygostyle.Font("monospace"), mygostyle.TextColor(theme.Accent), mygostyle.Background(theme.Accent.Alpha(0.14)), mygostyle.Radius(8), mygostyle.Padding(0, 5), mygostyle.NoShrink(true))
		}
		if danger {
			ui.Box().Style(mygostyle.Width(5), mygostyle.Height(5), mygostyle.Radius(3), mygostyle.Background(theme.Danger), mygostyle.NoShrink(true))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return row.Clicked()
}

// dbAITab opens the assistant's column beside the console.
func dbAITab(open bool) bool {
	row := ui.Row().Style(mygostyle.Height(23), mygostyle.Padding(0, 9), mygostyle.Gap(5), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(locales.Ai())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case open:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Accent.Alpha(0.14))
	case row.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(theme.Text.Alpha(0.04))
	}
	color := theme.TextMuted
	if open {
		color = theme.Accent
	}
	row.Children(func() {
		ui.Icon(icons.Get("sparkles")).Style(mygostyle.FontSize(12), mygostyle.TextColor(color))
		ui.Text(locales.Ai()).Style(mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.TextColor(color))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return row.Clicked()
}

// dbResultMeta is the row's count, the run's time, and the buttons that
// filter the grid and export it.
func (a *App) dbResultMeta(s *Session, q *dbQuery, compact bool) {
	ui.Row().Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Shrink(1), mygostyle.MinWidth(0)).Children(func() {
		if compact {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !q.busy {
				rows := fmt.Sprintf(locales.DatabaseRowCount(), len(q.rows))
				if q.truncated {
					rows += " · " + locales.DatabaseTruncated()
				}
				ui.Text(rows).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.NoShrink(true), mygostyle.TextColor(theme.TextMuted))
			}
			a.dbLimitPicker(s, q, compact)
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !q.busy {
			rows := fmt.Sprintf(locales.DatabaseRowCount(), len(q.rows))
			if q.truncated {
				rows += " · " + locales.DatabaseTruncated()
			}
			ui.Text(rows).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.NoShrink(true), mygostyle.TextColor(theme.TextMuted))
			ui.Box().Style(mygostyle.Width(1), mygostyle.Height(12), mygostyle.Background(colors.line), mygostyle.NoShrink(true))
			ms := "-"
			if q.elapsed > 0 {
				ms = fmt.Sprintf("%d ms", q.elapsed.Milliseconds())
			}
			ui.Text(ms).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.NoShrink(true), mygostyle.TextColor(theme.TextMuted))
			ui.Box().Style(mygostyle.Width(1), mygostyle.Height(12), mygostyle.Background(colors.line), mygostyle.NoShrink(true))
		}
		a.dbLimitPicker(s, q, compact)
		if dbMiniButton("filter", locales.DatabaseFilter(), q.filterOn) {
			q.filterOn = !q.filterOn
			if !q.filterOn {
				q.filter = ""
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if q.exporting {
			ui.Spinner().Style(mygostyle.FontSize(11), mygostyle.TextColor(theme.TextMuted))
		} else if dbMiniButton("download", locales.DatabaseExport(), false) {
			a.dbExport(s, q)
		}
	})
}

// dbLimitPicker is the page size of the result: its rows, or all, with
// the sizes set as the default for new queries.
func (a *App) dbLimitPicker(s *Session, q *dbQuery, compact bool) {
	limit := a.dbRowLimit(q)
	label := strconv.Itoa(limit)
	if limit < 0 {
		label = locales.DatabaseAllRows()
	} else if !compact {
		label = fmt.Sprintf(locales.DatabaseRowLimitValue(), limit)
	}
	b := ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, 7), mygostyle.Gap(4), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderWidth(1), mygostyle.BorderColor(colors.line), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(locales.DatabaseRowLimit()).
		Tooltip(locales.DatabaseRowLimit())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(label).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.SingleLine(true), mygostyle.TextColor(theme.TextMuted))
		ui.Icon(icons.Get("chevron-down")).Style(mygostyle.FontSize(9), mygostyle.TextColor(theme.TextMuted))
	})
	b.Menu(func(m *ui.Menu) {
		if q.busy {
			return
		}
		m.Item(locales.DatabaseRowLimit()).Disabled(true)
		m.Separator()
		m.Item(locales.DatabasePageSize()).Disabled(true)
		def := a.dbDefaultRowLimit()
		for _, n := range []int{10, 100, 250, 500, 1000} {
			item := strconv.Itoa(n)
			if n == def {
				item += locales.DatabaseDefault()
			}
			m.Item(item).Checked(limit == n).OnClick(func() {
				defer touch()

				a.dbSetLimit(s, q, n)
			})
		}
		m.Item(locales.DatabaseAllRows()).Checked(limit < 0).OnClick(func() {
			defer touch()

			a.dbSetLimit(s, q, -1)
		})
		// TODO(mygo 1.0): this handler changes q.limitEdit, q.limitErr, q.limitDraft, s.dbState.resultTab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DatabaseCustomRows()).OnClick(func() {
			defer touch()

			q.limitEdit = true
			q.limitErr = ""
			if limit > 0 {
				q.limitDraft = strconv.Itoa(limit)
			} else {
				q.limitDraft = strconv.Itoa(defaultDatabaseRows)
			}
			s.dbState.resultTab = 0
		})
		m.Separator()
		// TODO(mygo 1.0): this handler changes a.settings.DatabaseRowLimit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.DatabaseSetDefault()).OnClick(func() {
			defer touch()

			a.settings.DatabaseRowLimit = limit
			a.saveSettings(a.settings)
		})
	})
}

// dbSetLimit gives the tab a page size and runs its query again, as the
// rows shown change.
func (a *App) dbSetLimit(s *Session, q *dbQuery, limit int) {
	if a.dbRowLimit(q) == limit {
		q.limit = limit
		return
	}
	q.limit = limit
	if len(q.columns) > 0 || q.lastQuery != "" {
		a.dbRequery(s, q)
	} else {
		a.redraw()
	}
}

// dbLimitEditor is the field a custom page size is typed in.
func (a *App) dbLimitEditor(s *Session, q *dbQuery) {
	ui.Row().Style(mygostyle.Padding(6, 8), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(locales.DatabaseRowLimit()).Style(mygostyle.FontSize(11), mygostyle.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep q.limitDraft in a *ui.Signal and pass it
		input := textInput(&q.limitDraft).Placeholder("500").Style(mygostyle.Width(90)).AutoFocus()
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		apply := input.Submitted()
		// TODO(mygo 1.0): this handler changes apply, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(locales.Ok()).OnClick(func() {
			defer touch()

			apply = true
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Button(locales.Cancel()).Clicked() {
			q.limitEdit, q.limitErr = false, ""
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if q.limitErr != "" {
			ui.Text(q.limitErr).Style(mygostyle.FontSize(10.5), mygostyle.TextColor(theme.Danger))
		}
		if apply {
			n, err := strconv.Atoi(strings.TrimSpace(q.limitDraft))
			if err != nil || n <= 0 {
				q.limitErr = locales.DatabaseRowLimitInvalid()
				return
			}
			q.limitEdit, q.limitErr = false, ""
			a.dbSetLimit(s, q, n)
		}
	})
}

// dbMiniButton is a bordered tiny button of the result header, or with
// on, one tinted as chosen.
func dbMiniButton(icon, label string, on bool) bool {
	b := ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, 7), mygostyle.Gap(5), mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.BorderWidth(1), mygostyle.BorderColor(colors.line), mygostyle.Cursor(mygostyle.CursorPointer)).Role(ui.RoleButton).Label(label).Tooltip(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if on {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.Accent.Alpha(0.14)).BorderColor(theme.Accent.Alpha(0.5))
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.SurfaceHover)
	}
	color := theme.TextMuted
	if on {
		color = theme.Accent
	}
	b.Children(func() {
		ui.Icon(icons.Get(icon)).Style(mygostyle.FontSize(11), mygostyle.TextColor(color))
		ui.Text(label).Style(mygostyle.FontSize(11), mygostyle.TextColor(color))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// dbResultsView is the grid of the last result, filtered when the user
// asked for it.
func (a *App) dbResultsView(s *Session, q *dbQuery) {
	st := &s.dbState
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if q.filterOn {
		ui.Row().Style(mygostyle.Padding(6, 8), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep q.filter in a *ui.Signal and pass it
			searchField(&q.filter).Placeholder(locales.DatabaseFilter()).Style(mygostyle.Width(mygostyle.Fill))
		})
	}
	if len(q.columns) == 0 {
		dbEmpty(locales.DatabaseNoResult())
		return
	}
	rows := q.rows
	if strings.TrimSpace(q.filter) != "" {
		rows = dbFilterRows(q.rows, q.filter)
	}
	if len(rows) == 0 {
		dbEmpty(locales.DatabaseNoResult())
		return
	}
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	types, pk := a.dbGridMeta(s, q)
	dbDataGrid(q.columns, types, rows, idx, &q.row, &st.selAnchor, &st.cursorRow, &st.cursorCol,
		&st.dragActive, &st.dragRow, &st.dragDy, &st.gridWidth, &st.gridTries, &q.list, pk)
}

// dbGridMeta is the types and primary key of the result, richer than the
// driver's when the table's columns are known: varchar(32) rather than
// varchar, and the table's key rather than a column named id.
func (a *App) dbGridMeta(s *Session, q *dbQuery) ([]string, int) {
	types := q.types
	pk := dbPKColumn(q.columns)
	table := q.name
	if i := strings.Index(table, " · "); i > 0 {
		table = table[:i]
	} else {
		return types, pk
	}
	info := s.dbState.tableColumns[table]
	if info == nil || !info.loaded {
		return types, pk
	}
	known := make(map[string]dbColumn, len(info.cols))
	for _, col := range info.cols {
		known[col.name] = col
	}
	types = append([]string(nil), q.types...)
	for i, name := range q.columns {
		col, ok := known[name]
		if !ok {
			continue
		}
		if col.typ != "" {
			if i < len(types) {
				types[i] = col.typ
			}
		}
		if col.pk && pk < 0 {
			pk = i
		}
	}
	return types, pk
}

// dbMessagesView shows the message or the error of the last run.
func (a *App) dbMessages(s *Session, q *dbQuery) {
	scrollView().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Children(func() {
		ui.Column().Style(mygostyle.Padding(10, 12), mygostyle.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q.busy {
				ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Spinner().Style(mygostyle.FontSize(12), mygostyle.TextColor(theme.TextMuted))
					widgets.Muted(locales.DatabaseRunning())
				})
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q.failed != "" {
				ui.Text(q.failed).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(theme.Danger)).Selectable()
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q.message != "" {
				ui.Text(q.message).Style(mygostyle.FontSize(11.5)).Selectable()
			}
			if q.message == "" && q.failed == "" {
				dbEmpty(locales.DatabaseNoResult())
			}
		})
	})
}

// dbExplainView is the execution plan of the last query.
func (a *App) dbExplainView(s *Session, q *dbQuery) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if q.busy {
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
			ui.Spinner().Style(mygostyle.FontSize(12), mygostyle.TextColor(theme.TextMuted))
			widgets.Muted(locales.DatabaseRunning())
		})
		return
	}
	if q.explainFailed != "" {
		dbEmpty(q.explainFailed)
		return
	}
	if len(q.explainColumns) == 0 {
		dbEmpty(locales.DatabaseExplainHint())
		return
	}
	idx := make([]int, len(q.explainRows))
	for i := range idx {
		idx[i] = i
	}
	dbDataGrid(q.explainColumns, q.explainTypes, q.explainRows, idx, nil, nil, nil, nil,
		nil, nil, nil, &s.dbState.gridWidth, &s.dbState.gridTries, &q.explainList, -1)
}

// dbEmpty is a pane's note, in the middle.
func dbEmpty(text string) {
	ui.Box().Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Padding(20), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
		widgets.Muted(text).Style(mygostyle.FontSize(11.5), mygostyle.Wrap(true), mygostyle.TextAlign(mygostyle.Center))
	})
}

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// dbDataGrid is a result grid: columns with their names and types, rows
// that can be chosen, zebra stripes, and a header that stays while the
// rows scroll.
func dbDataGrid(cols, types []string, rows [][]string, idx []int, selRow, selAnchor, statusRow, statusCol *int, dragActive *bool, dragRow *int, dragDy *float32, gridWidth *float32, gridTries *int, list *ListState, pk int) {
	c := ui.Current()
	widths := dbColumnWidths(cols, types, rows)
	numbered := selRow != nil
	numWidth := float32(0)
	if numbered {
		numWidth = 52
	}
	dataTotal := float32(0)
	for _, w := range widths {
		dataTotal += w
	}
	// Fill the pane with the columns when there is room to spare; the
	// width of the last frame tells how much room that is.
	total := dataTotal + numWidth
	if gridWidth != nil && *gridWidth > total && len(widths) > 0 {
		add := (*gridWidth - total) / float32(len(widths))
		for i := range widths {
			widths[i] += add
		}
		total = *gridWidth
	}
	sc := scrollView().Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.Clip), mygostyle.Grow(1), mygostyle.MinHeight(0)).
		KeepScrollbars(true).ScrollbarAxes(true, false)
	if gridWidth != nil {
		if r := sc.Bounds(); r.W > 0 {
			if *gridWidth != r.W {
				*gridWidth = r.W
				if gridTries != nil {
					*gridTries = 0
				}
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(time.Millisecond)
			}
		} else if gridTries == nil || *gridTries < 4 {
			if gridTries != nil {
				(*gridTries)++
			}
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(time.Millisecond)
		}
	}
	sc.Children(func() {
		ui.Column().Style(mygostyle.Height(mygostyle.Fill), mygostyle.Width(total), mygostyle.MinWidth(total)).Children(func() {
			ui.Row().Style(mygostyle.Height(44), mygostyle.NoShrink(true), mygostyle.Background(theme.Background), mygostyle.BorderColor(colors.line), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if numbered {
					ui.Box().Style(mygostyle.Width(numWidth), mygostyle.Height(44), mygostyle.NoShrink(true), mygostyle.Padding(0, 8), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.End), mygostyle.BorderColor(colors.rowLine), mygostyle.BorderWidth(0, 1, 0, 0))
				}
				for i, name := range cols {
					right := dbNumericType(typeAt(types, i))
					// TODO(mygo 1.0): .Width(widths[i]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					cell := ui.Box().Style(mygostyle.Width(widths[i]), mygostyle.Height(44), mygostyle.NoShrink(true), mygostyle.Padding(0, 11), mygostyle.Justify(mygostyle.Center), mygostyle.BorderColor(colors.rowLine), mygostyle.BorderWidth(0, 1, 0, 0))
					if right {
						// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
						cell.AlignItems(mygostyle.End)
					} else {
						// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
						cell.AlignItems(mygostyle.Start)
					}
					if i == len(cols)-1 {
						// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
						cell.BorderWidth(0, 0, 0, 0)
					}
					cell.Children(func() {
						inner := ui.Column().Style(mygostyle.Gap(1))
						if right {
							// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
							inner.AlignItems(mygostyle.End)
						}
						inner.Children(func() {
							nameRow := ui.Row().Style(mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
								if i == pk {
									ui.Text("PK").Style(mygostyle.FontSize(8), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(dbPKColor), mygostyle.BorderWidth(1), mygostyle.BorderColor(dbPKColor.Alpha(0.6)), mygostyle.Radius(2), mygostyle.Padding(0, 2), mygostyle.NoShrink(true))
								}
								ui.Text(name).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(mygostyle.Bold), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.TextColor(theme.Text))
							})
							if right {
								// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
								nameRow.Justify(mygostyle.End)
							}
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if typ := typeAt(types, i); typ != "" {
								ui.Text(typ).Style(mygostyle.Font("monospace"), mygostyle.FontSize(9.5), mygostyle.TextColor(theme.TextMuted), mygostyle.SingleLine(true))
							}
						})
					})
				}
			})
			listView(list, len(idx), func(i int) {
				ri := idx[i]
				if ri < 0 || ri >= len(rows) {
					return
				}
				dbDataRow(i, cols, types, rows[ri], widths, pk, selRow, selAnchor, statusRow, statusCol,
					dragActive, dragRow, dragDy, ri, len(idx), numbered, numWidth)
			}).Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
		})
	})
}

// dbDataRow is a row of the grid: its cells, striped, chosen with the
// rows of the range selected, or one cell of it when a cell is chosen.
func dbDataRow(n int, cols, types, row []string, widths []float32, pk int,
	selRow, selAnchor, statusRow, statusCol *int, dragActive *bool, dragRow *int, dragDy *float32,
	ri, count int, numbered bool, numWidth float32) {
	c := ui.Current()
	anchor, active := 0, 0
	rowChosen, cellChosen := false, false
	if selRow != nil && selAnchor != nil && count > 0 {
		anchor = min(max(*selAnchor, 0), count-1)
		active = min(max(*selRow, 0), count-1)
		lo, hi := anchor, active
		if lo > hi {
			lo, hi = hi, lo
		}
		rowChosen = ri >= lo && ri <= hi
		cellChosen = rowChosen && lo == hi && statusCol != nil && *statusCol >= 0
	}
	rowBox := ui.Row().Style(mygostyle.Height(29), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.BorderColor(colors.rowLine), mygostyle.BorderWidth(0, 0, 1, 0))
	switch {
	case cellChosen:
		// The cell alone is chosen.
	case rowChosen && ri == active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		rowBox.Background(theme.Accent.Alpha(0.24))
	case rowChosen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		rowBox.Background(theme.Accent.Alpha(0.14))
	case n%2 == 1:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		rowBox.Background(theme.Text.Alpha(0.025))
	}
	if selRow != nil {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		rowBox.Cursor(mygostyle.CursorPointer)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := rowBox.Hovered()
	if hovered && !rowChosen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		rowBox.Background(theme.SurfaceHover)
	}
	picked := false
	rowBox.Children(func() {
		if numbered {
			cell := ui.Box().Style(mygostyle.Width(numWidth), mygostyle.Height(29), mygostyle.NoShrink(true), mygostyle.Padding(0, 8), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.End), mygostyle.BorderColor(colors.rowLine), mygostyle.BorderWidth(0, 1, 0, 0)).
				Role(ui.RoleButton).Label(fmt.Sprintf(locales.DatabaseRowNumber(), n+1))
			if selRow != nil {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				cell.Cursor(mygostyle.CursorPointer)
			}
			cell.Children(func() {
				ui.Text(strconv.Itoa(n+1)).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.TextColor(theme.TextMuted))
			})
			cell.ContextMenu(func(m *ui.Menu) {
				m.Item(locales.Copy()).OnClick(func() {
					defer touch()

					c.WriteClipboard(strings.Join(row, "\t"))
				})
			})
			if selRow != nil {
				// A press starts a range at this row, unless Shift is held:
				// that keeps the range's anchor and moves its end here.
				// TODO(mygo 1.0): PressedButton is gone: read Button of .OnPointer's ui.PointerEvent
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if button, ok := cell.PressedButton(); ok && button == 0 && cell.Pressed() &&
					(!*dragActive || *dragRow != ri) {
					shift := c.Modifiers()&ui.Shift != 0
					*dragActive, *dragRow, *dragDy = true, ri, 0
					if !shift {
						*selAnchor = ri
					}
					*selRow = ri
					if statusRow != nil {
						*statusRow = ri
					}
					if statusCol != nil {
						*statusCol = -1
					}
				}
				if *dragActive && *dragRow == ri {
					// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
					if _, dy, held := cell.Dragged(); held {
						*dragDy += dy
						end := *selAnchor + int(math.Round(float64(*dragDy)/29))
						end = min(max(end, 0), max(count-1, 0))
						*selRow = end
						if statusRow != nil {
							*statusRow = end
						}
						if statusCol != nil {
							*statusCol = -1
						}
					}
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					if !cell.Pressed() {
						*dragActive = false
					}
				}
				// TODO(mygo 1.0): this handler changes picked, *selRow, *selAnchor, *statusRow, *statusCol, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				cell.OnClick(func() {
					defer touch()

					picked = true
					*selRow = ri
					// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
					if cell.ClickModifiers()&ui.Shift == 0 {
						*selAnchor = ri
					}
					if statusRow != nil {
						*statusRow = ri
					}
					if statusCol != nil {
						*statusCol = -1 // the whole row, not a cell
					}
				})
			}
		}
		for i := range cols {
			val := "NULL"
			if i < len(row) {
				val = row[i]
			}
			right := i == pk || dbNumericType(typeAt(types, i)) || dbNumericValue(val)
			// TODO(mygo 1.0): .Width(widths[i]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			cell := ui.Box().Style(mygostyle.Width(widths[i]), mygostyle.Height(29), mygostyle.NoShrink(true), mygostyle.Padding(0, 11), mygostyle.Overflow(mygostyle.Clip), mygostyle.Justify(mygostyle.Center))
			if cellChosen && *statusCol == i {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				cell.Background(theme.Accent.Alpha(0.28))
			}
			if right {
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				cell.AlignItems(mygostyle.End)
			} else {
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				cell.AlignItems(mygostyle.Start)
			}
			if selRow != nil {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				cell.Cursor(mygostyle.CursorPointer)
			}
			cell.Children(func() {
				text := ui.Text(val).Style(mygostyle.Font("monospace"), mygostyle.FontSize(11.5), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
				switch {
				case val == "NULL":
					// TODO(mygo 1.0): .Italic is an attribute now: put s.Italic(true) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					text.TextColor(theme.TextMuted).Italic()
				case i == pk:
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					text.TextColor(dbPKColor)
				default:
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					text.TextColor(theme.Text)
				}
				if right {
					// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
					text.TextAlign(mygostyle.End).FillWidth()
				}
			})
			cell.ContextMenu(func(m *ui.Menu) {
				m.Item(locales.Copy()).OnClick(func() {
					defer touch()

					if rowChosen && statusCol != nil && *statusCol < 0 {
						c.WriteClipboard(strings.Join(row, "\t"))
					} else {
						c.WriteClipboard(val)
					}
				})
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if selRow != nil && cell.Clicked() {
				picked = true
				*selRow = ri
				*selAnchor = ri
				if statusRow != nil {
					*statusRow = ri
				}
				if statusCol != nil {
					*statusCol = i
				}
			}
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if selRow != nil && rowBox.Clicked() && !picked {
		*selRow = ri
		if rowBox.ClickModifiers()&ui.Shift == 0 {
			*selAnchor = ri
		}
		if statusRow != nil {
			*statusRow = ri
		}
		if statusCol != nil {
			*statusCol = -1
		}
	}
}

// dbColumnWidths gives each column a width from its name, type and cells.
func dbColumnWidths(cols, types []string, rows [][]string) []float32 {
	widths := make([]float32, len(cols))
	for i, name := range cols {
		w := dbTextWidth(name) + 30
		if typ := typeAt(types, i); typ != "" {
			w = max(w, dbTextWidth(typ)+26)
		}
		limit := min(len(rows), 200)
		for r := 0; r < limit; r++ {
			if i < len(rows[r]) {
				w = max(w, dbTextWidth(rows[r][i])+26)
			}
		}
		widths[i] = max(90, min(w, 360))
	}
	return widths
}

// dbTextWidth measures text roughly as the grid's monospaced font does,
// Chinese and other wide runes taking two columns.
func dbTextWidth(s string) float32 {
	var w float32
	for _, r := range s {
		if r >= 0x2E80 {
			w += 12
		} else {
			w += 7
		}
	}
	return w
}

// dbPKColumn is the column named id, the grid's primary key.
func dbPKColumn(cols []string) int {
	for i, name := range cols {
		if strings.EqualFold(name, "id") {
			return i
		}
	}
	return -1
}

func typeAt(types []string, i int) string {
	if i >= 0 && i < len(types) {
		return types[i]
	}
	return ""
}

func dbNumericType(typ string) bool {
	typ = strings.ToLower(strings.TrimSpace(typ))
	if i := strings.IndexByte(typ, '('); i >= 0 {
		typ = strings.TrimSpace(typ[:i])
	}
	if i := strings.IndexByte(typ, ' '); i >= 0 {
		typ = typ[:i]
	}
	switch typ {
	case "int", "integer", "bigint", "smallint", "tinyint", "mediumint",
		"int2", "int4", "int8", "serial", "bigserial", "smallserial",
		"decimal", "numeric", "float", "float4", "float8", "double", "real", "money":
		return true
	}
	return false
}

func dbNumericValue(v string) bool {
	if v == "" || v == "NULL" {
		return false
	}
	digits := 0
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '-' || r == '+' || r == '.' || r == 'e' || r == 'E':
		default:
			return false
		}
	}
	return digits > 0
}

// dbFilterRows keeps the rows with a cell containing query.
func dbFilterRows(rows [][]string, query string) [][]string {
	query = strings.ToLower(strings.TrimSpace(query))
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		for _, cell := range row {
			if strings.Contains(strings.ToLower(cell), query) {
				out = append(out, row)
				break
			}
		}
	}
	return out
}
