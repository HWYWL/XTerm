package app

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"finallyshell/internal/remotefs"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
)

// settled waits for the file panel to be done: no dialog at work or going
// out, the folder read.
func (f *editorFixture) settled(t *testing.T) {
	t.Helper()
	f.p.until(t, "the file panel", func() bool {
		d := f.a.fileDlg
		return (d == nil || !d.busy && !d.motion.goingOut()) && !f.s.files.loading && len(f.s.files.treeBusy) == 0
	})
	// Let the dialog layer that just closed leave the frames before the
	// panel takes a click.
	for range 5 {
		f.tt.Frame()
	}
}

func (f *editorFixture) exists(name string) bool {
	_, err := os.Lstat(filepath.Join(f.dir, name))
	return err == nil
}

// menu right-clicks the row of name and chooses item from its menu.
func (f *editorFixture) menu(t *testing.T, name, item string) {
	t.Helper()
	// A dialog that just closed may still be playing its exit over the
	// panel for a few frames; wait for the right-click to reach the row.
	for range 60 {
		f.tt.RightClickAt(ptOf(rowCenter(t, f.tt, name)))
		if f.tt.SystemMenu() != nil || menuOpen(f.tt) {
			break
		}
		f.tt.Frame()
	}
	if err := chooseMenuItem(f.tt, item); err != nil {
		t.Fatalf("%s: %v; menu %q", name, err, menuLabels(f.tt))
	}
	f.tt.Frame()
}

// treeMenu scrolls the folder tree to the folder p, right-clicks it and
// chooses item from its menu.
func (f *editorFixture) treeMenu(t *testing.T, p, item string) {
	t.Helper()
	f.showInTree(t, p)
	f.menu(t, path.Base(p), item)
}

func (f *editorFixture) showInTree(t *testing.T, p string) {
	t.Helper()
	tree := &f.s.files.tree
	base := path.Base(p)
	for i := range tree.Rows() {
		if tree.Item(i) == p {
			// A virtual tree scrolls to a far row over frames, measuring
			// the rows above it; aim it again each frame until it shows.
			for range 5000 {
				tree.List.ScrollIntoView(i)
				f.tt.Frame()
				if _, ok := f.tt.Find(base); ok {
					return
				}
			}
			t.Fatalf("%s is not shown after scrolling to row %d; texts %q", p, i, f.tt.Texts())
		}
	}
	t.Fatalf("%s is not in the tree", p)
}

// The table's menu, F2 and Delete rename, create and delete files, and
// the table chooses what was renamed or made.
func TestFileOpsInTable(t *testing.T) {
	f := newEditorFixture(t)
	a, tt, s := f.a, f.tt, f.s

	f.menu(t, "app.yaml", locales.Rename())
	d := a.fileDlg
	if d == nil || d.op != opRename || d.name != "app.yaml" || !tt.HasText(locales.RenameFileTitle("app.yaml")) {
		t.Fatalf("dialog %+v; texts %q", d, tt.Texts())
	}
	saveShot(t, tt, "file-rename-en.png")
	// The name without its extension is chosen: typing replaces it.
	tt.Type("config")
	tt.Key(0, ui.KeyEnter)
	f.settled(t)
	if a.fileDlg != nil || f.exists("app.yaml") || !f.exists("config.yaml") {
		t.Fatalf("dialog %+v; app.yaml %v, config.yaml %v", a.fileDlg, f.exists("app.yaml"), f.exists("config.yaml"))
	}
	if got := s.files.chosenNames(); !slices.Equal(got, []string{"config.yaml"}) {
		t.Errorf("chosen %q", got)
	}
	if got := f.read(t, "config.yaml"); got != appYAML {
		t.Errorf("config.yaml holds %q", got)
	}

	// A taken name: the dialog says so and stays, and nothing changes.
	f.menu(t, "config.yaml", locales.Rename())
	a.fileDlg.name = "deploy.sh"
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatal(err)
	}
	f.settled(t)
	if a.fileDlg == nil || !tt.HasText(locales.FileNameTaken("deploy.sh")) {
		t.Fatalf("no error; texts %q", tt.Texts())
	}
	if f.read(t, "deploy.sh") != deployScript || f.read(t, "config.yaml") != appYAML {
		t.Error("a rename onto a taken name changed the files")
	}
	saveShot(t, tt, "file-rename-taken-en.png")
	// A name with a slash is refused before it goes to the server.
	a.fileDlg.name = "a/b"
	frame(tt)
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(locales.BadFileName()) {
		t.Errorf("no error for a/b; texts %q", tt.Texts())
	}
	tt.Click(locales.Cancel())
	f.settled(t)
	if a.fileDlg != nil {
		t.Fatal("Cancel left the dialog")
	}

	// New folder and new file, chosen once made.
	for _, c := range []struct{ item, name string }{{locales.NewFolder(), "logs"}, {locales.NewFile(), "notes.md"}} {
		f.menu(t, "deploy.sh", c.item)
		if a.fileDlg == nil || a.fileDlg.name != "" {
			t.Fatalf("%s: dialog %+v", c.item, a.fileDlg)
		}
		tt.Type(c.name)
		tt.Key(0, ui.KeyEnter)
		f.settled(t)
		if a.fileDlg != nil || !f.exists(c.name) {
			t.Fatalf("%s: %s not made; dialog %+v", c.item, c.name, a.fileDlg)
		}
		if got := s.files.chosenNames(); !slices.Equal(got, []string{c.name}) {
			t.Errorf("%s: chosen %q", c.item, got)
		}
	}
	if fi, err := os.Stat(filepath.Join(f.dir, "logs")); err != nil || !fi.IsDir() {
		t.Errorf("logs: %v", err)
	}

	// F2 renames the row chosen.
	tt.ClickAt(ptOf(rowCenter(t, tt, "legacy.ini")))
	tt.Key(0, ui.KeyF2)
	frame(tt)
	if a.fileDlg == nil || a.fileDlg.op != opRename || a.fileDlg.old != "legacy.ini" {
		t.Fatalf("F2: dialog %+v", a.fileDlg)
	}
	tt.Key(0, ui.KeyEscape)
	f.settled(t)
	if a.fileDlg != nil {
		t.Fatal("Escape left the dialog")
	}

	// Delete asks, for a folder with what it holds, and deletes.
	os.WriteFile(filepath.Join(f.dir, "logs", "app.log"), []byte("x"), 0o644)
	tt.ClickAt(ptOf(rowCenter(t, tt, "logs")))
	tt.Key(0, ui.KeyDelete)
	frame(tt)
	if a.fileDlg == nil || a.fileDlg.op != opDelete || !tt.HasText(locales.DeleteFileTitle("logs")) || !tt.HasText(locales.DeleteFoldersBody(1)) {
		t.Fatalf("Delete: dialog %+v; texts %q", a.fileDlg, tt.Texts())
	}
	saveShot(t, tt, "file-delete-en.png")
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	f.settled(t)
	if a.fileDlg != nil || f.exists("logs") {
		t.Fatalf("logs not deleted; dialog %+v", a.fileDlg)
	}
	if slices.ContainsFunc(s.files.entries, func(e remotefs.Entry) bool { return e.Name == "logs" }) {
		t.Error("the table still lists logs")
	}

	// Several at once, from the menu.
	s.files.chosen.Clear()
	s.files.chosen.Add("notes.md")
	s.files.chosen.Add("big.log")
	f.menu(t, "notes.md", locales.Delete())
	if !tt.HasText(locales.DeleteFilesTitle(2)) || !tt.HasText(locales.DeleteFilesBody(2)) {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Click(locales.Delete())
	f.settled(t)
	if f.exists("notes.md") || f.exists("big.log") || !f.exists("deploy.sh") {
		t.Errorf("notes.md %v, big.log %v, deploy.sh %v", f.exists("notes.md"), f.exists("big.log"), f.exists("deploy.sh"))
	}

	// A delete that fails half way asks again for what is left: here
	// ghost isn't there, so the first try removes legacy.ini and fails.
	a.askDelete(s, f.remote, []string{"legacy.ini", "ghost"}, false)
	frame(tt)
	tt.Click(locales.Delete())
	f.settled(t)
	if a.fileDlg == nil || a.fileDlg.err == nil || f.exists("legacy.ini") {
		t.Fatalf("dialog %+v; legacy.ini %v", a.fileDlg, f.exists("legacy.ini"))
	}
	if !slices.Equal(a.fileDlg.names, []string{"ghost"}) || !tt.HasText(locales.DeleteFileTitle("ghost")) {
		t.Fatalf("left %q; texts %q", a.fileDlg.names, tt.Texts())
	}
	os.WriteFile(filepath.Join(f.dir, "ghost"), nil, 0o644)
	tt.Click(locales.Delete())
	f.settled(t)
	if a.fileDlg != nil || f.exists("ghost") {
		t.Fatalf("the second try: dialog %+v; ghost %v", a.fileDlg, f.exists("ghost"))
	}

	// The dialogs in Chinese.
	f.p.SetLocale("zh-Hans")
	f.menu(t, "deploy.sh", locales.Rename())
	if !tt.HasText("重命名“deploy.sh”") {
		t.Errorf("Chinese: texts %q", tt.Texts())
	}
	saveShot(t, tt, "file-rename-zh.png")
	tt.Key(0, ui.KeyEscape)
	f.settled(t)
	tt.ClickAt(ptOf(rowCenter(t, tt, "deploy.sh")))
	tt.Key(0, ui.KeyDelete)
	frame(tt)
	if !tt.HasText("删除“deploy.sh”？") || !tt.HasText("将从服务器上删除，无法撤销。") {
		t.Errorf("Chinese: texts %q", tt.Texts())
	}
	saveShot(t, tt, "file-delete-zh.png")
}

// The folder tree's menu acts on the folder right-clicked, not on the
// current one, and the panel follows a current folder renamed or deleted.
func TestFileOpsInTree(t *testing.T) {
	f := newEditorFixture(t)
	a, tt, s := f.a, f.tt, f.s
	for _, d := range []string{"srv/www", "docs"} {
		os.MkdirAll(filepath.Join(f.dir, d), 0o755)
	}
	// In docs, srv shows in the tree alone, not in the table.
	a.openDir(s, f.remote)
	f.settled(t)
	a.openDir(s, f.rp("docs"))
	f.settled(t)
	docs := s.files.cwd

	f.treeMenu(t, f.rp("srv"), locales.NewFolder())
	if a.fileDlg == nil || a.fileDlg.dir != f.rp("srv") {
		t.Fatalf("dialog %+v", a.fileDlg)
	}
	tt.Type("cache")
	tt.Key(0, ui.KeyEnter)
	f.settled(t)
	if !f.exists("srv/cache") || s.files.cwd != docs {
		t.Fatalf("srv/cache %v; cwd %s", f.exists("srv/cache"), s.files.cwd)
	}

	// Renaming a folder that isn't current leaves the current one.
	f.treeMenu(t, f.rp("srv"), locales.Rename())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("service")
	tt.Key(0, ui.KeyEnter)
	f.settled(t)
	if !f.exists("service/cache") || f.exists("srv") || s.files.cwd != docs {
		t.Fatalf("service/cache %v, srv %v; cwd %s", f.exists("service/cache"), f.exists("srv"), s.files.cwd)
	}
	if !tt.HasText("service") || tt.HasText("srv") {
		t.Errorf("the tree: texts %q", tt.Texts())
	}

	// Renaming a folder the current one is in follows it.
	a.openDir(s, f.rp("service", "www"))
	f.settled(t)
	f.treeMenu(t, f.rp("service"), locales.Rename())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("svc")
	tt.Key(0, ui.KeyEnter)
	f.settled(t)
	if want := f.rp("svc", "www"); s.files.cwd != want || s.files.err != nil {
		t.Fatalf("cwd %s, want %s; err %v", s.files.cwd, want, s.files.err)
	}
	if !s.files.tree.Open.Has(f.rp("svc")) || s.files.tree.Open.Has(f.rp("service")) {
		t.Error("the tree's open folders didn't follow the rename")
	}

	// Deleting it goes to the folder it was in.
	f.treeMenu(t, f.rp("svc"), locales.Delete())
	if !tt.HasText(locales.DeleteFileTitle("svc")) {
		t.Fatalf("texts %q", tt.Texts())
	}
	saveShot(t, tt, "tree-delete-en.png")
	tt.Click(locales.Delete())
	f.settled(t)
	if f.exists("svc") || s.files.cwd != f.remote || s.files.err != nil {
		t.Fatalf("svc %v; cwd %s; err %v", f.exists("svc"), s.files.cwd, s.files.err)
	}

	// The root has no Rename or Delete.
	f.showInTree(t, "/")
	tt.RightClickAt(ptOf(rowCenter(t, tt, "/")))
	if menu := menuLabels(tt); slices.Contains(menu, locales.Rename()) || slices.Contains(menu, locales.Delete()) || !slices.Contains(menu, locales.NewFolder()) {
		t.Errorf("menu of /: %q", menu)
	}
	closeMenu(tt)
}

// The file dialog takes half the window, within its least and greatest
// widths: its least width where the window is not known.
func TestFileDialogWidth(t *testing.T) {
	for _, c := range []struct {
		win  int
		want float32
	}{
		{0, 400},
		{600, 400},
		{800, 400},
		{1000, 500},
		{1120, 560},
		{1920, 560},
	} {
		if got := fileDialogWidth(c.win); got != c.want {
			t.Errorf("window %d: %v wide, want %v", c.win, got, c.want)
		}
	}
}

// The file dialog widens with its window, as the window resizes.
func TestFileDialogFollowsTheWindow(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "web-1", "45.56.78.90")
	s.sftp = &sftp.Client{} // enough for the dialog to stay open
	a.active = 0
	a.fileDlg = &fileDialog{sess: s, op: opRename, dir: "/", old: "app.yaml", name: "app.yaml"}
	title := locales.RenameFileTitle("app.yaml")

	p.winW, p.winH = 1280, 820
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	frame(tt)
	if r, ok := tt.Find(title); !ok || r.W != 560 {
		t.Fatalf("the dialog is %v wide in 1280, ok %v; texts %q", r.W, ok, tt.Texts())
	}

	tt.Resize(float32(800), float32(820))
	p.winW = 800
	frame(tt)
	if r, ok := tt.Find(title); !ok || r.W != 400 {
		t.Fatalf("the dialog is %v wide in 800, ok %v", r.W, ok)
	}
}

// A click on the header of a column of the file table sorts the rows by
// what it shows, another turns the order over, and the folders go first
// either way.
func TestFileTableSortsByColumn(t *testing.T) {
	a, p := testApp(t)
	s := demoSession(a, "files", "127.0.0.1")
	a.active = 0
	s.files.entries = []remotefs.Entry{
		{Name: "zdir", Mode: fs.ModeDir | 0o755},
		{Name: "bbb.txt", Size: 10, Mode: 0o644},
		{Name: "aaa.log", Size: 200, Mode: 0o644},
		{Name: "ccc.bin", Size: 3000, Mode: 0o600},
	}
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	frame(tt)
	names := func() []string {
		out := make([]string, 0, len(s.files.entries))
		for _, e := range s.files.entries {
			out = append(out, e.Name)
		}
		return out
	}
	for _, tc := range []struct {
		header string
		want   []string
	}{
		{locales.ColSize(), []string{"zdir", "bbb.txt", "aaa.log", "ccc.bin"}},
		{locales.ColSize(), []string{"zdir", "ccc.bin", "aaa.log", "bbb.txt"}},
		{locales.ColName(), []string{"zdir", "aaa.log", "bbb.txt", "ccc.bin"}},
		{locales.ColName(), []string{"zdir", "ccc.bin", "bbb.txt", "aaa.log"}},
	} {
		if err := tt.Click(tc.header); err != nil {
			t.Fatalf("%s: %v; texts %q", tc.header, err, tt.Texts())
		}
		p.until(t, "the rows sorted by "+tc.header, func() bool {
			return slices.Equal(names(), tc.want)
		})
	}
}
