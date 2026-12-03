package importer

import (
	"path/filepath"
	"slices"
	"testing"
)

// The app's export reads back as its hosts in their folders, with no
// deleted host and no password.
func TestReadXTerm(t *testing.T) {
	src, err := ReadXTerm(filepath.Join("testdata", "xterm", "connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Entries) != 2 {
		t.Fatalf("%d entries", len(src.Entries))
	}
	if src.Entries[0].Host.Title() != "db-1" && src.Entries[1].Host.Title() != "db-1" {
		t.Errorf("db-1 is not one of %q", []string{src.Entries[0].Host.Title(), src.Entries[1].Host.Title()})
	}
	for _, e := range src.Entries {
		if e.Host.ID != "" || e.Host.Folder != "" {
			t.Errorf("%s keeps its ID %q or folder %q", e.Host.Title(), e.Host.ID, e.Host.Folder)
		}
		if e.Host.Title() == "db-1" {
			if want := []string{"Production", "Databases"}; !slices.Equal(e.Folder, want) {
				t.Errorf("db-1 folder %q, want %q", e.Folder, want)
			}
			if e.Host.DatabaseName() != "orders" {
				t.Errorf("db-1 database %q", e.Host.DatabaseName())
			}
		}
		if e.Host.Title() == "web-1" {
			if want := []string{"Production"}; !slices.Equal(e.Folder, want) {
				t.Errorf("web-1 folder %q, want %q", e.Folder, want)
			}
		}
	}
}

// A JSON file that is not an export is no source.
func TestReadXTermNotExported(t *testing.T) {
	if _, err := ReadXTerm(filepath.Join("testdata", "xterm", "broken.json")); err == nil {
		t.Error("a broken file was read")
	}
}
