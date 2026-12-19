package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"finallyshell/internal/config"

	"finallyshell/locales"
	"github.com/egoist/mygo/transfer"

	"github.com/egoist/mygo/ui"
)

// The notes page lists the documents in the notes folder, opens one in
// the main area, previews Markdown and saves the editor's text.
func TestNotes(t *testing.T) {
	a, p := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "hello.md")
	if err := os.WriteFile(path, []byte("# Hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()

	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	for _, want := range []string{locales.Notes(), "hello.md"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.RightClick("hello.md"); err != nil {
		t.Fatalf("note menu: %v", err)
	}
	menu := strings.Join(tt.Menu(), "|")
	for _, want := range []string{
		locales.NoteNewMarkdown(), locales.NoteNewText(), locales.NoteNewFolder(),
		locales.NoteExport(), locales.Rename(), locales.Delete(),
	} {
		if !strings.Contains(menu, want) {
			t.Errorf("note menu %q has no %q", menu, want)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if err := tt.Click("hello.md"); err != nil {
		t.Fatalf("open the note: %v", err)
	}
	tt.Frame()
	if a.notes.sel != path || a.notes.code == nil {
		t.Fatalf("opened %q", a.notes.sel)
	}
	if got := a.notes.code.Buffer.String(); !strings.Contains(got, "Hello") {
		t.Errorf("buffer %q", got)
	}

	if err := tt.Click(locales.NotePreview()); err != nil {
		t.Fatalf("show the preview: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Hello") {
		t.Errorf("preview lacks the heading; texts %q", tt.Texts())
	}
	saveShot(t, tt, "notes.png")

	a.notes.code.Buffer.Set("# Changed\n")
	if !a.notesSave() {
		t.Fatalf("save: %s", a.notes.err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# Changed\n" {
		t.Errorf("saved %q", data)
	}

	a.noteCreate(root, "md")
	if len(a.notes.entries) < 2 {
		t.Errorf("created %d entries", len(a.notes.entries))
	}

	a.noteAskRename(path)
	if a.notes.prompt == nil {
		t.Fatal("no rename prompt")
	}
	a.notes.prompt.ok("renamed.md")
	if _, err := os.Stat(filepath.Join(root, "renamed.md")); err != nil {
		t.Errorf("renamed file: %v", err)
	}
}

// The assistant organizes a note, and its answer can replace the text.
func TestNotesAI(t *testing.T) {
	srv := aiServer(t,
		`{"choices":[{"delta":{"content":"# Organized\n"}}]}`,
		`{"choices":[{"delta":{"content":"## Section\n"}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"stop"}]}`,
	)
	a, p := testApp(t)
	a.settings.AI.Enabled = true
	a.settings.AI.Providers = []config.AIProvider{{ID: "test", Name: "Test", BaseURL: srv.URL}}
	a.settings.AI.Models = []config.AIModel{{ID: "test:m", Provider: "test", Name: "m"}}
	a.settings.AI.Provider, a.settings.AI.Model = "test", "test:m"
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "draft.md")
	if err := os.WriteFile(path, []byte("# draft\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()
	a.notesOpen(path)
	a.notes.aiOpen = true
	a.notes.preview = true
	a.notes.aiPrompt = "outline"
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	a.notesAI()
	p.until(t, "the answer", func() bool { return !a.notes.aiBusy && a.notes.aiAnswer != "" })
	tt.Frame()
	if !tt.HasText("Organized") {
		t.Errorf("answer not shown; texts %q", tt.Texts())
	}
	saveShot(t, tt, "notes-ai.png")
	if err := tt.Click(locales.NoteAIReplace()); err != nil {
		t.Fatal(err)
	}
	if got := a.notes.code.Buffer.String(); got != "# Organized\n## Section" {
		t.Errorf("text %q", got)
	}
}

// Synced notes are written, and one deleted on the remote goes here.
func TestApplySyncedNotes(t *testing.T) {
	a, _ := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := a.localNotes()
	a.applySyncedNotes(map[string]string{"a.md": "new", "b.md": "B"}, before)
	if b, err := os.ReadFile(filepath.Join(root, "a.md")); err != nil || string(b) != "new" {
		t.Errorf("a.md %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "b.md")); err != nil || string(b) != "B" {
		t.Errorf("b.md %q, %v", b, err)
	}
	a.applySyncedNotes(map[string]string{"b.md": "B"}, map[string]string{"a.md": "new", "b.md": "B"})
	if _, err := os.Stat(filepath.Join(root, "a.md")); !os.IsNotExist(err) {
		t.Errorf("a.md is still there: %v", err)
	}
}

// Notes are part of the encrypted sync payload.
func TestLocalPayloadNotes(t *testing.T) {
	a, _ := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(filepath.Join(root, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "work", "plan.md"), []byte("# plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := a.localPayload()
	if got := p.Notes["work/plan.md"]; got != "# plan\n" {
		t.Errorf("notes %q", p.Notes)
	}
}

// A pasted picture goes into notes/images, named by the time, and the
// note links to it.
func TestNotePasteImage(t *testing.T) {
	a, p := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "shot.md")
	if err := os.WriteFile(path, []byte("# shot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()
	a.notesOpen(path)
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()

	var png bytes.Buffer
	if err := pngEncode(&png); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, png.Bytes()))))
	if err := tt.Click(locales.NotePasteImage()); err != nil {
		t.Fatalf("paste image: %v", err)
	}
	tt.Frame()
	images, err := filepath.Glob(filepath.Join(root, "images", "*.png"))
	if err != nil || len(images) != 1 {
		t.Fatalf("images %q, %v", images, err)
	}
	base := strings.TrimSuffix(filepath.Base(images[0]), ".png")
	if len(base) < 14 {
		t.Errorf("image name %q is not a timestamp", base)
	}
	if got := a.notes.code.Buffer.String(); !strings.Contains(got, "![](images/"+filepath.Base(images[0])+")") {
		t.Errorf("text %q", got)
	}
	a.notes.preview = true
	a.notesSave()
	tt.Frame()
	tt.Frame()
	saveShot(t, tt, "note-image.png")
}

// pngEncode writes a small PNG.
func pngEncode(w io.Writer) error {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	return png.Encode(w, img)
}

// Cmd/Ctrl+V in the note editor attaches the clipboard's picture too.
func TestNotePasteShortcut(t *testing.T) {
	a, p := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "keys.md")
	if err := os.WriteFile(path, []byte("# keys\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()
	a.notesOpen(path)
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	var png bytes.Buffer
	if err := pngEncode(&png); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, png.Bytes()))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if images, _ := filepath.Glob(filepath.Join(root, "images", "*.png")); len(images) != 1 {
		t.Errorf("images %q", images)
	}
}

// Any document can be uploaded; one that is not Markdown or text opens
// with a note that it cannot be previewed or edited.
func TestNoteUpload(t *testing.T) {
	a, p := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "report.docx")
	if err := os.WriteFile(src, []byte("DOCX"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	if err := tt.RightClick("note.md"); err != nil {
		t.Fatal(err)
	}
	if menu := strings.Join(tt.Menu(), "|"); !strings.Contains(menu, locales.NoteUpload()) {
		t.Errorf("menu %q has no upload", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	p.pick(src)
	a.noteUpload(root)
	p.until(t, "the upload", func() bool {
		_, err := os.Stat(filepath.Join(root, "report.docx"))
		return err == nil
	})
	a.notesOpen(filepath.Join(root, "report.docx"))
	tt.Frame()
	if !a.notes.unsupported {
		t.Errorf("selected %q, unsupported %v", a.notes.sel, a.notes.unsupported)
	}
	if !tt.HasText(locales.NoteUnsupported()) || !tt.HasText("report.docx") {
		t.Errorf("texts %q", tt.Texts())
	}
}

// A document dragged from another app onto a note folder is copied into
// it.
func TestNoteDropDocument(t *testing.T) {
	a, p := testApp(t)
	root := notesRoot()
	if err := os.MkdirAll(filepath.Join(root, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "dragged.pdf")
	if err := os.WriteFile(src, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.left.page = leftNotes
	a.notesRefresh()
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	row, ok := tt.Find("work")
	if !ok {
		t.Fatalf("no folder row; texts %q", tt.Texts())
	}
	if !tt.DropFiles(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}, src) {
		t.Fatal("the folder took no files")
	}
	p.until(t, "the document", func() bool {
		_, err := os.Stat(filepath.Join(root, "work", "dragged.pdf"))
		return err == nil
	})
	files, _ := filepath.Glob(filepath.Join(root, "work", "dragged*.pdf"))
	if len(files) != 1 {
		t.Errorf("dropped %q", files)
	}
}
