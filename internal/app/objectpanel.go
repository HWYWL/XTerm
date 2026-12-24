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

		widgets.IconButton("arrow-up", locales.ParentFolder()).OnClick(func() {
			defer touch()
			if f.cwd != "" {
				a.objectOpen(s, objectUp(f.cwd))
			}
		})
		widgets.IconButton("refresh-cw", locales.Refresh()).OnClick(func() {
			defer touch()

			a.objectOpen(s, f.cwd)
		})
		widgets.IconButton("house", locales.HomeFolder()).OnClick(func() {
			defer touch()
			if s.object != nil {
				a.objectOpen(s, s.object.Home())
			}
		})
		ui.Box().Style(style.Width(1), style.Height(16), style.Background(colors.line), style.Margin(0, 4))
		widgets.IconButton("upload", locales.UploadFiles()).OnClick(func() {
			defer touch()

			a.objectUpload(s, f.cwd)
		})
		names := f.chosenKeys()
		dl := widgets.IconButton("download", locales.Download())
		if len(names) != 1 {
			dl.Style(ui.LiveOpacity(0.4))
		}
		dl.OnClick(func() {
			defer touch()
			if keys := f.chosenKeys(); len(keys) == 1 {
				if e, ok := f.entry(keys); ok && !e.Dir {
					a.objectDownload(s, e)
				}
			}
		})
		widgets.IconButton("folder-plus", locales.NewFolder()).OnClick(func() {
			defer touch()

			a.askObjectFolder(s, f.cwd)
		})
		del := widgets.IconButton("trash-2", locales.Delete())
		if len(names) == 0 {
			del.Style(ui.LiveOpacity(0.4))
		}
		del.OnClick(func() {
			defer touch()
			if len(f.chosenKeys()) > 0 {
				a.askObjectDelete(s)
			}
		})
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
	dragOver := ui.NewSignal(false)
	zone := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Dynamic(func() style.Attr {
		if dragOver.Get() {
			return style.Of(style.BorderWidth(2), style.BorderColor(theme.Accent), style.Background(theme.Accent.Alpha(0.06)))
		}
		return style.Attr{}
	}))
	zone.OnFileDragOver(func(over bool) {
		dragOver.Set(over)
	})
	zone.OnFileDrop(func(files []string) {
		defer touch()
		if len(files) > 0 {
			a.objectUploadPaths(s, f.cwd, files)
		}
	})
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
		if f.table.Submitted() && f.row >= 0 && f.row < len(entries) {
			e := entries[f.row]
			if e.Dir {
				a.objectOpen(s, e.Key)
			} else {
				a.objectDownload(s, e)
			}
		}
		delRow := func() {
			if f.chosen.Len() > 0 {
				a.askObjectDelete(s)
			}
		}
		t.OnShortcut(0, ui.KeyDelete, func() {
			defer touch()
			delRow()
		})
		t.OnShortcut(ui.Cmd, ui.KeyBackspace, func() {
			defer touch()
			delRow()
		})
		t.ContextMenu(func(m *ui.Menu) {
			names := f.chosenKeys()
			if e, ok := f.entry(names); ok {
				if e.Dir {
					m.Item(locales.OpenFolder()).OnClick(func() {
						defer touch()

						a.objectOpen(s, e.Key)
					})
				} else {
					m.Item(locales.Download()).OnClick(func() {
						defer touch()
						a.objectDownload(s, e)
					})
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
			if len(names) == 1 {
				m.Item(locales.CopyPath()).OnClick(func() {
					defer touch()
					c.WriteClipboard("/" + names[0])
				})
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
		modal(&p.open, func() {
			ui.Column().Style(style.Width(360), style.Gap(12)).Children(func() {
				ui.Text(p.title).Style(style.FontSize(15), style.FontWeight(style.Bold))
				ok := func() {
					p.open = false
					a.objectPrompt = nil
					if p.onOK != nil {
						p.onOK(p.value)
					}
				}
				textInput(&p.value).OnSubmit(func() {
					defer touch()
					ok()
				})
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()
						p.open = false
						a.objectPrompt = nil
					})
					ui.Button(locales.Ok()).OnClick(func() {
						defer touch()
						ok()
					})
				})
			})
		})
		if !p.open {
			a.objectPrompt = nil
		}
	}
	if d := a.objectDeleteAsk; d != nil {
		modal(&d.open, func() {
			ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
				ui.Text(locales.Delete()).Style(style.FontSize(15), style.FontWeight(style.Bold))
				ui.Textf(locales.ObjectDeleteAsk(), len(d.entries))
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					ui.Button(locales.Cancel()).OnClick(func() {
						defer touch()
						d.open = false
						a.objectDeleteAsk = nil
					})
					ui.Button(locales.Delete()).OnClick(func() {
						defer touch()
						d.open = false
						a.objectDeleteAsk = nil
						a.objectDelete(d.s, d.entries)
					})
				})
			})
		})
		if !d.open {
			a.objectDeleteAsk = nil
		}
	}
}
