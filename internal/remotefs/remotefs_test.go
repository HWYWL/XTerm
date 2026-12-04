package remotefs

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pkg/sftp"
)

// newTestClient serves the local file system over SFTP in the process.
func newTestClient(t *testing.T) *sftp.Client {
	t.Helper()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	server, err := sftp.NewServer(struct {
		io.Reader
		io.WriteCloser
	}{sr, sw})
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve()
	c, err := sftp.NewClientPipe(cr, cw, sftp.UseConcurrentWrites(true), sftp.UseConcurrentReads(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Hang up both ways first: each side waits for the other otherwise.
		cw.Close()
		sw.Close()
		c.Close()
	})
	return c
}

func writeFile(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func TestUploadDownloadDirectory(t *testing.T) {
	c := newTestClient(t)
	local, remote, back := t.TempDir(), t.TempDir(), t.TempDir()
	big := randomBytes(3 << 20)
	writeFile(t, filepath.Join(local, "site", "index.html"), []byte("<h1>hi</h1>"))
	writeFile(t, filepath.Join(local, "site", "assets", "app.bin"), big)
	os.MkdirAll(filepath.Join(local, "site", "empty"), 0o755)

	size, err := LocalSize(filepath.Join(local, "site"))
	if err != nil || size != int64(len(big))+11 {
		t.Fatalf("local size %d %v", size, err)
	}
	var last int64
	if err := Upload(context.Background(), c, filepath.Join(local, "site"), remote, func(n int64) { last = n }, nil); err != nil {
		t.Fatal(err)
	}
	if last != size {
		t.Errorf("upload progress ended at %d of %d", last, size)
	}
	got, _ := os.ReadFile(filepath.Join(remote, "site", "assets", "app.bin"))
	if !bytes.Equal(got, big) {
		t.Errorf("uploaded file differs (%d bytes)", len(got))
	}
	if fi, err := os.Stat(filepath.Join(remote, "site", "empty")); err != nil || !fi.IsDir() {
		t.Errorf("empty directory not uploaded: %v", err)
	}

	rsize, err := RemoteSize(c, filepath.Join(remote, "site"))
	if err != nil || rsize != size {
		t.Fatalf("remote size %d %v", rsize, err)
	}
	dst, err := Download(context.Background(), c, filepath.Join(remote, "site"), back, func(n int64) { last = n }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dst != filepath.Join(back, "site") || last != size {
		t.Errorf("download to %s, progress %d of %d", dst, last, size)
	}
	got, _ = os.ReadFile(filepath.Join(back, "site", "assets", "app.bin"))
	if !bytes.Equal(got, big) {
		t.Errorf("downloaded file differs (%d bytes)", len(got))
	}

	entries, err := ReadDir(c, filepath.Join(remote, "site"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	if len(names) != 3 || names[0] != "assets" || names[1] != "empty" || names[2] != "index.html" {
		t.Errorf("listing %v: directories first, then files", names)
	}
	if found := RemoteExisting(c, filepath.Join(remote, "site"), []string{"index.html", "nope"}); len(found) != 1 {
		t.Errorf("existing %v", found)
	}
}

func TestCancel(t *testing.T) {
	c := newTestClient(t)
	local, remote := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(local, "big.bin"), randomBytes(8<<20))

	ctx, cancel := context.WithCancel(context.Background())
	err := Upload(ctx, c, filepath.Join(local, "big.bin"), remote, func(n int64) {
		if n > 1<<20 {
			cancel()
		}
	}, nil)
	if !IsCanceled(err) {
		t.Fatalf("upload: %v, want canceled", err)
	}
	if _, err := os.Stat(filepath.Join(remote, "big.bin")); !os.IsNotExist(err) {
		t.Errorf("partial upload left behind: %v", err)
	}

	writeFile(t, filepath.Join(remote, "big.bin"), randomBytes(8<<20))
	ctx, cancel = context.WithCancel(context.Background())
	back := t.TempDir()
	_, err = Download(ctx, c, filepath.Join(remote, "big.bin"), back, func(n int64) {
		if n > 1<<20 {
			cancel()
		}
	}, nil)
	if !IsCanceled(err) {
		t.Fatalf("download: %v, want canceled", err)
	}
	if _, err := os.Stat(filepath.Join(back, "big.bin")); !os.IsNotExist(err) {
		t.Errorf("partial download left behind: %v", err)
	}
}

// TestUploadDownloadManyFiles copies a folder of many files both ways: the
// files go several at a time (transferWorkers), and each arrives whole.
// The remote paths are local ones with forward slashes, as the in-process
// server serves the file system under the test.
func TestUploadDownloadManyFiles(t *testing.T) {
	c := newTestClient(t)
	local, remote, back := t.TempDir(), t.TempDir(), t.TempDir()
	want := map[string][]byte{}
	var total int64
	for i := range 30 {
		name := fmt.Sprintf("d%d/f%02d.bin", i%3, i)
		data := randomBytes(1000 + i*997)
		want[name] = data
		total += int64(len(data))
		writeFile(t, filepath.Join(local, "many", filepath.FromSlash(name)), data)
	}
	var up int64
	if err := Upload(context.Background(), c, filepath.Join(local, "many"), remote, func(n int64) { up = n }, nil); err != nil {
		t.Fatal(err)
	}
	if up != total {
		t.Errorf("upload progress ended at %d of %d", up, total)
	}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(remote, "many", filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("uploaded %s: %d bytes of %d, %v", name, len(got), len(data), err)
		}
	}

	src := filepath.ToSlash(filepath.Join(remote, "many"))
	size, err := RemoteSize(c, src)
	if err != nil || size != total {
		t.Fatalf("remote size %d of %d: %v", size, total, err)
	}
	var down int64
	dst, err := Download(context.Background(), c, src, back, func(n int64) { down = n }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if down != total {
		t.Errorf("download progress ended at %d of %d", down, total)
	}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("downloaded %s: %d bytes of %d, %v", name, len(got), len(data), err)
		}
	}
}

// TestCancelFolder cancels a folder's download while its files are being
// copied: a file is either whole or gone, not left half written.
func TestCancelFolder(t *testing.T) {
	c := newTestClient(t)
	remote, back := t.TempDir(), t.TempDir()
	const size = 200 << 10
	for i := range 20 {
		writeFile(t, filepath.Join(remote, "many", fmt.Sprintf("f%02d.bin", i)), randomBytes(size))
	}
	ctx, cancel := context.WithCancel(context.Background())
	src := filepath.ToSlash(filepath.Join(remote, "many"))
	_, err := Download(ctx, c, src, back, func(n int64) {
		if n > 300<<10 {
			cancel()
		}
	}, nil)
	if !IsCanceled(err) {
		t.Fatalf("download: %v, want canceled", err)
	}
	entries, err := os.ReadDir(filepath.Join(back, "many"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && fi.Size() != size {
			t.Errorf("%s: %d bytes, a part of a file", e.Name(), fi.Size())
		}
	}
}

func TestIsInside(t *testing.T) {
	dir := filepath.FromSlash("/tmp/x")
	for p, want := range map[string]bool{"/tmp/x/a": true, "/tmp/x/a/b": true, "/tmp/x/../y": false, "/tmp/y": false, "/tmp/x/..a": true} {
		if got := isInside(dir, filepath.FromSlash(p)); got != want {
			t.Errorf("isInside(%s) = %v", p, got)
		}
	}
}

func TestReadDirLinks(t *testing.T) {
	c := newTestClient(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "real.conf"), []byte("hello, world"))
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"conf":    "real.conf",
		"abs":     filepath.Join(dir, "real.conf"),
		"subdir":  "sub",
		"gone":    "missing.txt",
		"loop":    "loop",
		"subdir2": "./sub/",
	} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := ReadDir(c, dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Entry{}
	var names []string
	for _, e := range entries {
		got[e.Name] = e
		names = append(names, e.Name)
	}
	// Links to directories sort with the directories.
	if want := []string{"sub", "subdir", "subdir2", "abs", "conf", "gone", "loop", "real.conf"}; !slices.Equal(names, want) {
		t.Errorf("order %q, want %q", names, want)
	}
	for _, tc := range []struct {
		name, target string
		size         int64
		dir, broken  bool
	}{
		{"conf", "real.conf", 12, false, false},
		{"abs", filepath.Join(dir, "real.conf"), 12, false, false},
		{"subdir", "sub", -1, true, false},
		{"subdir2", "./sub/", -1, true, false},
		{"gone", "missing.txt", -1, false, true},
		{"loop", "loop", -1, false, true},
	} {
		e := got[tc.name]
		if !e.Link || e.Target != tc.target || e.IsDir() != tc.dir || e.Broken != tc.broken {
			t.Errorf("%s: %+v", tc.name, e)
		}
		if tc.size >= 0 && e.Size != tc.size {
			t.Errorf("%s: size %d, want the target's %d", tc.name, e.Size, tc.size)
		}
		if tc.dir && e.Mode.Perm() != 0o750 {
			t.Errorf("%s: mode %v, want the directory's", tc.name, e.Mode)
		}
	}
	if e := got["real.conf"]; e.Link || e.Target != "" || e.Broken {
		t.Errorf("a file: %+v", e)
	}
}

// An upload a retried transfer resumes goes on from the part the server
// still holds, and the file ends up whole.
func TestUploadResume(t *testing.T) {
	c := newTestClient(t)
	local, remote := t.TempDir(), t.TempDir()
	data := randomBytes(2 << 20)
	src := filepath.Join(local, "big.bin")
	writeFile(t, src, data)
	fi, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := path.Join(remote, "big.bin")
	writeFile(t, dst, data[:1<<20])

	resume := &Resume{}
	resume.set(dst, Partial{Done: 1 << 20, Size: fi.Size(), Mod: fi.ModTime()})
	var first, last int64 = -1, -1
	if err := Upload(context.Background(), c, src, remote, func(n int64) {
		if first < 0 {
			first = n
		}
		last = n
	}, resume); err != nil {
		t.Fatal(err)
	}
	if first < 1<<20 {
		t.Errorf("the resume started at %d, want the part already there", first)
	}
	if last != fi.Size() {
		t.Errorf("progress ended at %d of %d", last, fi.Size())
	}
	got, _ := os.ReadFile(dst)
	if !bytes.Equal(got, data) {
		t.Errorf("the resumed file differs (%d bytes)", len(got))
	}
}

// A part the server does not hold anymore starts the file over rather than
// resuming into bytes that are not there.
func TestUploadResumeStale(t *testing.T) {
	c := newTestClient(t)
	local, remote := t.TempDir(), t.TempDir()
	data := randomBytes(2 << 20)
	src := filepath.Join(local, "big.bin")
	writeFile(t, src, data)
	fi, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := path.Join(remote, "big.bin")
	writeFile(t, dst, data[:512<<10])

	resume := &Resume{}
	resume.set(dst, Partial{Done: 1 << 20, Size: fi.Size(), Mod: fi.ModTime()})
	var first int64 = -1
	if err := Upload(context.Background(), c, src, remote, func(n int64) {
		if first < 0 {
			first = n
		}
	}, resume); err != nil {
		t.Fatal(err)
	}
	if first >= 1<<20 {
		t.Errorf("the upload resumed at %d over a part that was not there", first)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
		t.Errorf("the rewritten file differs (%d bytes)", len(got))
	}
}

// A download a retried transfer resumes goes on from the part this machine
// still holds, and the file ends up whole.
func TestDownloadResume(t *testing.T) {
	c := newTestClient(t)
	remote, back := t.TempDir(), t.TempDir()
	data := randomBytes(2 << 20)
	writeFile(t, filepath.Join(remote, "big.bin"), data)
	// The remote file's time, as the SFTP server reports it: the resume's
	// record is made of that, not of the local file's nanoseconds.
	src := filepath.ToSlash(filepath.Join(remote, "big.bin"))
	fi, err := c.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(back, path.Base(src))
	if err := os.WriteFile(dst, data[:1<<20], 0o644); err != nil {
		t.Fatal(err)
	}
	resume := &Resume{}
	resume.set(dst, Partial{Done: 1 << 20, Size: fi.Size(), Mod: fi.ModTime()})
	var first, last int64 = -1, -1
	if _, err := Download(context.Background(), c, src, back, func(n int64) {
		if first < 0 {
			first = n
		}
		last = n
	}, resume); err != nil {
		t.Fatal(err)
	}
	if first < 1<<20 {
		t.Errorf("the resume started at %d, want the part already there", first)
	}
	if last != fi.Size() {
		t.Errorf("progress ended at %d of %d", last, fi.Size())
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
		t.Errorf("the resumed file differs (%d bytes)", len(got))
	}
}

// Copy sends a folder's files, and a single file, from one server to the
// other, through this machine.
func TestCopyBetweenServers(t *testing.T) {
	from, to := newTestClient(t), newTestClient(t)
	srcRoot, dstRoot := t.TempDir(), t.TempDir()
	big := randomBytes(1 << 20)
	html := []byte("<h1>hi</h1>")
	writeFile(t, filepath.Join(srcRoot, "site", "index.html"), html)
	writeFile(t, filepath.Join(srcRoot, "site", "assets", "app.bin"), big)
	one := randomBytes(4096)
	writeFile(t, filepath.Join(srcRoot, "one.bin"), one)

	var last int64
	if err := Copy(context.Background(), from, to, filepath.ToSlash(filepath.Join(srcRoot, "site")), filepath.ToSlash(dstRoot), func(n int64) { last = n }); err != nil {
		t.Fatal(err)
	}
	if want := int64(len(big) + len(html)); last != want {
		t.Errorf("progress ended at %d of %d", last, want)
	}
	got, _ := os.ReadFile(filepath.Join(dstRoot, "site", "assets", "app.bin"))
	if !bytes.Equal(got, big) {
		t.Errorf("the copied file differs (%d bytes)", len(got))
	}
	if got, _ := os.ReadFile(filepath.Join(dstRoot, "site", "index.html")); !bytes.Equal(got, html) {
		t.Errorf("the small file differs: %q", got)
	}

	if err := Copy(context.Background(), from, to, filepath.ToSlash(filepath.Join(srcRoot, "one.bin")), filepath.ToSlash(dstRoot), nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dstRoot, "one.bin")); !bytes.Equal(got, one) {
		t.Errorf("the single file differs (%d bytes)", len(got))
	}
}
