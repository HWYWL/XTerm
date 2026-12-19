package app

import (
	"os"
	"path/filepath"
	"testing"

	"finallyshell/internal/config"
	"finallyshell/internal/sshtest"

	"github.com/egoist/mygo/ui"
)

// An SFTP-only session opens its host's files and stops there: its tab is
// the file panel, with no shell and no panes.
func TestSFTPOnlySession(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := sshtest.StartSFTP(t, home)
	a, p := testApp(t)
	h := &config.Host{ID: "files", Name: "files", Addr: srv.Host, Port: srv.Port, User: "tester", Auth: config.AuthPassword, Protocol: config.ProtocolSFTP}
	a.hosts.Add(h)
	a.passwords[h.ID] = sshtest.Password
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	a.openSession(h)
	s := a.current()
	p.until(t, "the files", func() bool {
		if s.hostKeyQ != nil {
			s.hostKeyQ.Answer <- true
			s.hostKeyQ = nil
		}
		return s.status == statusFailed || s.status == statusConnected && !s.files.loading && s.files.cwd != ""
	})
	if s.status != statusConnected {
		t.Fatalf("SFTP session: %s", describeError(s.err))
	}
	t.Cleanup(a.CloseAll)
	if s.term() != nil || s.panes.root != nil {
		t.Error("an SFTP-only session has a shell")
	}
	tt.Frame()
	if !tt.HasText("readme.txt") || !tt.HasText("etc") {
		t.Errorf("the file panel shows %q", tt.Texts())
	}
}

// The editor makes a host with the SFTP protocol: no monitor, no agent to
// forward, no tunnels, and the protocol saved.
func TestEditorSFTPProtocol(t *testing.T) {
	a, p := testApp(t)
	a.openEditor(nil, WindowMain)
	editorWindow(t, a, p)
	if a.editor.protocol != editorSSH {
		t.Fatalf("protocol %q", a.editor.protocol)
	}
	a.chooseProtocol(a.editor, editorSFTP)
	if a.editor.protocol != editorSFTP || a.editor.nav.Page != editorSSH {
		t.Fatalf("protocol %q, page %q", a.editor.protocol, a.editor.nav.Page)
	}
	a.editor.name, a.editor.addr = "files", "192.0.2.1"
	a.editor.port, a.editor.user = "22", "tester"
	a.editor.password = "secret"
	a.saveEditor()
	var h *config.Host
	for _, live := range a.hosts.Live() {
		if live.Name == "files" {
			h = live
		}
	}
	if h == nil {
		t.Fatal("the host was not saved")
	}
	if h.Protocol != config.ProtocolSFTP || !h.IsSFTP() {
		t.Errorf("protocol %q", h.Protocol)
	}
	if !h.NoMonitor || h.ForwardAgent || h.Tunnels != nil {
		t.Errorf("monitor %v, agent %v, tunnels %v", h.NoMonitor, h.ForwardAgent, h.Tunnels)
	}
}
