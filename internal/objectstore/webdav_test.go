package objectstore

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/webdav"
)

// newWebDAVServer serves dir over WebDAV, behind the basic auth login.
func newWebDAVServer(t *testing.T, dir, user, pass string) *httptest.Server {
	t.Helper()
	handler := &webdav.Handler{FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A WebDAV folder lists a level, reads and writes a file, makes and
// removes folders, and asks for the basic auth login.
func TestWebDAVStore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := newWebDAVServer(t, dir, "user", "pass")
	s, err := NewWebDAV(WebDAVConfig{URL: srv.URL, User: "user", Password: "pass"})
	if err != nil {
		t.Fatalf("%v", err)
	}
	ctx := context.Background()
	if err := s.Probe(ctx); err != nil {
		t.Fatalf("probe: %v", err)
	}
	entries, err := s.List(ctx, "")
	if err != nil {
		t.Fatalf("%v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("root has %+v", entries)
	}
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	if !byName["sub"].Dir || byName["a.txt"].Size != 5 {
		t.Errorf("root entries %+v", entries)
	}
	sub, err := s.List(ctx, "sub")
	if err != nil || len(sub) != 1 || sub[0].Key != "sub/b.txt" || sub[0].Size != 5 {
		t.Errorf("sub: %+v, %v", sub, err)
	}

	body, err := s.Get(ctx, "a.txt")
	if err != nil {
		t.Fatalf("%v", err)
	}
	got, _ := io.ReadAll(body)
	body.Close()
	if string(got) != "hello" {
		t.Errorf("read %q", got)
	}

	data := strings.Repeat("x", 1000)
	var last int64
	if err := s.Put(ctx, "new/c.txt", strings.NewReader(data), int64(len(data)), "text/plain", func(n int64) { last = n }); err != nil {
		t.Fatalf("%v", err)
	}
	if last != int64(len(data)) {
		t.Errorf("progress ended at %d", last)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "new", "c.txt")); err != nil || string(b) != data {
		t.Errorf("written %q: %v", b, err)
	}
	if e, err := s.Stat(ctx, "new/c.txt"); err != nil || e.Size != int64(len(data)) || e.Dir {
		t.Errorf("stat: %+v, %v", e, err)
	}
	if err := s.Mkdir(ctx, "made"); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "made")); err != nil || !fi.IsDir() {
		t.Errorf("the folder was not made: %v", err)
	}
	if err := s.Delete(ctx, "sub", true); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
}
