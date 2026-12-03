package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"finallyshell/internal/ai"
	"finallyshell/internal/cloudsync"
	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/objectstore"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// notesRoot is the folder the Notes page keeps its documents in, in the
// configuration directory: Markdown documents, text documents and the
// folders they are in.
func notesRoot() string { return filepath.Join(config.Dir(), "notes") }

// noteEntry is a row of the notes tree: a document or a folder.
type noteEntry struct {
	path  string
	name  string
	dir   bool
	depth int
}

// notePrompt asks for a name, as a new note's or a renamed one's.
type notePrompt struct {
	title, label, value string
	ok                  func(string)
}

// noteQuestion asks before deleting a note.
type noteQuestion struct {
	title, body string
	yes         func()
}

// notesState is the Notes page: the tree's rows, the folders open, the
// note open in the main area and its unsaved text.
type notesState struct {
	loaded  bool
	entries []noteEntry
	open    map[string]bool
	sel     string
	code    *editor.State
	saved   uint64
	dirty   bool
	changed time.Time
	preview bool
	// previewPct is the preview's share of the width, which its divider
	// drags; 0 for the default.
	previewPct float32
	err        string
	prompt     *notePrompt
	ask        *noteQuestion

	// The AI panel: the instruction, its answer and whether it is
	// running.
	aiOpen   bool
	aiPrompt string
	aiAnswer string
	aiErr    string
	aiBusy   bool
	aiSeq    int
	// aiPending waits for the API key the assistant reads.
	aiPending bool
	// unsupported is set when the chosen file is not a Markdown or text
	// document, so the main area says it cannot be previewed or edited.
	unsupported bool
	// images are the note pictures decoded for the preview, by path.
	images map[string]ui.ImageSource
}

// notesRefresh reads the tree again: the notes root and the folders open.
func (a *App) notesRefresh() {
	n := &a.notes
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		n.err = err.Error()
		return
	}
	if n.open == nil {
		n.open = map[string]bool{}
	}
	n.entries = n.entries[:0]
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		list, err := os.ReadDir(dir)
		if err != nil {
			if dir == root {
				n.err = err.Error()
			}
			return
		}
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].IsDir() != list[j].IsDir() {
				return list[i].IsDir()
			}
			return strings.ToLower(list[i].Name()) < strings.ToLower(list[j].Name())
		})
		for _, e := range list {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if depth == 0 && e.IsDir() && e.Name() == "images" {
				continue // the note pictures, not a note folder
			}
			path := filepath.Join(dir, e.Name())
			n.entries = append(n.entries, noteEntry{path: path, name: e.Name(), dir: e.IsDir(), depth: depth})
			if e.IsDir() && n.open[path] {
				walk(path, depth+1)
			}
		}
	}
	walk(root, 0)
	n.loaded = true
}

// notesPage is the Notes page of the left column: the documents and their
// folders, with the menu that makes, renames and deletes them.
func (a *App) notesPage(c *ui.Context) {
	n := &a.notes
	if !n.loaded {
		a.notesRefresh()
	}
	tree := func() {
		ui.Column(c).Gap(1).Padding(0, 0, 12, 0).Children(func() {
			if len(n.entries) == 0 {
				widgets.Muted(c, locales.NoteEmpty()).FontSize(11).Padding(8, 12).Wrap()
			}
			for _, e := range n.entries {
				a.noteRow(c, e)
			}
			blank := ui.Box(c).Height(48).ContextMenu(func(m *ui.Menu) { a.noteMenu(c, m, "") })
			a.noteDropZone(blank, notesRoot())
		})
	}
	scroll := ui.Scroll(c).Grow(1).MinHeight(0).Children(tree).
		ContextMenu(func(m *ui.Menu) { a.noteMenu(c, m, "") })
	a.noteDropZone(scroll, notesRoot())
}

// noteRow is a document or a folder of the notes tree.
func (a *App) noteRow(c *ui.Context, e noteEntry) {
	n := &a.notes
	row := ui.Row(c).Height(26).Padding(0, 10, 0, 8).Radius(4).Gap(6).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(e.name)
	switch {
	case e.path == n.sel:
		row.Background(theme.Accent.Alpha(0.22))
	case row.Hovered():
		row.Background(theme.SurfaceHover)
	}
	row.Children(func() {
		if e.depth > 0 {
			ui.Box(c).Width(float32(e.depth) * 14).Shrink(0)
		}
		icon, color := "file", theme.TextMuted
		switch {
		case e.dir:
			icon, color = "folder", folderColor
		case isMarkdownPath(e.path):
			icon, color = "file-text", theme.Accent
		}
		ui.Icon(c, icons.Get(icon)).FontSize(12).TextColor(color).Shrink(0)
		ui.Text(c, e.name).FontSize(11.5).SingleLine().MinWidth(0).Ellipsis("…")
		if e.dir && n.open[e.path] {
			ui.Spacer(c)
			ui.Icon(c, icons.Get("chevron-down")).FontSize(9).TextColor(theme.TextMuted).Shrink(0)
		}
	})
	row.ContextMenu(func(m *ui.Menu) { a.noteMenu(c, m, e.path) })
	if e.dir {
		a.noteDropZone(row, e.path)
	} else {
		a.noteDropZone(row, filepath.Dir(e.path))
	}
	if row.Clicked() {
		if e.dir {
			n.open[e.path] = !n.open[e.path]
			a.notesRefresh()
			return
		}
		a.notesOpen(e.path)
	}
}

// noteMenu is the notes tree's menu: for the folder at path, or for the
// root when path is "".
func (a *App) noteMenu(c *ui.Context, m *ui.Menu, path string) {
	dir := notesRoot()
	info, err := os.Stat(path)
	isDir := path == "" || err == nil && info.IsDir()
	if path != "" {
		if isDir {
			dir = path
		} else {
			dir = filepath.Dir(path)
		}
	}
	if m.Item(locales.NoteNewMarkdown()).Chosen() {
		a.noteCreate(dir, "md")
	}
	if m.Item(locales.NoteNewText()).Chosen() {
		a.noteCreate(dir, "txt")
	}
	if m.Item(locales.NoteNewFolder()).Chosen() {
		a.noteCreate(dir, "dir")
	}
	if m.Item(locales.NoteUpload()).Chosen() {
		a.noteUpload(dir)
	}
	m.Separator()
	if m.Item(locales.NoteShowInFolder()).Chosen() {
		if path == "" {
			a.plat.ShowInFolder(dir)
		} else {
			a.plat.ShowInFolder(path)
		}
	}
	if m.Item(locales.Refresh()).Chosen() {
		a.notesRefresh()
	}
	if path == "" {
		return
	}
	m.Separator()
	if !isDir && m.Item(locales.NoteExport()).Chosen() {
		a.noteExport(path)
	}
	if m.Item(locales.Rename()).Chosen() {
		a.noteAskRename(path)
	}
	if m.Item(locales.Delete()).Chosen() {
		a.noteAskDelete(path)
	}
}

// noteCreate makes a Markdown document, a text document or a folder in
// dir, with a name no other entry has, and opens a document.
func (a *App) noteCreate(dir, kind string) {
	name, content := locales.NoteNewMarkdown()+".md", "# "+locales.NoteNewMarkdown()+"\n\n"
	switch kind {
	case "txt":
		name, content = locales.NoteNewText()+".txt", ""
	case "dir":
		name, content = locales.NoteNewFolder(), ""
	}
	path := noteUniquePath(dir, name, kind == "dir")
	if kind == "dir" {
		if err := os.MkdirAll(path, 0o755); err != nil {
			a.notes.err = err.Error()
			return
		}
		if a.notes.open == nil {
			a.notes.open = map[string]bool{}
		}
		a.notes.open[path] = true
	} else {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			a.notes.err = err.Error()
			return
		}
	}
	a.notesRefresh()
	if kind != "dir" {
		a.notesOpen(path)
	}
}

// noteUpload copies a document of any kind into dir, asking where it is,
// and opens or notes it.
func (a *App) noteUpload(dir string) {
	go func() {
		path, err := a.plat.OpenFile(WindowMain, locales.NoteUpload(), dir)
		if err != nil || path == "" {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			a.post(func() { a.notify(fmt.Sprintf(locales.NoteUploadFailed(), err.Error())) })
			return
		}
		to := noteUniquePath(dir, filepath.Base(path), false)
		if err := os.WriteFile(to, data, 0o644); err != nil {
			a.post(func() { a.notify(fmt.Sprintf(locales.NoteUploadFailed(), err.Error())) })
			return
		}
		a.post(func() {
			a.notesRefresh()
			a.notesOpen(to)
			a.redraw()
		})
	}()
}

// noteDropZone takes documents dragged from another application onto e,
// copying them into dir.
func (a *App) noteDropZone(e ui.Element, dir string) {
	if files := e.DroppedFiles(); len(files) > 0 {
		a.noteDropFiles(dir, files)
	}
}

// noteDropFiles copies documents of any kind into dir, opening one that
// is alone.
func (a *App) noteDropFiles(dir string, paths []string) {
	go func() {
		var last string
		copied := 0
		for _, src := range paths {
			st, err := os.Stat(src)
			if err != nil || st.IsDir() {
				continue
			}
			data, err := os.ReadFile(src)
			if err != nil {
				continue
			}
			to := noteUniquePath(dir, filepath.Base(src), false)
			if err := os.WriteFile(to, data, 0o644); err != nil {
				continue
			}
			last, copied = to, copied+1
		}
		if copied == 0 {
			return
		}
		a.post(func() {
			a.notesRefresh()
			if copied == 1 {
				a.notesOpen(last)
			}
			a.redraw()
		})
	}()
}

// noteUniquePath is dir/name, with a number before its extension when a
// file or folder has that name already.
func noteUniquePath(dir, name string, isDir bool) string {
	ext := ""
	if !isDir {
		ext = filepath.Ext(name)
		name = strings.TrimSuffix(name, ext)
	}
	path := filepath.Join(dir, name+ext)
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s %d%s", name, i, ext))
	}
}

// isMarkdownPath tells whether path is a Markdown document.
func isMarkdownPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown":
		return true
	}
	return false
}

// isNoteFile tells whether the notes tree shows a file: Markdown and text
// documents, not the images and other files beside them.
func isNoteFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".txt":
		return true
	}
	return false
}

// notesOpen shows the document at path in the main area.
func (a *App) notesOpen(path string) {
	n := &a.notes
	if n.code != nil && n.dirty {
		if !a.notesSave() {
			return
		}
	}
	if !isNoteFile(filepath.Base(path)) {
		n.sel, n.code, n.unsupported, n.err = path, nil, true, ""
		n.aiOpen, n.aiPending = false, false
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		n.err = fmt.Sprintf(locales.NoteOpenFailed(), filepath.Base(path), err)
		return
	}
	text := string(data)
	buf := editor.NewBuffer(text)
	buf.SetLanguage(languageOf(path, text))
	n.sel = path
	n.code = &editor.State{Buffer: buf, Font: codeFont, Label: filepath.Base(path)}
	n.saved = buf.Version()
	n.dirty = false
	n.err = ""
	n.unsupported = false
}

// notesSave writes the open note. It reports whether the text on screen
// is on disk.
func (a *App) notesSave() bool {
	n := &a.notes
	if n.code == nil || n.sel == "" {
		return true
	}
	buf := n.code.Buffer
	if err := writeNoteFile(n.sel, []byte(buf.String())); err != nil {
		n.err = fmt.Sprintf(locales.NoteSaveFailed(), filepath.Base(n.sel), err)
		return false
	}
	n.saved = buf.Version()
	n.dirty = false
	n.err = ""
	return true
}

// writeNoteFile writes data to path through a temporary file renamed into
// place, so a crash leaves the old note or the new.
func writeNoteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".note-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// notesArea is the note open on the right of the notes tree: its editor,
// and the preview of a Markdown document.
func (a *App) notesArea(c *ui.Context) {
	n := &a.notes
	ui.Column(c).Fill().Padding(cardGap).Children(func() {
		cardInset(c, 4, ui.Color{}, func() {
			if n.code == nil {
				ui.Column(c).Fill().Center().Gap(8).Children(func() {
					switch {
					case n.unsupported && n.sel != "":
						ui.Text(c, filepath.Base(n.sel)).FontSize(13).Bold()
						widgets.Muted(c, locales.NoteUnsupported()).FontSize(11.5)
					case n.err != "":
						ui.Text(c, n.err).FontSize(11).TextColor(theme.Danger).Wrap()
					default:
						widgets.Muted(c, locales.NoteNoSelection()).FontSize(11.5)
					}
				})
				return
			}
			ui.Column(c).Fill().MinHeight(0).Children(func() {
				ui.Row(c).Height(36).PaddingX(10).Gap(8).AlignItems(ui.Center).Shrink(0).
					BorderWidth(0, 0, 1, 0).BorderColor(colors.line).Children(func() {
					ui.Icon(c, icons.Get("file-text")).FontSize(12).TextColor(theme.Accent).Shrink(0)
					ui.Text(c, n.code.Label).FontSize(12).Bold().SingleLine().MinWidth(0).Ellipsis("…")
					ui.Spacer(c)
					if n.err != "" {
						ui.Text(c, n.err).FontSize(10).TextColor(theme.Danger).SingleLine().MaxWidth(260).Tooltip(n.err)
					} else if n.dirty {
						widgets.Muted(c, locales.NoteEditing()).FontSize(10)
					} else {
						widgets.Muted(c, locales.NoteSaved()).FontSize(10)
					}
					if isMarkdownPath(n.sel) {
						if widgets.ToggleIconButton(c, "eye", locales.NotePreview(), n.preview).Clicked() {
							n.preview = !n.preview
						}
					}
					if widgets.ToggleIconButton(c, "sparkles", locales.NoteAI(), n.aiOpen).Clicked() {
						n.aiOpen = !n.aiOpen
					}
					if widgets.IconButton(c, "upload", locales.NotePasteImage()).Clicked() {
						a.notePasteImage(c, n)
					}
				})
				body := func() {
					if isMarkdownPath(n.sel) && n.preview {
						pct := n.previewPct
						if pct == 0 {
							pct = 38
						}
						ui.Row(c).Fill().MinHeight(0).Gap(4).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() { a.noteEditor(c) })
							handle := ui.Box(c).Width(6).FillHeight().Cursor(ui.CursorResizeEW)
							if handle.Hovered() {
								handle.Background(theme.Accent.Alpha(0.35))
							}
							if _, dx, held := handle.Dragged(); held {
								if w, _ := c.Size(); w > 0 {
									n.previewPct = min(max(pct+dx/w*100, 22), 72)
								}
							}
							ui.Column(c).WidthPercent(pct).MinWidth(220).FillHeight().
								BorderWidth(0, 0, 0, 1).BorderColor(colors.line).Children(func() {
								a.notePreview(c)
							})
						})
						return
					}
					a.noteEditor(c)
				}
				if n.aiOpen {
					ui.Column(c).Grow(1).MinHeight(0).Children(func() {
						ui.Column(c).Grow(1).MinHeight(0).Children(body)
						ui.Column(c).Height(190).Shrink(0).BorderWidth(1, 0, 0, 0).
							BorderColor(colors.line).Children(func() { a.noteAIPanel(c) })
					})
					return
				}
				body()
			})
		})
	})
}

// noteEditor is the open note's text, saved by itself a moment after a
// change and by Cmd+S at once.
func (a *App) noteEditor(c *ui.Context) {
	n := &a.notes
	code := editor.View(c.Key("note"), n.code).Grow(1).MinHeight(0).FillWidth().AutoFocus()
	code.OnShortcut(ui.Cmd, ui.KeyV, func() { a.notePasteImage(c, n) })
	if code.Shortcut(ui.Cmd, ui.KeyS) {
		a.notesSave()
	}
	v := n.code.Buffer.Version()
	if v == n.saved {
		return
	}
	if !n.dirty {
		n.dirty, n.changed = true, time.Now()
	}
	if time.Since(n.changed) >= 600*time.Millisecond {
		a.notesSave()
	} else {
		c.After(600 * time.Millisecond)
	}
}

// notePreview draws the open Markdown document as a page, its pictures
// from the notes folder.
func (a *App) notePreview(c *ui.Context) {
	text := a.notes.code.Buffer.String()
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Gap(8).Padding(12).Children(func() {
			var pending strings.Builder
			flush := func() {
				if s := pending.String(); strings.TrimSpace(s) != "" {
					for _, b := range parseMarkdown(s) {
						a.aiBlock(c, b)
					}
				}
				pending.Reset()
			}
			for _, line := range strings.Split(text, "\n") {
				if m := noteImageLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
					flush()
					a.noteImage(c, m[1])
					continue
				}
				pending.WriteString(line)
				pending.WriteByte('\n')
			}
			flush()
		})
	})
}

// noteImageLine matches a line that is just a Markdown picture.
var noteImageLine = regexp.MustCompile(`^!\[[^\]]*\]\(([^)]+)\)$`)

// noteImage shows a picture of the notes folder in the preview.
func (a *App) noteImage(c *ui.Context, rel string) {
	rel = strings.Trim(strings.TrimSpace(rel), "<>")
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") || strings.Contains(rel, "://") {
		return
	}
	n := &a.notes
	src, ok := n.images[rel]
	if !ok {
		path := filepath.Join(notesRoot(), filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			widgets.Muted(c, fmt.Sprintf(locales.NoteImageMissing(), rel)).FontSize(10.5).Wrap()
			return
		}
		src, err = ui.DecodeImage(data)
		if err != nil {
			widgets.Muted(c, fmt.Sprintf(locales.NoteImageMissing(), rel)).FontSize(10.5).Wrap()
			return
		}
		if n.images == nil {
			n.images = map[string]ui.ImageSource{}
		}
		n.images[rel] = src
	}
	w, h := ui.ImageSize(src)
	if w > 520 {
		h, w = h*520/w, 520
	}
	if w <= 0 || h <= 0 {
		return
	}
	ui.Image(c, src).Size(w, h).Radius(4).Border(1, colors.frame)
}

// notePasteImage saves the clipboard's picture in notes/images, named by
// the time, and puts a link to it at the caret.
func (a *App) notePasteImage(c *ui.Context, n *notesState) bool {
	if n.code == nil {
		return false
	}
	data := c.Services().ReadClipboardData(transfer.PNG)
	if len(data.Items()) == 0 {
		return false
	}
	png, err := data.Read(transfer.PNG)
	if err != nil || len(png) == 0 {
		return false
	}
	dir := filepath.Join(notesRoot(), "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		n.err = err.Error()
		return false
	}
	stamp := time.Now().Format("20060102150405")
	name := stamp + ".png"
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s-%d.png", stamp, i)
	}
	if err := os.WriteFile(filepath.Join(dir, name), png, 0o644); err != nil {
		n.err = err.Error()
		return false
	}
	n.code.Insert("\n![](images/" + name + ")\n")
	return true
}

// noteAIPanel is the assistant under the note: an instruction, the
// answer, and putting it into the text.
func (a *App) noteAIPanel(c *ui.Context) {
	n := &a.notes
	if n.aiPending && !n.aiBusy && n.code != nil {
		if client, why := a.aiClient(); client != nil {
			n.aiPending = false
			a.notesAI()
		} else if why != locales.AiKeyLoading() {
			n.aiPending, n.aiErr = false, why
		}
	}
	ui.Column(c).Fill().Padding(8).Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			submit := ui.TextInput(c, &n.aiPrompt).Placeholder(locales.NoteAIPlaceholder()).
				Label(locales.NoteAI()).FillWidth().Submitted()
			if n.aiBusy {
				ui.Spinner(c).FontSize(12).TextColor(theme.TextMuted)
			}
			if ui.PrimaryButton(c, locales.NoteAISend()).Disabled(n.aiBusy).Clicked() {
				submit = true
			}
			if submit && !n.aiBusy {
				a.notesAI()
			}
		})
		if n.aiErr != "" {
			ui.Text(c, n.aiErr).FontSize(10.5).TextColor(theme.Danger).Wrap()
		}
		if n.aiAnswer == "" {
			widgets.Muted(c, locales.NoteAIEmpty()).FontSize(11).Wrap()
			return
		}
		ui.Row(c).Gap(6).Children(func() {
			if ui.Button(c, locales.NoteAIReplace()).Clicked() {
				n.code.Buffer.Set(n.aiAnswer)
				a.notesSave()
			}
			if ui.Button(c, locales.NoteAIAppend()).Clicked() {
				n.code.Buffer.Set(n.code.Buffer.String() + "\n\n" + n.aiAnswer)
				a.notesSave()
			}
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Text(c, n.aiAnswer).Font("monospace").FontSize(11).Selectable().Wrap()
		})
	})
}

// notesAI asks the assistant to organize the note, with the instruction
// typed, on a goroutine.
func (a *App) notesAI() {
	n := &a.notes
	if n.code == nil || n.aiBusy {
		return
	}
	client, why := a.aiClient()
	if client == nil {
		n.aiPending = why == locales.AiKeyLoading()
		n.aiErr = why
		return
	}
	n.aiPending = false
	text := n.code.Buffer.String()
	instruction := strings.TrimSpace(n.aiPrompt)
	if instruction == "" {
		instruction = locales.NoteAIDefault()
	}
	n.aiBusy, n.aiErr, n.aiAnswer = true, "", ""
	n.aiSeq++
	seq := n.aiSeq
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		msgs := []ai.Message{
			{Role: "system", Content: locales.NoteAISystem()},
			{Role: "user", Content: fmt.Sprintf(locales.NoteAIRequest(), instruction, text)},
		}
		res, err := client.Chat(ctx, msgs, nil, nil)
		a.post(func() {
			if n.aiSeq != seq {
				return
			}
			n.aiBusy = false
			if err != nil {
				n.aiErr = err.Error()
			} else {
				n.aiAnswer = strings.TrimSpace(res.Content)
			}
			a.redraw()
		})
	}()
}

// noteExport copies a document where the user asks, through the system's
// save dialog.
func (a *App) noteExport(path string) {
	go func() {
		data, err := os.ReadFile(path)
		if err != nil {
			a.notify(err.Error())
			return
		}
		to, err := a.plat.SaveFile(WindowMain, locales.NoteExport(), filepath.Base(path), "", nil)
		if err != nil || to == "" {
			return
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			a.notify(err.Error())
		}
	}()
}

// noteAskRename asks for the path's new name.
func (a *App) noteAskRename(path string) {
	a.notes.prompt = &notePrompt{
		title: locales.Rename(),
		label: locales.NoteName(),
		value: filepath.Base(path),
		ok: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
				return
			}
			to := filepath.Join(filepath.Dir(path), name)
			if a.notes.sel == path && a.notes.dirty && !a.notesSave() {
				return
			}
			if err := os.Rename(path, to); err != nil {
				a.notify(fmt.Sprintf(locales.NoteRenameFailed(), err.Error()))
				return
			}
			if a.notes.open[path] {
				a.notes.open[to] = true
				delete(a.notes.open, path)
			}
			a.notesRefresh()
			if a.notes.sel == path {
				a.notesOpen(to)
			}
		},
	}
}

// noteAskDelete asks before deleting a note or a folder.
func (a *App) noteAskDelete(path string) {
	a.notes.ask = &noteQuestion{
		title: locales.Delete(),
		body:  fmt.Sprintf(locales.NoteDeleteAsk(), filepath.Base(path)),
		yes: func() {
			if err := os.RemoveAll(path); err != nil {
				a.notify(err.Error())
				return
			}
			if a.notes.sel == path || strings.HasPrefix(a.notes.sel, path+string(os.PathSeparator)) {
				a.notes.sel, a.notes.code = "", nil
			}
			a.notesRefresh()
		},
	}
}

// localNotes are the notes on disk, by their path from the notes folder,
// with slashes between folders.
func (a *App) localNotes() map[string]string {
	out := map[string]string{}
	root := notesRoot()
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isNoteFile(d.Name()) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return out
}

// localNoteAssets are the note pictures, by their path from the notes
// folder, for the sync to keep each as its own encrypted file.
func (a *App) localNoteAssets() map[string]string {
	out := map[string]string{}
	dir := filepath.Join(notesRoot(), "images")
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(notesRoot(), p)
		if err != nil {
			return nil
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return out
}

// safeNotePath is a note's path from a sync, which stays under the notes
// folder: no absolute path, no "..".
func safeNotePath(rel string) (string, bool) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "\\") {
		return "", false
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return rel, true
}

// applySyncedNotes makes the notes folder those of p, keeping a note
// edited or deleted on this device while the sync ran.
func (a *App) applySyncedNotes(merged, before map[string]string) {
	if merged == nil {
		return
	}
	root := notesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return
	}
	local := a.localNotes()
	changed := false
	for rel, text := range merged {
		clean, ok := safeNotePath(rel)
		if !ok {
			continue
		}
		cur, exists := local[clean]
		if exists && cur == text {
			continue
		}
		if exists && before[clean] != cur {
			continue // edited here while the sync ran
		}
		if !exists && before[clean] != "" {
			continue // deleted here while the sync ran
		}
		if err := writeNoteFile(filepath.Join(root, filepath.FromSlash(clean)), []byte(text)); err == nil {
			changed = true
		}
	}
	for rel, text := range local {
		if _, ok := merged[rel]; ok {
			continue
		}
		if b, ok := before[rel]; ok && b == text {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	a.notesRefresh()
	if a.notes.sel == "" || a.notes.dirty {
		return
	}
	if _, err := os.Stat(a.notes.sel); err == nil {
		a.notesOpen(a.notes.sel)
	} else {
		a.notes.sel, a.notes.code = "", nil
	}
}

// noteHash is a note's content, for the sync file's list of notes.
func noteHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// noteDirKey is where a saved storage keeps the notes' encrypted files:
// a notes folder beside the sync file.
func noteDirKey(mainKey string) string {
	return path.Join(path.Dir(mainKey), "notes")
}

// noteFileKey is a note's own encrypted file in a saved storage.
func noteFileKey(mainKey, rel string) string {
	return path.Join(noteDirKey(mainKey), rel+".enc")
}

// syncNoteFiles brings the saved storage's encrypted note files in line
// with merged, the notes the sync agreed on: it uploads each one, reads
// those this device lacks, and deletes those merged no longer names. It
// runs on a goroutine and returns the notes read, by path.
func (a *App) syncNoteFiles(ctx context.Context, r *objectStorageRemote, password string, merged, local map[string]string) (map[string]string, error) {
	dir := noteDirKey(r.key)
	keys := map[string]bool{}
	var walk func(string)
	walk = func(d string) {
		entries, err := r.store.List(ctx, d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.Dir {
				walk(e.Key)
				continue
			}
			if strings.HasSuffix(e.Name, ".enc") {
				keys[e.Key] = true
			}
		}
	}
	walk(dir)

	// Seal with the parameters of a file already there, so that opening
	// the others reuses the same derived key.
	var prev []byte
	for key := range keys {
		rc, err := r.store.Get(ctx, key)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err == nil && len(data) > 0 {
			prev = data
			break
		}
	}

	upload := func(rel, text string) error {
		data, err := cloudsync.Seal(password, []byte(text), prev)
		if err != nil {
			return err
		}
		if prev == nil {
			prev = data
		}
		return r.store.Put(ctx, noteFileKey(r.key, rel), bytes.NewReader(data), int64(len(data)), "application/json", nil)
	}

	writes := map[string]string{}
	for rel, hash := range merged {
		if _, ok := safeNotePath(rel); !ok {
			continue
		}
		text, ok := local[rel]
		if !ok || noteHash(text) != hash {
			rc, err := r.store.Get(ctx, noteFileKey(r.key, rel))
			if err != nil {
				return writes, fmt.Errorf("%s: %w", rel, err)
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return writes, err
			}
			plain, err := cloudsync.Open(password, data)
			if err != nil {
				return writes, fmt.Errorf("%s: %w", rel, err)
			}
			text = string(plain)
			writes[rel] = text
		}
		if err := upload(rel, text); err != nil {
			return writes, err
		}
	}
	for key := range keys {
		rel := strings.TrimSuffix(strings.TrimPrefix(key, dir+"/"), ".enc")
		if _, ok := merged[rel]; ok {
			continue
		}
		if err := r.store.Delete(ctx, key, false); err != nil && !errors.Is(err, objectstore.ErrNotFound) {
			return writes, err
		}
	}
	return writes, nil
}

// applyNoteFiles writes the notes the sync read and deletes those it no
// longer names, keeping a note changed or deleted here while it ran.
func (a *App) applyNoteFiles(merged, writes, before map[string]string) {
	local := a.localNotes()
	changed := false
	for rel, text := range writes {
		if cur, ok := local[rel]; ok && before[rel] != cur {
			continue
		}
		if _, ok := local[rel]; !ok && before[rel] != "" {
			continue
		}
		if err := writeNoteFile(filepath.Join(notesRoot(), filepath.FromSlash(rel)), []byte(text)); err == nil {
			changed = true
		}
	}
	for rel, text := range local {
		if _, ok := merged[rel]; ok {
			continue
		}
		if before[rel] == text {
			if err := os.Remove(filepath.Join(notesRoot(), filepath.FromSlash(rel))); err == nil {
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	a.notesRefresh()
	if a.notes.sel == "" || a.notes.dirty {
		return
	}
	if _, err := os.Stat(a.notes.sel); err == nil {
		a.notesOpen(a.notes.sel)
	} else {
		a.notes.sel, a.notes.code = "", nil
	}
}

// notesDialogs draws the notes page's prompts over the window.
func (a *App) notesDialogs(c *ui.Context) {
	if p := a.notes.prompt; p != nil {
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(360).Gap(12).Children(func() {
				ui.Text(c, p.title).FontSize(15).Bold()
				name := strings.TrimSpace(p.value)
				submit := ui.TextInput(c, &p.value).Label(p.label).AutoFocus().Submitted()
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ui.Button(c, locales.Cancel()).Clicked() {
						open = false
					}
					if ui.PrimaryButton(c, locales.Ok()).Disabled(name == "").Clicked() {
						submit = true
					}
				})
				if submit && name != "" {
					open = false
					p.ok(name)
				}
			})
		})
		if !open && a.notes.prompt == p {
			a.notes.prompt = nil
		}
	}
	if q := a.notes.ask; q != nil {
		open := true
		ui.Modal(c, &open, func() {
			ui.Column(c).Width(400).Gap(12).Children(func() {
				ui.Text(c, q.title).FontSize(15).Bold()
				ui.Text(c, q.body).Wrap()
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if ui.Button(c, locales.Cancel()).Clicked() {
						open = false
					}
					if ui.PrimaryButton(c, locales.Delete()).Clicked() {
						open = false
						q.yes()
					}
				})
			})
		})
		if !open && a.notes.ask == q {
			a.notes.ask = nil
		}
	}
}
