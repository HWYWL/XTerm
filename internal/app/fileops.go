package app

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"finallyshell/internal/remotefs"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fileOp is what a file dialog does on the server.
type fileOp int

const (
	opRename fileOp = iota
	opMkdir
	opCreate
	opDelete
)

// fileDialog asks for the name of a rename, a new folder or a new file,
// or whether to delete, in the file panel of sess, and shows how it went.
type fileDialog struct {
	sess  *Session
	op    fileOp
	dir   string   // the folder it happens in
	old   string   // the name renamed
	isDir bool     // what is renamed is a folder
	names []string // the names in dir a delete removes
	dirs  bool     // a delete removes folders, with what they hold
	name  string
	// selectStem selects the name without its extension as the dialog
	// opens, as Finder and Explorer do for a rename.
	selectStem bool

	busy   bool
	err    error
	cancel context.CancelFunc
	// motion is how the dialog comes in and goes out.
	motion dialogMotion
}

func (d *fileDialog) title() string {
	switch d.op {
	case opRename:
		return locales.RenameFileTitle(d.old)
	case opMkdir:
		return locales.NewFolder()
	case opCreate:
		return locales.NewFile()
	}
	if len(d.names) == 1 {
		return locales.DeleteFileTitle(d.names[0])
	}
	return locales.DeleteFilesTitle(len(d.names))
}

// askRename asks for a new name of the file or folder at p.
func (a *App) askRename(s *Session, p string, isDir bool) {
	if a.fileBackendOf(s) == nil || p == "/" || p == "" {
		return
	}
	name := path.Base(p)
	a.fileDlg = &fileDialog{sess: s, op: opRename, dir: path.Dir(p), old: name, isDir: isDir, name: name, selectStem: true}
}

// askNew asks for the name of a new folder or file in dir.
func (a *App) askNew(s *Session, dir string, op fileOp) {
	if a.fileBackendOf(s) == nil || dir == "" {
		return
	}
	a.fileDlg = &fileDialog{sess: s, op: op, dir: dir}
}

// askDelete asks before deleting the names in dir; dirs tells that some
// are folders.
func (a *App) askDelete(s *Session, dir string, names []string, dirs bool) {
	if a.fileBackendOf(s) == nil || dir == "" || len(names) == 0 {
		return
	}
	a.fileDlg = &fileDialog{sess: s, op: opDelete, dir: dir, names: names, dirs: dirs}
}

// askDeleteChosen asks before deleting the rows chosen in the table.
func (a *App) askDeleteChosen(s *Session) {
	f := &s.files
	names := f.chosenNames()
	dirs := false
	for _, e := range f.entries {
		// A link to a folder goes alone, as a file does.
		if f.chosen.Has(e.Name) && e.IsDir() && !e.Link {
			dirs = true
		}
	}
	a.askDelete(s, f.cwd, names, dirs)
}

// closeFileDialog makes d go out; hideFileDialog takes it off the window
// once it has.
func (a *App) closeFileDialog(d *fileDialog) {
	if d.cancel != nil {
		d.cancel()
	}
	if d.motion.goingOut() {
		return
	}
	d.motion.begin(time.Now())
	a.redraw()
}

// hideFileDialog takes d off the window at once, as the session it acts on
// being gone leaves no time to go out.
func (a *App) hideFileDialog(d *fileDialog) {
	if d.cancel != nil {
		d.cancel()
	}
	if a.fileDlg == d {
		a.fileDlg = nil
	}
}

// runFileDialog does what d asks on the files, in a goroutine. The
// dialog closes when it is done, or shows the error.
func (a *App) runFileDialog(d *fileDialog) {
	be := a.fileBackendOf(d.sess)
	if be == nil || d.busy {
		return
	}
	name := strings.TrimSpace(d.name)
	if d.op != opDelete && !remotefs.ValidName(name) {
		d.err = remotefs.ErrBadName
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.busy, d.err, d.cancel = true, nil, cancel
	go func() {
		var made string   // the new path of a rename, a folder or a file
		var gone []string // the paths a delete removed
		var err error
		switch d.op {
		case opRename:
			made, err = be.rename(ctx, d.dir, d.old, name)
		case opMkdir:
			made, err = be.mkdir(ctx, d.dir, name)
		case opCreate:
			made, err = be.create(ctx, d.dir, name)
		case opDelete:
			for _, n := range d.names {
				p := path.Join(d.dir, n)
				if err = be.removeAll(ctx, p); err != nil {
					break
				}
				gone = append(gone, p)
			}
		}
		a.post(func() {
			cancel()
			d.busy = false
			a.filesChanged(d, made, gone, err)
			// A delete that failed half way asks again for what is left
			// alone: what it removed is no longer there to remove.
			if d.op == opDelete {
				d.names = slices.DeleteFunc(d.names, func(n string) bool {
					return slices.Contains(gone, path.Join(d.dir, n))
				})
			}
			if a.fileDlg != d {
				return
			}
			if err == nil || remotefs.IsCanceled(err) {
				a.closeFileDialog(d)
				return
			}
			d.err = err
		})
	}()
}

// within reports whether p is dir or inside it.
func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// filesChanged shows the panel of d's session as d left the server: the
// folder it happened in read again, and the tree and the current folder
// moved off what was renamed or deleted. made is a rename's or a new
// item's path, and gone what a delete removed, even when it failed half
// way.
func (a *App) filesChanged(d *fileDialog, made string, gone []string, err error) {
	s := d.sess
	f := s.browserOf()
	cwd := f.cwd
	// moved moves the tree's folders under from to to, or forgets them
	// for "".
	moved := func(from, to string) {
		for k := range f.subdirs {
			if within(k, from) {
				delete(f.subdirs, k)
			}
		}
		var open []string
		for k := range f.tree.Open.All() {
			if within(k, from) {
				open = append(open, k)
			}
		}
		for _, k := range open {
			f.tree.Open.Remove(k)
			if to != "" {
				f.tree.Open.Add(to + strings.TrimPrefix(k, from))
			}
		}
	}
	switch d.op {
	case opRename:
		if err != nil {
			break
		}
		old := path.Join(d.dir, d.old)
		moved(old, made)
		if within(cwd, old) {
			cwd = made + strings.TrimPrefix(cwd, old)
		} else if cwd == d.dir {
			f.reveal = path.Base(made)
		}
	case opMkdir, opCreate:
		if err == nil && cwd == d.dir {
			f.reveal = path.Base(made)
		}
	case opDelete:
		for _, p := range gone {
			moved(p, "")
			if within(cwd, p) {
				cwd = d.dir
			}
		}
	}
	if _, loaded := f.subdirs[d.dir]; loaded && d.dir != cwd {
		a.reloadSubdirs(s, d.dir)
	}
	if cwd != "" {
		a.browse(s, cwd)
	}
}

// fileOpErrorText is what the file dialog says of err.
func fileOpErrorText(err error) string {
	var taken *remotefs.ExistsError
	switch {
	case errors.Is(err, remotefs.ErrBadName):
		return locales.BadFileName()
	case errors.As(err, &taken):
		return locales.FileNameTaken(taken.Name)
	}
	return err.Error()
}

// stemLength is the number of runes of name before its extension: all of
// it for a folder, or a name such as .bashrc.
func stemLength(name string, dir bool) int {
	if ext := path.Ext(name); !dir && ext != name {
		name = strings.TrimSuffix(name, ext)
	}
	return utf8.RuneCountInString(name)
}

// The file dialog takes this share of the window, within these widths, so
// that it follows a resize.
const (
	fileDialogShare    = 0.5
	fileDialogMinWidth = 400
	fileDialogMaxWidth = 560
)

// fileDialogWidth is how wide the file dialog is in a window win DIPs wide:
// its least width where win is not known.
func fileDialogWidth(win int) float32 {
	if win <= 0 {
		return fileDialogMinWidth
	}
	return min(max(float32(win)*fileDialogShare, fileDialogMinWidth), fileDialogMaxWidth)
}

// fileDialogView draws the file dialog, as a modal of the main window.
func (a *App) fileDialogView(d *fileDialog) {
	win, _ := a.plat.WindowSize(WindowMain)
	// TODO(mygo 1.0): .Width(fileDialogWidth(win)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(fileDialogWidth(win)), style.Gap(12)).Children(func() {
		ui.Text(d.title()).Style(style.FontSize(16), style.FontWeight(style.Bold))
		submit := false
		empty := false
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.op == opDelete {
			body := locales.DeleteFilesBody(len(d.names))
			if d.dirs {
				body = locales.DeleteFoldersBody(len(d.names))
			}
			ui.Text(body)
		} else {
			before := d.name
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.name in a *ui.Signal and pass it
			in := textInput(&d.name).Label(locales.FolderName()).AutoFocus()
			if d.selectStem {
				d.selectStem = false
				in.SetTextSelection(0, stemLength(d.name, d.isDir))
			}
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			submit = in.Submitted()
			if d.name != before {
				d.err = nil
			}
			empty = strings.TrimSpace(d.name) == ""
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.err != nil {
			ui.Text(fileOpErrorText(d.err)).Style(style.TextColor(theme.Danger), style.MaxLines(3))
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.busy {
				ui.Spinner()
				if d.op == opDelete {
					widgets.Muted(locales.DeletingFiles())
				}
			}
			ui.Spacer()
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.closeFileDialog(d)
			})
			ok := locales.Ok()
			if d.op == opDelete {
				ok = locales.Delete()
			}
			// TODO(mygo 1.0): this handler changes submit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.PrimaryButton(ok).Disabled(d.busy || empty).OnClick(func() {
				defer touch()

				submit = true
			})
		})
		if submit && !empty && !d.motion.goingOut() && a.fileDlg == d {
			a.runFileDialog(d)
		}
	})
}

// treeMenu is the context menu of the folder dir in the folder tree: it
// acts on dir, not on the current folder, and doesn't open it.
func (a *App) treeMenu(m *ui.Menu, s *Session, dir string) {
	c := ui.Current()
	f := &s.files
	m.Item(locales.OpenFolder()).OnClick(func() {
		defer touch()

		a.openDir(s, dir)
	})
	m.Separator()
	a.uploadMenuItems(m, s, dir)
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if dir != "/" && m.Item(locales.DownloadAsArchive()).Chosen() {
		a.downloadDirArchive(s, dir)
	}
	m.Separator()
	m.Item(locales.NewFolder()).OnClick(func() {
		defer touch()

		a.askNew(s, dir, opMkdir)
	})
	m.Item(locales.NewFile()).OnClick(func() {
		defer touch()

		a.askNew(s, dir, opCreate)
	})
	if dir != "/" {
		m.Separator()
		m.Item(locales.Rename()).OnClick(func() {
			defer touch()

			a.askRename(s, dir, true)
		})
		m.Item(locales.Delete()).OnClick(func() {
			defer touch()

			a.askDelete(s, path.Dir(dir), []string{path.Base(dir)}, true)
		})
	}
	m.Separator()
	m.Item(locales.Refresh()).OnClick(func() {
		defer touch()

		if dir == f.cwd {
			a.openDir(s, dir)
		} else {
			a.loadSubdirs(s, dir)
		}
	})
	m.Item(locales.CopyPath()).OnClick(func() {
		defer touch()

		c.WriteClipboard(dir)
	})
}
