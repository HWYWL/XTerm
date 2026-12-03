package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The old finallyshell folder's files move into XTerm, without replacing
// what XTerm has already, and the old folder goes when it is empty.
func TestMigrateUserData(t *testing.T) {
	dir := t.TempDir()
	oldDir := filepath.Join(dir, "finallyshell")
	newDir := filepath.Join(dir, "XTerm")
	if err := os.MkdirAll(filepath.Join(oldDir, "history"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "hosts.json"), []byte(`{"version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "history", "h1.txt"), []byte("ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "updater.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	migrateUserDataDir(dir)

	for _, name := range []string{"hosts.json", filepath.Join("history", "h1.txt"), "updater.json"} {
		if _, err := os.Stat(filepath.Join(newDir, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Errorf("the old folder is still there: %v", err)
	}
}
