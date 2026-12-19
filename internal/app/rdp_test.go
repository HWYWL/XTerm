package app

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"finallyshell/internal/config"

	"github.com/egoist/mygo/ui"
)

// TestRDP connects to a real server and shows its first frame:
// set FINALLYSHELL_TEST_RDP=user:password@host:port.
func TestRDP(t *testing.T) {
	spec := strings.TrimSpace(os.Getenv("FINALLYSHELL_TEST_RDP"))
	if spec == "" {
		t.Skip("no FINALLYSHELL_TEST_RDP")
	}
	at := strings.LastIndex(spec, "@")
	if at < 0 {
		t.Fatalf("FINALLYSHELL_TEST_RDP is user:password@host:port, not %q", spec)
	}
	login, addr := spec[:at], spec[at+1:]
	user, password, _ := strings.Cut(login, ":")
	h := &config.Host{
		ID: config.NewHostID(), Name: "rdp-test", Addr: addr, User: user,
		Auth: config.AuthPassword, Protocol: config.ProtocolRDP,
	}
	h.RDP = &config.RDPSettings{Width: 1280, Height: 800}
	if i := strings.LastIndex(addr, ":"); i > 0 {
		h.Addr = addr[:i]
		if port, err := strconv.Atoi(addr[i+1:]); err == nil {
			h.Port = port
		}
	}
	a, p := testApp(t)
	a.hosts.Add(h)
	a.passwords[h.ID] = password
	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	t.Cleanup(a.CloseAll)
	a.openSessionIn(nil, h)
	s := a.current()
	if s == nil {
		t.Fatal("no session")
	}
	p.until(t, "the connection", func() bool { return s.status != statusConnecting })
	if s.status != statusConnected {
		t.Fatalf("status %v: %v", s.status, s.err)
	}
	p.until(t, "the first frame", func() bool { return s.desktop().bmp != nil })
	// Let the window run for a while: the first frame may be the blank one
	// the server sends before it draws the desktop.
	start := time.Now()
	p.until(t, "the desktop", func() bool { return time.Since(start) > 5*time.Second })
	tt.Frame()
	saveShot(t, tt, "rdp-real-en.png")
	if s.desktop().w <= 0 || s.desktop().h <= 0 {
		t.Errorf("no frame size: %d×%d", s.desktop().w, s.desktop().h)
	}
	// The screen takes the pointer and the keyboard.
	before := s.desktop().delivered.Load()
	tt.ClickAt(ui.Point{X: 800, Y: 400})
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	p.until(t, "the input to reach the connection", func() bool { return s.desktop().delivered.Load() > before })
	if s.status != statusConnected {
		t.Errorf("after 5s: status %v, err %v", s.status, s.err)
	}
}
