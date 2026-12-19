package app

import (
	"path"
	"strings"

	"finallyshell/internal/objectstore"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// objectPrompt is a name the object panel asks for, as a new folder's.
type objectPrompt struct {
	open  bool
	title string
	value string
	onOK  func(string)
}

// objectDeleteAsk confirms the deletion of what the panel chose.
type objectDeleteAsk struct {
	open    bool
	s       *Session
	entries []objectstore.Entry
}

// objectKind names an entry's type as the file panel does: a folder, a
// file of an extension, or a file.
func objectKind(e objectstore.Entry) string {
	if e.Dir {
		return locales.KindFolder()
	}
	if ext := path.Ext(e.Name); len(ext) > 1 && len(ext) <= 8 && strings.Trim(ext[1:], "0123456789") != "" {
		return locales.KindExtFile(strings.ToUpper(ext[1:]))
	}
	return locales.KindFile()
}

// objectColumns are the table's: an object has no permissions and no
// owner, but its size, its kind and its time.
func objectColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "name", Title: locales.ColName(), MinWidth: 180},
		{ID: "size", Title: locales.ColSize(), Width: 90, Align: style.End},
		{ID: "type", Title: locales.ColType(), Width: 90},
		{ID: "modified", Title: locales.ColModified(), Width: 140},
	}
}

// objectArea is the tab of an object storage session: the storage's files
// instead of a terminal, as the file panel shows a server's.
func (a *App) objectArea() {
	s := a.connSession()
	if s == nil || !s.isObject() {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.status != statusConnected || s.object == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
			if s.status == statusConnecting {
				ui.Spinner().Label(locales.ObjectLoading())
			}
			widgets.Muted(s.statusText())
			if s.err != nil {
				ui.Text(describeError(s.err)).Style(style.TextColor(theme.Danger), style.Width(520))
			}
		})
		return
	}
	f := &s.objects
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() {
		a.objectHeader(s)
		a.objectToolbar(s)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.err != nil {
			ui.Text(describeError(f.err)).Style(style.TextColor(theme.Danger), style.Padding(4, 12))
		}
		a.objectTable(s)
		a.objectTransferTray(s)
	})
}

// objectHeader is the row of the storage's name and where it is.
func (a *App) objectHeader(s *Session) {
	h := s.Host
	where := s.object.Kind()
	if h.Object != nil && h.Object.Bucket != "" {
		where += " · " + h.Object.Bucket
	}
	if h.Object != nil && h.Object.Provider == "local" {
		where = s.object.Kind() + " · " + h.Object.LocalPath
	}
	ui.Row().Style(style.Padding(8, 12), style.Gap(8), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		a.hostIcon(s.Host, 14, theme.Accent)
		ui.Text(h.Name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true))
		widgets.Muted(where).Style(style.FontSize(11.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f := &s.objects; f.busy != "" {
			ui.Spinner()
			widgets.Muted(f.busy).Style(style.FontSize(11.5), style.SingleLine(true))
		}
	})
}

// objectToolbar is the row above the table: the folder, the ways through
// it, and what is done with what is chosen.
func (a *App) objectToolbar(s *Session) {
	f := &s.objects
	ui.Row().Style(style.Padding(4, 8), style.Gap(4), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.pathEdit in a *ui.Signal and pass it
		textInput(&f.pathEdit).OnSubmit(func() {
			defer touch()

			a.objectOpen(s, f.pathEdit)
		}).Style(style.Grow(1))

		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if widgets.IconButton("arrow-up", locales.ParentFolder()).Clicked() && f.cwd != "" {
			a.objectOpen(s, objectUp(f.cwd))
		}
		widgets.IconButton("refresh-cw", locales.Refresh()).OnClick(func() {
			defer touch()

			a.objectOpen(s, f.cwd)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if widgets.IconButton("house", locales.HomeFolder()).Clicked() && s.object != nil {
			a.objectOpen(s, s.object.Home())
		}
		ui.Box().Style(style.Width(1), style.Height(16), style.Background(colors.line), style.Margin(0, 4))
		widgets.IconButton("upload", locales.UploadFiles()).OnClick(func() {
			defer touch()

			a.objectUpload(s, f.cwd)
		})
		names := f.chosenKeys()
		dl := widgets.IconButton("download", locales.Download())
		if len(names) != 1 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			dl.Style(ui.LiveOpacity(0.4))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if dl.Clicked() && len(names) == 1 {
			if e, ok := f.entry(names); ok && !e.Dir {
				a.objectDownload(s, e)
			}
		}
		widgets.IconButton("folder-plus", locales.NewFolder()).OnClick(func() {
			defer touch()

			a.askObjectFolder(s, f.cwd)
		})
		del := widgets.IconButton("trash-2", locales.Delete())
		if len(names) == 0 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			del.Style(ui.LiveOpacity(0.4))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if del.Clicked() && len(names) > 0 {
			a.askObjectDelete(s)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.loading {
			ui.Spinner()
		}
	})
}

// objectTable is the folder's entries, as the file panel's table is.
func (a *App) objectTable(s *Session) {
	c := ui.Current()
	f := &s.objects
	entries := f.entries
	f.table.Selection = &f.chosen
	f.table.Selected = &f.row
	f.table.Key = func(i int) any { return entries[i].Key }
	f.table.Label = func(i int) string { return entries[i].Name }
	zone := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
	if files := zone.DroppedFiles(); len(files) > 0 {
		a.objectUploadPaths(s, f.cwd, files)
	}
	// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
	if zone.FileDragOver() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		zone.Border(2, theme.Accent).Background(theme.Accent.Alpha(0.06))
	}
	zone.Children(func() {
		if len(entries) == 0 && !f.loading {
			widgets.Muted(locales.ObjectEmpty()).Style(style.Padding(12, 14))
		}
		// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: tableView(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
		t := tableView(&f.table, objectColumns(), len(entries), func(row, col int) {
			e := entries[row]
			switch col {
			case 0:
				// The icons are the file panel's: the folder's, and the one
				// the icon theme gives the name's type.
				ui.Row().Style(style.Gap(6)).Children(func() {
					a.fileIcon(e.Name, e.Dir, false, false)
					name := e.Name
					if e.Dir {
						name += "/"
					}
					ui.Text(name).Style(style.SingleLine(true))
				})
			case 1:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !e.Dir {
					ui.Text(formatSize(e.Size))
				}
			case 2:
				ui.Text(objectKind(e)).Style(style.SingleLine(true))
			case 3:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !e.ModTime.IsZero() {
					ui.Text(e.ModTime.Local().Format("2006/01/02 15:04")).Style(style.SingleLine(true))
				}
			}
		}).Style(style.Grow(1))
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if t.Submitted() && f.row >= 0 && f.row < len(entries) {
			e := entries[f.row]
			if e.Dir {
				a.objectOpen(s, e.Key)
			} else {
				a.objectDownload(s, e)
			}
		}
		del := f.table.Shortcut(0, ui.KeyDelete)
		del = f.table.Shortcut(ui.Cmd, ui.KeyBackspace) || del
		if del && f.chosen.Len() > 0 {
			a.askObjectDelete(s)
		}
		t.ContextMenu(func(m *ui.Menu) {
			names := f.chosenKeys()
			if e, ok := f.entry(names); ok {
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if e.Dir {
					m.Item(locales.OpenFolder()).OnClick(func() {
						defer touch()

						a.objectOpen(s, e.Key)
					})
				} else if m.Item(locales.Download()).Chosen() {
					a.objectDownload(s, e)
				}
				m.Separator()
			}
			m.Item(locales.NewFolder()).OnClick(func() {
				defer touch()

				a.askObjectFolder(s, f.cwd)
			})
			m.Item(locales.UploadFiles()).OnClick(func() {
				defer touch()

				a.objectUpload(s, f.cwd)
			})
			m.Separator()
			m.Item(locales.Refresh()).OnClick(func() {
				defer touch()

				a.objectOpen(s, f.cwd)
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if len(names) == 1 && m.Item(locales.CopyPath()).Chosen() {
				c.WriteClipboard("/" + names[0])
			}
		})
	})
}

// askObjectDelete asks whether to delete what the panel chose.
func (a *App) askObjectDelete(s *Session) {
	f := &s.objects
	var entries []objectstore.Entry
	for _, e := range f.entries {
		if f.chosen.Has(e.Key) {
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		return
	}
	a.objectDeleteAsk = &objectDeleteAsk{open: true, s: s, entries: entries}
}

// askObjectFolder asks for the name of a folder to make in dir.
func (a *App) askObjectFolder(s *Session, dir string) {
	a.objectPrompt = &objectPrompt{
		open: true, title: locales.ObjectFolderName(), value: "",
		onOK: func(name string) {
			if name = strings.TrimSpace(name); name != "" {
				a.objectMkdir(s, dir, name)
			}
		},
	}
}

// objectDialogs draws the panel's dialogs, and does what they were asked.
func (a *App) objectDialogs() {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p := a.objectPrompt; p != nil {
		open := p.open
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
		modal(&open, func() {
			ui.Column().Style(style.Width(360), style.Gap(12)).Children(func() {
				ui.Text(p.title).Style(style.FontSize(15), style.FontWeight(style.Bold))
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep p.value in a *ui.Signal and pass it
				textInput(&p.value).OnSubmit(func() {
					defer touch()

					open = false
				})
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()

						open = false
					})
					ui.Button(locales.Ok()).OnClick(func() {
						defer touch()

						open = false
					})
				})
			})
		})
		if !open {
			if p.open && p.onOK != nil {
				p.onOK(p.value)
			}
			a.objectPrompt = nil
		} else {
			p.open = open
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d := a.objectDeleteAsk; d != nil {
		open := d.open
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		modal(&open, func() {
			ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
				ui.Text(locales.Delete()).Style(style.FontSize(15), style.FontWeight(style.Bold))
				ui.Textf(locales.ObjectDeleteAsk(), len(d.entries))
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()

						open = false
					})
					ui.Button(locales.Delete()).OnClick(func() {
						defer touch()

						open = false
						a.objectDelete(d.s, d.entries)
					})
				})
			})
		})
		if !open {
			a.objectDeleteAsk = nil
		} else {
			d.open = open
		}
	}
}
