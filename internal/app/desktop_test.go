package app

import (
	"testing"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/vnc"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// A desktop tab shows its toolbar and the frame it has, even when the
// connection is gone: the last screen stays under the banner.
func TestDesktopViewDrawsScreen(t *testing.T) {
	a, p := testApp(t)
	h := &config.Host{ID: config.NewHostID(), Name: "mac", Addr: "10.0.0.21", Protocol: config.ProtocolVNC}
	a.hosts.Add(h)
	s := newSession(h)
	s.status = statusConnected
	d := s.desktop()
	d.screens = 2
	d.resize(64, 48)
	d.started = time.Now().Add(-2 * time.Hour)
	d.encrypted = true
	d.frames = 195
	d.fps = 12
	d.fpsHist = []float64{8, 12, 10, 14, 12}
	d.rxRate, d.txRate = 12000, 3000
	d.rxHist, d.txHist = []float64{8000, 12000, 9000, 12000, 12000}, []float64{2000, 3000, 2500, 3000, 3000}
	d.trafficIn, d.trafficOut = 2_400_000, 800_000
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			i := y*d.img.Stride + x*4
			if x < 32 {
				d.frame[i+0], d.frame[i+1], d.frame[i+2], d.frame[i+3] = 0xff, 0, 0, 0xff
			} else {
				d.frame[i+0], d.frame[i+1], d.frame[i+2], d.frame[i+3] = 0, 0, 0xff, 0xff
			}
		}
	}
	d.bmp = ui.NewBitmap(d.img)
	a.sessions = append(a.sessions, s)
	a.active = 0

	tt := ui.NewTester(a.View, float32(1280), float32(820))
	p.tt = tt
	tt.Frame()
	if !tt.HasText("64 × 48") {
		t.Errorf("no resolution; texts %q", tt.Texts())
	}
	if !tt.HasText(locales.DesktopFit()) || !tt.HasText(locales.DesktopActual()) {
		t.Errorf("no fit buttons; texts %q", tt.Texts())
	}
	if !tt.HasText(locales.DesktopAllScreens()) {
		t.Errorf("no screen selector; texts %q", tt.Texts())
	}
	saveShot(t, tt, "desktop-vnc-en.png")

	// Screen 2 is the right half, and the toolbar says so.
	d.selectScreen(1)
	if w, h := d.viewSize(); w != 32 || h != 48 {
		t.Errorf("screen 2 is %d×%d", w, h)
	}
	if got := d.show[0:4]; got[0] != 0 || got[2] != 0xff {
		t.Errorf("screen 2's first pixel %v", got)
	}
	tt.Frame()
	if !tt.HasText("32 × 48") || !tt.HasText(locales.DesktopScreen(2)) {
		t.Errorf("screen 2 not shown; texts %q", tt.Texts())
	}
	saveShot(t, tt, "desktop-vnc-screen2-en.png")
	d.selectScreen(-1)

	// The toolbar enters and leaves full screen.
	if err := tt.Click(locales.DesktopFullScreen()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.fullScreen.on || !tt.HasText(locales.DesktopExitFullScreen()) {
		t.Errorf("not full screen; texts %q", tt.Texts())
	}
	saveShot(t, tt, "desktop-vnc-full-en.png")
	if err := tt.Click("2"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if d.sel != 1 {
		t.Errorf("the floating screen 2 was not chosen: sel %d", d.sel)
	}
	if w, h := d.viewSize(); w != 32 || h != 48 {
		t.Errorf("the floating screen 2 is %d×%d", w, h)
	}
	if err := tt.Click(locales.DesktopAllScreens()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click(locales.DesktopExitFullScreen()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if a.fullScreen.on {
		t.Errorf("still full screen")
	}

	a.setLeftPage(leftSystem)
	tt.Frame()
	if !tt.HasText(locales.DesktopPanelProtocol()) || !tt.HasText("VNC") || !tt.HasText("64 × 48") {
		t.Errorf("no desktop panel; texts %q", tt.Texts())
	}
	saveShot(t, tt, "desktop-vnc-panel-en.png")
}

// near tells whether a and b are the same, to the precision of a
// layout's floats.
func closeTo(a, b float32) bool {
	d := a - b
	return d > -0.01 && d < 0.01
}

// The screen is centered in the view, at its aspect ratio when fitted,
// and its pixels are where the pointer maps them.
func TestDesktopPoint(t *testing.T) {
	box := ui.Rect{W: 1000, H: 600}
	r := desktopRect(box.W, box.H, 1920, 1080, true)
	if closeTo(r.W, 1000) == false || closeTo(r.H, 562.5) == false || closeTo(r.X, 0) == false || closeTo(r.Y, 18.75) == false {
		t.Errorf("fitted rect %+v", r)
	}
	if x, y, ok := desktopPoint(box, 1920, 1080, true, 500, 300); !ok || x != 960 || y != 540 {
		t.Errorf("center maps to %d,%d (%v)", x, y, ok)
	}
	// Above the screen is the letterbox, not the desktop.
	if _, _, ok := desktopPoint(box, 1920, 1080, true, 500, 5); ok {
		t.Errorf("the letterbox is the desktop")
	}
	// 1:1, the screen is larger than the view: it is cropped equally on
	// both sides, and the left edge is its own middle column.
	if x, y, ok := desktopPoint(box, 1920, 1080, false, 0, 0); !ok || x != 460 || y != 240 {
		t.Errorf("cropped origin maps to %d,%d (%v)", x, y, ok)
	}
}

// The keys of a desktop keep their positions: the scancode and keysym of
// a letter, an arrow's keysym, and the modifiers of a shortcut.
func TestDesktopKeys(t *testing.T) {
	a, ok := desktopKeyOf(ui.CodeKeyA)
	if !ok || a.sc != 0x1e || a.sym != 'a' || a.text != 'a' {
		t.Errorf("A %+v", a)
	}
	up, ok := desktopKeyOf(ui.CodeArrowUp)
	if !ok || up.sc != 0x48 || up.sym != 0x0ff52 || up.text != 0 {
		t.Errorf("ArrowUp %+v", up)
	}
	if enter, ok := desktopKeyOf(ui.CodeEnter); !ok || enter.sc != 0x1c || enter.text != 0 {
		t.Errorf("Enter %+v", enter)
	}
	if ctrl, ok := desktopKeyOf(ui.CodeControlLeft); !ok || ctrl.sc != 0x1d || ctrl.sym != 0x0ffe3 {
		t.Errorf("ControlLeft %+v", ctrl)
	}
	if _, ok := desktopKeyOf(ui.CodePower); ok {
		t.Errorf("a power key is passed to the desktop")
	}
}

// An RDP host is saved with its account, domain and the size of its
// desktop; an empty port is the protocol's.
func TestEditorSavesRDPHost(t *testing.T) {
	a, p := testApp(t)
	a.newConnection()
	tt := editorWindow(t, a, p)
	if err := tt.Click(locales.ProtocolRDP()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText(locales.EditorPageRDP()) {
		t.Fatalf("no RDP page; texts %q", tt.Texts())
	}
	if a.editor.port != "3389" {
		t.Fatalf("the port %q", a.editor.port)
	}
	if a.editor.user != "Administrator" {
		t.Errorf("the default user %q", a.editor.user)
	}
	if a.editor.rdpWidth != "1920" || a.editor.rdpHeight != "1080" {
		t.Errorf("the default size %s×%s", a.editor.rdpWidth, a.editor.rdpHeight)
	}
	typeInto(t, tt, locales.FieldHost(), "10.0.0.20")
	typeInto(t, tt, locales.FieldPassword(), "secret")
	typeInto(t, tt, locales.FieldDomain(), "CORP")
	a.editor.rdpWidth, a.editor.rdpHeight = "1920", "1080"
	saveShot(t, tt, "editor-rdp-en.png")
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatalf("%v", err)
	}
	tt.Frame()
	if len(a.hosts.Hosts) != 1 {
		t.Fatalf("hosts %v", a.hosts.Hosts)
	}
	h := a.hosts.Hosts[0]
	if !h.IsRDP() || h.ProtocolOrDefault() != config.ProtocolRDP || h.IsVNC() {
		t.Fatalf("host %+v", h)
	}
	if h.Addr != "10.0.0.20" || h.Port != 3389 || h.User != "Administrator" {
		t.Errorf("host %+v", h)
	}
	if got := h.Target(); got != "Administrator@10.0.0.20:3389" {
		t.Errorf("target %q", got)
	}
	if c := h.RDPConfig(); c.Width != 1920 || c.Height != 1080 || c.Domain != "CORP" {
		t.Errorf("RDP %+v", c)
	}
	if a.passwords[h.ID] != "secret" {
		t.Errorf("the password %q", a.passwords[h.ID])
	}
	if !h.NoMonitor || h.Proxy != nil || h.Tunnels != nil {
		t.Errorf("a desktop kept a shell's settings: %+v", h)
	}
}

// A VNC host is saved with its address and the password its server asks
// for: no user, and no size of its own.
func TestEditorSavesVNCHost(t *testing.T) {
	a, p := testApp(t)
	a.newConnection()
	tt := editorWindow(t, a, p)
	if err := tt.Click(locales.ProtocolVNC()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText(locales.EditorPageVNC()) {
		t.Fatalf("no VNC page; texts %q", tt.Texts())
	}
	if a.editor.port != "5900" {
		t.Fatalf("the port %q", a.editor.port)
	}
	if tt.HasText(locales.FieldUser()) {
		t.Errorf("a VNC page asks for a user; texts %q", tt.Texts())
	}
	typeInto(t, tt, locales.FieldName(), "mac")
	typeInto(t, tt, locales.FieldHost(), "10.0.0.21")
	typeInto(t, tt, locales.FieldPassword(), "vncpass")
	choose(t, tt, locales.FieldScreens(), "2")
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatalf("%v", err)
	}
	tt.Frame()
	if len(a.hosts.Hosts) != 1 {
		t.Fatalf("hosts %v", a.hosts.Hosts)
	}
	h := a.hosts.Hosts[0]
	if !h.IsVNC() || h.ProtocolOrDefault() != config.ProtocolVNC {
		t.Fatalf("host %+v", h)
	}
	if h.Addr != "10.0.0.21" || h.Port != 5900 || h.User != "" || h.RDP != nil {
		t.Errorf("host %+v", h)
	}
	if got := h.VNCConfig().Screens; got != 2 {
		t.Errorf("screens %d", got)
	}
	if got := h.Target(); got != "10.0.0.21:5900" {
		t.Errorf("target %q", got)
	}
	if a.passwords[h.ID] != "vncpass" {
		t.Errorf("the password %q", a.passwords[h.ID])
	}
}

// A TightVNC 4 server that offers SRP-6a alone says how to make it work.
func TestVNCSRPMessage(t *testing.T) {
	if got, want := describeError(vnc.ErrSRPOnly), locales.VncSRPOnly(); got != want {
		t.Errorf("describeError = %q, want %q", got, want)
	}
}

// A VNC desktop as wide as two or three 16:9 screens is split into them,
// even when the host did not say so; an ultrawide one is left whole.
func TestInferScreens(t *testing.T) {
	cases := []struct {
		w, h int
		want int
	}{
		{3840, 1080, 2},
		{3840, 1137, 2},
		{5760, 1080, 3},
		{2560, 1080, 1},
		{1280, 800, 1},
	}
	for _, c := range cases {
		d := &desktopState{autoScreens: true, screens: 1, w: c.w, h: c.h}
		d.inferScreens()
		if d.screens != c.want {
			t.Errorf("%d×%d: screens %d, want %d", c.w, c.h, d.screens, c.want)
		}
	}
}

// A full-screen image covers the view, and the pointer maps through the
// cropped part back to the desktop.
func TestDesktopPointCover(t *testing.T) {
	box := ui.Rect{W: 100, H: 100}
	if x, y, ok := desktopPointMode(box, 200, 100, true, true, 0, 50); !ok || x != 50 || y != 50 {
		t.Errorf("left edge = %d,%d,%v; want 50,50,true", x, y, ok)
	}
	if x, y, ok := desktopPointMode(box, 200, 100, true, true, 99, 50); !ok || x != 149 {
		t.Errorf("right edge = %d,%d,%v; want 149,50,true", x, y, ok)
	}
}

// A WSL host saves its distribution, account and folder, with no address
// or port: it runs on this computer.
func TestEditorSavesWSLHost(t *testing.T) {
	a, p := testApp(t)
	a.newConnection()
	tt := editorWindow(t, a, p)
	if err := tt.Click("WSL"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	typeInto(t, tt, locales.FieldName(), "Ubuntu")
	a.editor.wslDistro = "Ubuntu-24.04"
	a.editor.wslUser = "me"
	a.editor.wslDir = "/home/me"
	a.editor.wslCommand = "cd ~/project"
	tt.Frame()
	saveShot(t, tt, "editor-wsl-en.png")
	if err := tt.Click(locales.Ok()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if len(a.hosts.Hosts) != 1 {
		t.Fatalf("hosts %v", a.hosts.Hosts)
	}
	h := a.hosts.Hosts[0]
	if !h.IsWSL() || h.ProtocolOrDefault() != config.ProtocolWSL {
		t.Fatalf("host %+v", h)
	}
	if h.Addr != "" || h.Port != 0 {
		t.Errorf("WSL has an address: %+v", h)
	}
	w := h.WSLConfig()
	if w.Distro != "Ubuntu-24.04" || w.User != "me" || w.Directory != "/home/me" || w.Command != "cd ~/project" {
		t.Errorf("WSL settings %+v", w)
	}
	if got := h.Target(); got != "me@Ubuntu-24.04" {
		t.Errorf("target %q", got)
	}
}

// The WSL page's refresh shows the spinner while wsl.exe lists the
// distributions, like the serial page's.
func TestWSLRefreshShowsSpinner(t *testing.T) {
	a, p := testApp(t)
	a.newConnection()
	tt := editorWindow(t, a, p)
	if err := tt.Click("WSL"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	p.until(t, "the first distribution scan", func() bool { return !a.editor.wslLoading })
	tt.Frame()
	if err := tt.Click(locales.WslRefresh()); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.editor.wslLoading {
		t.Fatal("the refresh did not start")
	}
	if !tt.HasText(locales.WslScanning()) {
		t.Errorf("no scanning spinner; texts %q", tt.Texts())
	}
	saveShot(t, tt, "editor-wsl-refreshing-en.png")
	p.until(t, "the distributions", func() bool { return !a.editor.wslLoading })
}
