package app

import (
	"cmp"
	"context"
	"path"
	"strings"

	"finallyshell/internal/remotefs"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
)

// fileState is the file panel of a session: what its folders hold, and
// the tree beside them (filebrowser.go).
type fileState struct {
	browserState
}

type sftpError struct{ err error }

func (e *sftpError) Error() string { return "sftp: " + e.err.Error() }

type dirError struct {
	dir string
	err error
}

func (e *dirError) Error() string { return e.dir + ": " + e.err.Error() }

func fileErrorText(err error) string {
	switch e := err.(type) {
	case *sftpError:
		return locales.SftpUnavailable(e.err.Error())
	case *dirError:
		return locales.CannotOpenFolder(e.dir, e.err.Error())
	}
	return err.Error()
}

func (f *fileState) init() { f.browserState.init() }

// sftpDir reads a folder of the server the client is on.
func sftpDir(sc *sftp.Client) browserDir {
	return func(ctx context.Context, dir string) ([]remotefs.Entry, error) {
		return remotefs.ReadDir(sc, dir)
	}
}

// openDir lists dir in the table and makes it the current directory.
func (a *App) openDir(s *Session, dir string) { a.listDir(s, dir, false) }

// listDir is openDir; quiet leaves the panel as it was, with no error,
// when dir can't be read, as when it follows the shell into a folder
// SFTP can't open.
func (a *App) listDir(s *Session, dir string, quiet bool) {
	sc := s.sftp
	if sc == nil {
		return
	}
	a.listFolder(&s.files.browserState, sftpDir(sc), s.ctx, dir, quiet,
		func(dir string) { a.loadSubdirs(s, dir) })
}

// refreshIfShowing lists dir again when the session shows it.
func (a *App) refreshIfShowing(s *Session, dir string) {
	if s.files.cwd == dir {
		a.openDir(s, dir)
	}
	delete(s.files.subdirs, dir)
}

// loadSubdirs reads the directories in dir, for the tree.
func (a *App) loadSubdirs(s *Session, dir string) {
	sc := s.sftp
	if sc == nil {
		return
	}
	a.loadSubdirsInto(&s.files.browserState, sftpDir(sc), s.ctx, dir)
}

func dirNames(dir string, entries []remotefs.Entry) []string {
	names := []string{}
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, treePath(path.Join(dir, e.Name)))
		}
	}
	return names
}

// treePath names a folder in the panel's tree: a drive letter on a
// Windows server is upper case, as its real path gives it, though the
// root lists the drives in either case.
func treePath(p string) string {
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' && ('a' <= p[1] && p[1] <= 'z') {
		p = "/" + strings.ToUpper(p[1:2]) + p[2:]
	}
	return p
}

// compareEntries orders two entries of the same kind, two files or two
// folders, by the column whose ID is by: by their names for "name" and
// for none, and by what the column shows otherwise.
func compareEntries(by string, x, y remotefs.Entry) int {
	switch by {
	case "size":
		return cmp.Compare(x.Size, y.Size)
	case "type":
		return strings.Compare(entryKind(x), entryKind(y))
	case "modified":
		return x.ModTime.Compare(y.ModTime)
	case "perms":
		return cmp.Compare(x.Mode.Perm(), y.Mode.Perm())
	case "owner":
		if c := cmp.Compare(x.UID, y.UID); c != 0 {
			return c
		}
		return cmp.Compare(x.GID, y.GID)
	}
	return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
}

func entryKind(e remotefs.Entry) string {
	switch {
	case e.IsDir():
		return locales.KindFolder()
	case e.Broken:
		return locales.KindBrokenLink()
	case e.Link:
		return locales.KindLink()
	}
	if ext := path.Ext(e.Name); len(ext) > 1 && len(ext) <= 8 && strings.Trim(ext[1:], "0123456789") != "" {
		return locales.KindExtFile(strings.ToUpper(ext[1:]))
	}
	return locales.KindFile()
}

func fileColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "name", Title: locales.ColName(), MinWidth: 160, Sortable: true},
		{ID: "size", Title: locales.ColSize(), Width: 90, Align: style.End, Sortable: true},
		{ID: "type", Title: locales.ColType(), Width: 90, Sortable: true},
		{ID: "modified", Title: locales.ColModified(), Width: 140, Sortable: true},
		{ID: "perms", Title: locales.ColPermissions(), Width: 100, Sortable: true},
		{ID: "owner", Title: locales.ColOwner(), Width: 96, Sortable: true},
	}
}

// filePanel browses the active session's server over SFTP. It is a data
// view: a folder read only makes the panel again, not the whole window
// (and its terminal).
func (a *App) filePanel() {
	dataView(a.filePanelView)
}

func (a *App) filePanelView() {
	s := a.connSession()
	if s == nil || s.isNewTab() {
		return
	}
	if s.isLocal() {
		localUnavailable()
		return
	}
	f := &s.files
	ui.Column().Key(s.ID).Style(style.Grow(1)).Children(func() {
		ui.Row().Style(style.Padding(4, 8), style.Gap(4), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.pathEdit in a *ui.Signal and pass it
			textInput(&f.pathEdit).OnSubmit(func() {
				defer touch()

				a.openDir(s, f.pathEdit)
			}).Style(style.Grow(1))

			widgets.IconButton("arrow-up", locales.ParentFolder()).OnClick(func() {
				defer touch()

				if f.cwd != "" {
					a.openDir(s, path.Dir(f.cwd))
				}
			})
			widgets.IconButton("refresh-cw", locales.Refresh()).OnClick(func() {
				defer touch()

				if f.cwd != "" {
					a.openDir(s, f.cwd)
				}
			})
			widgets.IconButton("house", locales.HomeFolder()).OnClick(func() {
				defer touch()

				if s.sftp != nil {
					if home, err := s.sftp.Getwd(); err == nil {
						a.openDir(s, home)
					}
				}
			})
			if !s.isSFTP() {
				a.followButton(s)
			}
			ui.Box().Style(style.Width(1), style.Height(16), style.Background(colors.line), style.Margin(0, 4))
			// Their context menus also have the archive transfers.
			uploadMenu := func(m *ui.Menu) { a.uploadMenuItems(m, s, f.cwd) }
			widgets.IconButton("upload", locales.UploadFiles()).ContextMenu(uploadMenu).OnClick(func() {
				defer touch()

				a.pickAndUpload(s, f.cwd, false)
			})
			widgets.IconButton("folder-up", locales.UploadFolder()).ContextMenu(uploadMenu).OnClick(func() {
				defer touch()

				a.pickAndUpload(s, f.cwd, true)
			})
			names := f.chosenNames()
			dl := widgets.IconButton("download", locales.Download())
			dl.ContextMenu(func(m *ui.Menu) { a.downloadMenuItems(m, s, f.chosenNames()) })
			if len(names) == 0 {
				dl.Style(ui.LiveOpacity(0.4))
			}
			dl.OnClick(func() {
				defer touch()

				if names := f.chosenNames(); len(names) > 0 {
					a.download(s, names, "")
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if f.loading {
				ui.Spinner()
			}
			ui.Box().Style(style.Width(1), style.Height(16), style.Background(colors.line), style.Margin(0, 4))
			a.downloadsButton()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.err != nil {
			ui.Text(fileErrorText(f.err)).Style(style.TextColor(theme.Danger), style.Padding(4, 10))
		}
		// TODO(mygo 1.0): ui.Split takes a signal in 1.0, not a pointer: keep a.treeWidth in a *ui.Signal and pass it
		// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
		split := splitPanes(&a.treeWidth, false, false, func() { a.dirTree(s) }, func() { a.fileTable(s) }).Reset(defaultTreeWidth)
		split.Style(style.Grow(1))
		a.splitMoved(split, &a.treeWidth, treeLimits)
	})
}

// dropZone makes e take files dropped from the system's file manager, to
// upload them into dir, and outlines it while they are over it.
func (a *App) dropZone(e ui.Element, s *Session, dir string) {
	e.OnFileDrop(func(files []string) {
		defer touch()

		if len(files) > 0 && dir != "" {
			a.upload(s, files, dir)
		}
	})
	over := ui.NewSignal(false)
	e.OnFileDragOver(func(in bool) {
		over.Set(in && dir != "")
	})
	e.Style(style.Dynamic(func() style.Attr {
		if !over.Get() {
			return style.Attr{}
		}
		return style.Of(style.BorderWidth(2), style.BorderColor(theme.Accent), style.Background(theme.Accent.Alpha(0.06)))
	}))
}

func (a *App) dirTree(s *Session) {
	f := &s.files
	a.folderTree(&f.browserState, func(dir string) { a.loadSubdirs(s, dir) },
		func(row ui.Element, dir string) {
			a.dropZone(row, s, dir)
			row.ContextMenu(func(m *ui.Menu) { a.treeMenu(m, s, dir) })
		},
		func(dir string) { a.openDir(s, dir) })
}

func (a *App) fileTable(s *Session) {
	f := &s.files
	zone := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	a.dropZone(zone, s, f.cwd)
	fileMenu := func(m *ui.Menu) {
		names := f.chosenNames()
		if e, ok := f.entry(names); ok && editable(e) {
			m.Item(locales.Edit()).OnClick(func() {
				defer touch()

				a.openRemoteFile(s, path.Join(f.cwd, e.Name))
			})
			m.Separator()
		}
		a.downloadMenuItems(m, s, names)
		if targets := a.copyTargets(s); len(names) > 0 && len(targets) > 0 {
			m.Submenu(locales.CopyToSession(), func(m *ui.Menu) {
				for _, t := range targets {
					dst := t
					m.Item(dst.label() + "  " + dst.files.cwd).OnClick(func() {
						defer touch()

						a.copyToSession(s, names, dst)
					})
				}
			})
		}
		m.Separator()
		a.uploadMenuItems(m, s, f.cwd)
		m.Separator()
		m.Item(locales.NewFolder()).OnClick(func() {
			defer touch()

			a.askNew(s, f.cwd, opMkdir)
		})
		m.Item(locales.NewFile()).OnClick(func() {
			defer touch()

			a.askNew(s, f.cwd, opCreate)
		})
		m.Separator()
		e, one := f.entry(names)
		m.Item(locales.Rename()).Shortcut(0, ui.KeyF2).Disabled(!one).OnClick(func() {
			defer touch()

			if one {
				a.askRename(s, path.Join(f.cwd, e.Name), e.IsDir())
			}
		})
		m.Item(locales.Delete()).Shortcut(0, ui.KeyDelete).Disabled(len(names) == 0).OnClick(func() {
			defer touch()

			if len(names) > 0 {
				a.askDeleteChosen(s)
			}
		})
		m.Separator()
		m.Item(locales.Refresh()).OnClick(func() {
			defer touch()

			a.openDir(s, f.cwd)
		})
		if len(names) == 1 {
			m.Item(locales.CopyPath()).OnClick(func() {
				defer touch()

				ui.Current().WriteClipboard(path.Join(f.cwd, names[0]))
			})
		}
	}
	f.table.CellMenu = func(m *ui.Menu, row, col int) {
		if row >= 0 && row < len(f.entries) {
			if name := f.entries[row].Name; !f.chosen.Has(name) {
				f.chosen.Clear()
				f.chosen.Add(name)
			}
			f.row = row
		}
		fileMenu(m)
	}
	a.browserTable(&f.browserState, fileColumns(), zone, func(e remotefs.Entry) {
		// A double click or Enter opens a folder, or a file in the editor.
		if e.IsDir() {
			a.openDir(s, path.Join(f.cwd, e.Name))
		} else if editable(e) {
			a.openRemoteFile(s, path.Join(f.cwd, e.Name))
		}
	}, func(t ui.Element) {
		// F2 renames the row chosen; Delete, or Cmd+Backspace as in
		// Finder, deletes those chosen.
		t.OnShortcut(0, ui.KeyF2, func() {
			defer touch()

			if e, ok := f.entry(f.chosenNames()); ok {
				a.askRename(s, path.Join(f.cwd, e.Name), e.IsDir())
			}
		})
		t.OnShortcut(0, ui.KeyDelete, func() {
			defer touch()

			if f.chosen.Len() > 0 {
				a.askDeleteChosen(s)
			}
		})
		t.OnShortcut(ui.Cmd, ui.KeyBackspace, func() {
			defer touch()

			if f.chosen.Len() > 0 {
				a.askDeleteChosen(s)
			}
		})
		t.ContextMenu(func(m *ui.Menu) { fileMenu(m) })
	})
}
