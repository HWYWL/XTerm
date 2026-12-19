package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/monitor"
	"finallyshell/internal/rdp"
	"finallyshell/internal/vnc"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// desktopState is a desktop session's connection and its screen. The
// UI thread owns all of it, but for the input queue, which sends the
// events the view takes, on a goroutine of its own so that a slow
// connection does not hold the window.
type desktopState struct {
	rdp *rdp.Client
	vnc *vnc.Client

	bmp     *ui.Bitmap
	frame   []byte // top-down RGBA of the whole desktop
	fullImg *image.RGBA
	show    []byte // the viewed region, when it is not the whole desktop
	showImg *image.RGBA
	img     *image.RGBA // what the bitmap shows: fullImg or showImg
	w, h    int         // the whole desktop
	view    image.Rectangle
	screens int // how many screens the desktop is made of, side by side
	sel     int // the screen shown, -1 for the whole desktop
	// autoScreens infers the screens of a VNC desktop from its width, when
	// the host did not say how many it has.
	autoScreens bool

	// pending is a redraw posted and not run yet: the frames that come
	// meanwhile are all in the one the view takes.
	pending atomic.Bool
	// wantFocus asks the view to take the keyboard in the next frame: a
	// connection just made, or a click on the screen.
	wantFocus bool

	fit                              bool // fit the desktop into the view; else 1:1
	lastX                            int  // the pointer, in the desktop's pixels
	lastY                            int
	textKey                          ui.KeyCode // the character key whose text the scancodes type
	clipboard                        string     // the local clipboard text last sent to the desktop
	clipFiles                        string     // the local clipboard files, as one string
	filePaths                        []string   // those files
	clipKnown                        bool
	frames                           int       // frames shown since the connection opened
	fps                              float64   // frames a second, over the last few seconds
	fpsAt                            time.Time // when fps was measured
	fpsBase                          int       // frames at that measurement
	started                          time.Time // when the connection came up
	lastFrame                        time.Time // when a frame last arrived
	encrypted                        bool      // whether the connection's traffic is protected
	vncVersion, vncSecurity          int
	rtt                              time.Duration
	trafficIn, trafficOut            uint64
	trafficAt                        time.Time
	rxRate, txRate                   float64
	fpsHist, rxHist, txHist, rttHist []float64
	buttons                          uint8  // VNC's buttons, pressed
	rdpFlags                         uint16 // RDP's pointer flags, pressed
	wheelX                           float32
	wheelY                           float32
	sent                             map[ui.KeyCode]desktopKey // keys whose press went to the server
	delivered                        atomic.Int64              // input jobs sent to the connection

	input   chan func()
	stop    chan struct{}
	inputMu sync.Mutex
}

// newDesktopState is a session's desktop, its screen fitted into the
// view until the toolbar says otherwise.
func newDesktopState() *desktopState {
	return &desktopState{fit: true, sel: -1, screens: 1, sent: map[ui.KeyCode]desktopKey{}}
}

// startInput starts the queue that sends the view's input, one event at
// a time: a VNC connection waits a little after each.
func (d *desktopState) startInput() {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	if d.input != nil {
		return
	}
	d.input, d.stop = make(chan func(), 128), make(chan struct{})
	ch, stop := d.input, d.stop
	go func() {
		for {
			select {
			case <-stop:
				return
			case job := <-ch:
				job()
			}
		}
	}()
}

// stopInput ends the queue, dropping the events not sent yet.
func (d *desktopState) stopInput() {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	if d.input == nil {
		return
	}
	close(d.stop)
	d.input, d.stop = nil, nil
}

// desktop is s's desktop, made the first time it is asked for.
func (s *Session) desktop() *desktopState {
	if s.desk == nil {
		s.desk = newDesktopState()
	}
	return s.desk
}

// connected tells whether the desktop's connection lives.
func (d *desktopState) connected() bool { return d.rdp != nil || d.vnc != nil }

// size is the desktop's size in pixels.
func (d *desktopState) size() (w, h int) {
	switch {
	case d.rdp != nil:
		return d.rdp.Size()
	case d.vnc != nil:
		return d.vnc.Size()
	}
	return d.w, d.h
}

// changed and done are the connection's frame signal and its end.
func (d *desktopState) changed() <-chan struct{} {
	if d.rdp != nil {
		return d.rdp.Changed()
	}
	if d.vnc != nil {
		return d.vnc.Changed()
	}
	return nil
}

func (d *desktopState) done() <-chan struct{} {
	if d.rdp != nil {
		return d.rdp.Done()
	}
	if d.vnc != nil {
		return d.vnc.Done()
	}
	return nil
}

// attach takes the connection the session made, its first frame waited
// for by the view.
func (d *desktopState) attach(rc *rdp.Client, vc *vnc.Client) {
	d.rdp, d.vnc = rc, vc
	d.wantFocus = true
	d.clipKnown = false // the new connection has no clipboard yet
	d.clipFiles, d.filePaths = "", nil
	d.started = time.Now()
	d.frames, d.fps, d.fpsAt, d.fpsBase = 0, 0, time.Time{}, 0
	d.lastFrame = time.Time{}
	d.trafficIn, d.trafficOut, d.trafficAt = 0, 0, time.Time{}
	d.rxRate, d.txRate = 0, 0
	d.encrypted = vc != nil && vc.Encrypted() || rc != nil && rc.Encrypted()
	if vc != nil {
		d.vncVersion, d.vncSecurity = vc.Version(), vc.Security()
	}
	d.startInput()
}

// detach forgets the connection once it ended, keeping the last frame on
// the screen under the banner that says so.
func (d *desktopState) detach() {
	d.rdp, d.vnc = nil, nil
	d.sent = map[ui.KeyCode]desktopKey{}
	d.stopInput()
}

// reset ends the connection, if one lives, keeping the desktop for the
// next one in the same tab.
func (d *desktopState) reset() {
	if d.rdp != nil {
		d.rdp.Close()
	}
	if d.vnc != nil {
		d.vnc.Close()
	}
	d.detach()
}

// close ends the connection and the input queue.
func (d *desktopState) close() {
	d.reset()
}

// snapshot takes the newest frame and shows it, on the UI thread: the
// connection copies its pixels into the view's own buffer, so that the
// bitmap never shows pixels the server writes.
func (d *desktopState) snapshot() bool {
	var (
		w, h int
		ok   bool
	)
	switch {
	case d.rdp != nil:
		w, h = d.rdp.Size()
		if len(d.frame) != w*h*4 {
			d.resize(w, h)
		}
		w, h, ok = d.rdp.Snapshot(d.frame)
	case d.vnc != nil:
		w, h = d.vnc.Size()
		if len(d.frame) != w*h*4 {
			d.resize(w, h)
		}
		w, h, ok = d.vnc.Snapshot(d.frame)
	}
	if !ok {
		return false
	}
	if w != d.w || h != d.h || d.fullImg == nil {
		d.resize(w, h)
	}
	d.prepareView()
	d.copyView()
	if d.bmp == nil {
		d.bmp = ui.NewBitmap(d.img)
	} else {
		d.bmp.Update(d.img)
	}
	d.frames++
	now := time.Now()
	d.lastFrame = now
	d.sampleTraffic(now)
	if d.fpsAt.IsZero() {
		d.fpsAt, d.fpsBase = now, d.frames
	} else if span := now.Sub(d.fpsAt); span >= time.Second {
		d.fps = float64(d.frames-d.fpsBase) / span.Seconds()
		d.fpsHist = appendHist(d.fpsHist, d.fps)
		d.fpsAt, d.fpsBase = now, d.frames
	}
	return true
}

// resize is a frame of w×h pixels, top-down RGBA: the whole desktop.
func (d *desktopState) resize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	d.w, d.h = w, h
	d.inferScreens()
	d.frame = make([]byte, w*h*4)
	d.fullImg = &image.RGBA{Pix: d.frame, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	d.show, d.showImg = nil, nil
	d.view = d.viewRect()
	d.img = d.fullImg
	if d.view != image.Rect(0, 0, w, h) {
		d.prepareView()
	}
}

// screenRect is screen i of the desktop, in its pixels: the screens are
// side by side, as wide as the others.
func (d *desktopState) screenRect(i int) image.Rectangle {
	if d.w <= 0 || d.h <= 0 || d.screens <= 1 || i < 0 || i >= d.screens {
		return image.Rect(0, 0, d.w, d.h)
	}
	sw := d.w / d.screens
	x0, x1 := i*sw, (i+1)*sw
	if i == d.screens-1 {
		x1 = d.w
	}
	return image.Rect(x0, 0, x1, d.h)
}

// inferScreens reads a VNC server's screens from the shape of its
// desktop, when the editor left the count at one: two or more screens
// side by side make it as wide as that many 16:9 ones. A desktop that
// does not fit is left whole.
func (d *desktopState) inferScreens() {
	if !d.autoScreens || d.screens > 1 || d.w <= 0 || d.h <= 0 {
		return
	}
	aspect := float64(d.w) / float64(d.h)
	n := int(math.Round(aspect / 1.78))
	if n < 2 || n > config.MaxDesktopScreens {
		return
	}
	if math.Abs(aspect/float64(n)-1.78) > 0.25 {
		return
	}
	d.screens = n
}

// viewRect is the part of the desktop the tab shows.
func (d *desktopState) viewRect() image.Rectangle {
	if d.w <= 0 || d.h <= 0 {
		return image.Rectangle{}
	}
	if d.sel < 0 || d.sel >= d.screens {
		return image.Rect(0, 0, d.w, d.h)
	}
	return d.screenRect(d.sel)
}

// viewSize is the size of the part of the desktop the tab shows.
func (d *desktopState) viewSize() (w, h int) {
	if r := d.viewRect(); !r.Empty() {
		return r.Dx(), r.Dy()
	}
	return d.w, d.h
}

// selectScreen shows screen i, -1 for the whole desktop, and redraws
// what the tab has now.
func (d *desktopState) selectScreen(i int) {
	if i < 0 || i >= d.screens {
		d.sel = -1
	} else {
		d.sel = i
	}
	d.view = d.viewRect()
	d.lastX, d.lastY = d.view.Min.X+d.view.Dx()/2, d.view.Min.Y+d.view.Dy()/2
	d.prepareView()
	d.copyView()
	if d.bmp != nil {
		d.bmp.Update(d.img)
	}
}

// prepareView makes img the part of the desktop the tab shows, and its
// buffer when that is not the whole desktop.
func (d *desktopState) prepareView() {
	if d.w <= 0 || d.h <= 0 {
		return
	}
	d.view = d.viewRect()
	if d.view.Dx() == d.w && d.view.Dy() == d.h {
		d.img = d.fullImg
		return
	}
	need := d.view.Dx() * d.view.Dy() * 4
	if len(d.show) != need {
		d.show = make([]byte, need)
		d.showImg = &image.RGBA{Pix: d.show, Stride: d.view.Dx() * 4, Rect: image.Rect(0, 0, d.view.Dx(), d.view.Dy())}
	}
	d.img = d.showImg
}

// copyView copies the viewed part of the whole desktop into show.
func (d *desktopState) copyView() {
	r := d.view
	if r.Dx() == d.w && r.Dy() == d.h || len(d.show) == 0 {
		return
	}
	row := r.Dx() * 4
	for y := 0; y < r.Dy(); y++ {
		src := (r.Min.Y+y)*d.w*4 + r.Min.X*4
		dst := y * row
		copy(d.show[dst:dst+row], d.frame[src:src+row])
	}
}

func appendHist(h []float64, v float64) []float64 {
	h = append(h, v)
	if len(h) > monitor.HistoryLen {
		h = h[len(h)-monitor.HistoryLen:]
	}
	return h
}

// chartHist stretches a short history across the graph's width, so the
// curve fills the panel before HistoryLen samples have come. A full
// history is used as it is.
func chartHist(h []float64) []float64 {
	if len(h) == 0 {
		return make([]float64, monitor.HistoryLen)
	}
	if len(h) >= monitor.HistoryLen {
		return h[len(h)-monitor.HistoryLen:]
	}
	out := make([]float64, monitor.HistoryLen)
	for i := range out {
		pos := float64(i) * float64(len(h)-1) / float64(monitor.HistoryLen-1)
		lo := int(pos)
		hi := min(lo+1, len(h)-1)
		out[i] = h[lo] + (h[hi]-h[lo])*(pos-float64(lo))
	}
	return out
}

// sampleTraffic records the bytes the connection has moved, and the rate
// since the last sample, at most once a second.
func (d *desktopState) sampleTraffic(now time.Time) {
	var in, out uint64
	switch {
	case d.rdp != nil:
		in, out = d.rdp.Traffic()
	case d.vnc != nil:
		in, out = d.vnc.Traffic()
	default:
		return
	}
	if !d.trafficAt.IsZero() {
		if span := now.Sub(d.trafficAt); span >= time.Second {
			d.rxRate = float64(in-d.trafficIn) / span.Seconds()
			d.txRate = float64(out-d.trafficOut) / span.Seconds()
			d.rxHist = appendHist(d.rxHist, d.rxRate)
			d.txHist = appendHist(d.txHist, d.txRate)
			d.trafficIn, d.trafficOut, d.trafficAt = in, out, now
			if d.rdp != nil {
				if rtt, ok := d.rdp.RTT(); ok {
					d.rttHist = appendHist(d.rttHist, float64(rtt.Microseconds())/1000)
				}
			}
		}
	} else {
		d.trafficIn, d.trafficOut, d.trafficAt = in, out, now
	}
	if d.rdp != nil {
		if rtt, ok := d.rdp.RTT(); ok {
			d.rtt = rtt
		}
	}
}

// wake has the window draw a frame, once while one is still to run.
func (d *desktopState) wake(a *App) {
	if d.pending.CompareAndSwap(false, true) {
		a.post(func() {
			d.pending.Store(false)
			a.redraw()
		})
	}
}

// ask sends job to the input queue, dropping it when the connection is
// gone or the queue is full: an event no longer than its own key is not
// worth a stall of the window.
func (d *desktopState) ask(job func()) {
	d.inputMu.Lock()
	ch, stop := d.input, d.stop
	d.inputMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case <-stop:
		return
	default:
	}
	select {
	case ch <- func() {
		job()
		d.delivered.Add(1)
	}:
	default:
	}
}

// connectDesktop connects s, a desktop, on a goroutine, and starts the
// view's frames from its connection.
func (a *App) connectDesktop(s *Session) {
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err = statusConnecting, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	// The editor may change the saved host while the connection is made:
	// the connection goes on with what it was given.
	host := *s.Host
	h := &host
	d := s.desktop()
	d.reset()
	pw := a.passwords[h.ID]
	cfg := h.RDPConfig()
	d.screens = 1
	d.autoScreens = true
	if h.IsVNC() {
		d.screens = h.VNCConfig().Screens
		d.autoScreens = d.screens <= 1
	}
	d.sel = -1
	go func() {
		var (
			rc  *rdp.Client
			vc  *vnc.Client
			err error
		)
		if h.IsRDP() {
			rc, err = rdp.Dial(ctx, rdp.Config{
				Addr: h.AddrPort(config.RDPPort), User: h.User, Password: pw,
				Domain: cfg.Domain, Width: cfg.Width, Height: cfg.Height,
			}, func() { d.wake(a) })
		} else {
			vc, err = vnc.Dial(ctx, h.AddrPort(config.VNCPort), pw)
		}
		if err != nil {
			a.post(func() {
				if ctx.Err() == nil {
					s.status, s.err = statusFailed, err
					a.assetLogin(s.Host, false)
				}
			})
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				if rc != nil {
					rc.Close()
				}
				if vc != nil {
					vc.Close()
				}
				return
			}
			d.attach(rc, vc)
			a.desktopWake(d)
			s.ip = h.Addr
			s.status, s.err = statusConnected, nil
			a.loggedIn(h)
			a.noteConnected(h)
			a.assetLogin(s.Host, true)
			a.setLeftPage(leftSystem)
			a.desktopLoop(s, d, ctx)
		})
	}()
}

// desktopLoop follows a desktop's frames and its end. It runs as a
// goroutine of its own; what it changes, it posts.
func (a *App) desktopLoop(s *Session, d *desktopState, ctx context.Context) {
	changed, done := d.changed(), d.done()
	rc, vc := d.rdp, d.vnc
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				var err error
				if rc != nil {
					err = rc.Err()
				}
				if vc != nil {
					err = vc.Err()
				}
				a.post(func() {
					if ctx.Err() != nil {
						return
					}
					d.detach()
					if err == nil || errors.Is(err, rdp.ErrDisconnected) {
						// The server ended the session, as a logoff or an
						// administrator's disconnect does: not a failure of
						// the connection, and nothing to retry by itself.
						s.status, s.err = statusClosed, nil
						return
					}
					s.status, s.err = statusFailed, err
					a.assetLogin(s.Host, false)
				})
				return
			case <-changed:
				d.wake(a)
			}
		}
	}()
}

// desktopPanel is a desktop in the left column: where it is, its
// protocol and the size of its screen, which has no shell's stats.
func vncSecurityName(security int) string {
	switch security {
	case 1:
		return locales.DesktopAuthNone()
	case 2:
		return locales.DesktopAuthVNC()
	case 5:
		return "RSA-AES"
	case 30:
		return "Apple Remote Desktop"
	}
	return "-"
}

func (a *App) desktopPanel(s *Session) {
	d := s.desktop()
	w, h := d.size()
	proto := "VNC"
	encoding := locales.DesktopEncodingVNC()
	if s.isRDP() {
		proto = "RDP"
		encoding = locales.DesktopEncodingRDP()
	}
	ip := s.ip
	if ip == "" && s.Host != nil {
		ip = s.Host.Addr
	}
	size := "-"
	if w > 0 && h > 0 {
		size = fmt.Sprintf("%d × %d", w, h)
	}
	yes, no := locales.DesktopMonitorYes(), locales.DesktopMonitorNo()
	secure := no
	if d.encrypted {
		secure = yes
	}
	duration := "-"
	if !d.started.IsZero() && s.status == statusConnected {
		duration = formatUptime(time.Since(d.started))
	}
	frozen := "-"
	if !d.lastFrame.IsZero() {
		if since := time.Since(d.lastFrame); since > 5*time.Second {
			frozen = locales.DesktopMonitorFrozen(int(since.Seconds()))
		} else {
			frozen = locales.DesktopMonitorLive()
		}
	}
	row := func(label, value string) {
		ui.Row().Style(style.Gap(6)).Children(func() {
			ui.Text(label).Style(style.FontSize(11.5), style.Width(78), style.TextColor(theme.TextMuted))
			ui.Text(value).Style(style.FontSize(11.5), style.SingleLine(true), style.MinWidth(0))
		})
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(5)).Children(func() {
		ui.Text(locales.DesktopPanelTitle()).Style(style.FontSize(13), style.FontWeight(style.Bold))
		section(locales.DesktopMonitorConnection(), nil)
		row(locales.DesktopMonitorState(), s.statusText())
		row(locales.DesktopMonitorTarget(), "IP "+ip)
		row(locales.DesktopPanelProtocol(), proto)
		if s.isVNC() && d.vncVersion > 0 {
			row("RFB", fmt.Sprintf("3.%d", d.vncVersion))
			row(locales.DesktopMonitorAuth(), vncSecurityName(d.vncSecurity))
		}
		row(locales.DesktopMonitorEncrypted(), secure)
		row(locales.DesktopMonitorDuration(), duration)
		if s.status != statusConnected {
			reason := s.statusText()
			if s.err != nil {
				reason = describeError(s.err)
			}
			row(locales.DesktopMonitorReason(), reason)
		}
		section(locales.DesktopMonitorPicture(), nil)
		ui.Row().Style(style.Gap(4), style.Margin(0, 2, 0, 0)).Children(func() {
			widgets.Donut("FPS", d.fps/60, fmt.Sprintf("%.0f", d.fps), theme.Accent)
			health, healthText := 0.0, locales.DesktopMonitorLive()
			if d.lastFrame.IsZero() {
				healthText = "-"
			} else if since := time.Since(d.lastFrame); since > 5*time.Second {
				health = 0
				healthText = fmt.Sprintf("%.0fs", since.Seconds())
			} else {
				health = 1 - float64(since)/float64(5*time.Second)
			}
			widgets.Donut(locales.DesktopMonitorFrozenLabel(), health, healthText, colors.cpuRing)
			if s.isRDP() {
				rtt := 1 - math.Min(float64(d.rtt)/float64(100*time.Millisecond), 1)
				text := "-"
				if d.rtt > 0 {
					text = fmt.Sprintf("%.0f", float64(d.rtt.Microseconds())/1000)
				}
				widgets.Donut(locales.DesktopMonitorRTT(), rtt, text, colors.memRing)
			} else {
				widgets.Donut(locales.DesktopMonitorFrames(), math.Min(float64(d.frames)/1000, 1), strconv.Itoa(d.frames), colors.diskRing)
			}
		})
		row(locales.DesktopPanelSize(), size)
		row(locales.DesktopMonitorFPS(), fmt.Sprintf("%.1f fps", d.fps))
		widgets.Curve(monitor.HistoryLen, [][]float64{chartHist(d.fpsHist)}, []style.Color{theme.Accent}, 44)
		row(locales.DesktopMonitorFrames(), strconv.Itoa(d.frames))
		row(locales.DesktopMonitorEncoding(), encoding)
		row(locales.DesktopMonitorFrozenLabel(), frozen)
		section(locales.DesktopMonitorTraffic(), func() { widgets.Muted(graphWindow()).Style(style.FontSize(10)) })
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text("↓ "+formatRate(d.rxRate)).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
			ui.Text("↑ "+formatRate(d.txRate)).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
		})
		widgets.Curve(monitor.HistoryLen, [][]float64{chartHist(d.rxHist), chartHist(d.txHist)}, []style.Color{rxChart, txChart}, 52)
		row(locales.DesktopMonitorDown(), formatBytes(float64(d.trafficIn)))
		row(locales.DesktopMonitorUp(), formatBytes(float64(d.trafficOut)))
		if s.isRDP() {
			latencyCard(d.rtt, chartHist(d.rttHist))
		}
		clip := locales.DesktopMonitorClipboardValue()
		if s.isVNC() {
			clip = locales.DesktopMonitorClipboardText()
		}
		row(locales.DesktopMonitorClipboard(), clip)
	})
}

// desktopView is a desktop session's area: its toolbar, and its screen.
func (a *App) desktopView(s *Session) {
	d := s.desktop()
	if s.status == statusConnected && d.connected() {
		d.snapshot()
		a.desktopSyncClipboard(s, d)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d.bmp == nil {
		connecting := s.status == statusConnecting || s.status == statusConnected
		msg := ui.Column().Key("desktop-wait").Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(12))
		if !connecting {
			msg.Focusable().FocusRing(false).AutoFocus()
		}
		msg.Children(func() {
			if connecting {
				// TODO(mygo 1.0): .TextColor(a.termColors().Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Spinner().Style(style.TextColor(a.termColors().Foreground), style.FontSize(22))
				// TODO(mygo 1.0): .TextColor(a.termColors().Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.ConnectingTo(s.target())).Style(style.TextColor(a.termColors().Foreground))
			} else {
				// TODO(mygo 1.0): .TextColor(a.termColors().Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.statusText()).Style(style.TextColor(a.termColors().Foreground), style.FontSize(15))
			}
		})
		return
	}
	a.desktopBar(s, d)
	ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.desktopScreen(s, d, false)
		a.desktopFloating(s, d, false)
	})
}

// desktopFull is the desktop in the window's full screen: the screen
// alone, without the card around it or the toolbar, and the floating
// controls over it.
func (a *App) desktopFull(s *Session) {
	d := s.desktop()
	d.snapshot()
	a.desktopSyncClipboard(s, d)
	ui.Box().Key("desktop-full").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, 255))).Children(func() {
		a.desktopScreen(s, d, true)
		a.desktopFloating(s, d, true)
	})
}

// desktopScreen is the framebuffer, fitted into its box, with the input
// the desktop takes.
func (a *App) desktopScreen(s *Session, d *desktopState, full bool) {
	fit := ui.Contain
	cover := false
	if !d.fit {
		fit = ui.ScaleDown
	}
	if full {
		// The whole screen, at the size that fits the window: no card
		// around it, and no part of it cropped.
		cover = false
	}
	// TODO(mygo 1.0): TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)
	img := ui.Image(d.bmp).Fit(fit).Style(style.Width(style.Fill), style.Height(style.Fill)).
		Focusable().FocusRing(false).TextCaret(ui.Rect{}).
		Label(locales.DesktopFit()).Tooltip(locales.DesktopClickToType())
	if d.wantFocus {
		img.AutoFocus()
		d.wantFocus = false
	}
	if !img.Focused() && len(d.sent) > 0 {
		a.desktopReleaseAll(d)
	}
	// The element belongs to this build pass; a handler that runs with an
	// input event may not ask it for its bounds then. The last frame's box
	// is the one the pointer came through.
	box := img.Bounds()
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	img.HandleInput(func(ev ui.InputEvent) bool {
		return a.desktopInput(s, d, box, cover, ev)
	})
}

// desktopFloating is the small controls over the screen: the screens of a
// desktop that has several, leaving full screen, and the keys its keyboard
// has not. It is drawn over the image, not in the toolbar, so that it
// still shows in full screen.
func (a *App) desktopFloating(s *Session, d *desktopState, full bool) {
	live := s.status == statusConnected && d.connected()
	if full {
		a.desktopSide(s, d, live)
		a.desktopStats(s, d)
		return
	}
	if d.screens <= 1 {
		return
	}
	ui.Row().Key("desktop-floating").Style(style.Position(style.Absolute), style.Top(10), style.Right(10), style.Gap(3), style.Padding(4, 4), style.Radius(7), style.Background(style.RGBA(16, 18, 22, 185)), style.Align(style.Center)).Children(func() {
		if d.screens > 1 {
			a.desktopPill(locales.DesktopAllScreens(), d.sel < 0, func() {
				d.selectScreen(-1)
				d.wantFocus = true
				a.redraw()
			})
			for i := 0; i < d.screens; i++ {
				i := i
				a.desktopPill(strconv.Itoa(i+1), d.sel == i, func() {
					d.selectScreen(i)
					d.wantFocus = true
					a.redraw()
				})
			}
		}
		if live {
			a.desktopPill(locales.DesktopPaste(), false, func() {
				a.desktopPaste(d)
				d.wantFocus = true
			})
			a.desktopPill("Ctrl+Alt+Del", false, func() {
				a.desktopKeys(d, "ctrl-alt-del")
				d.wantFocus = true
			})
		}
		label := locales.DesktopFullScreen()
		if full {
			label = locales.DesktopExitFullScreen()
		}
		a.desktopPill(label, false, func() {
			a.setFullScreen(!full)
			d.wantFocus = true
			a.redraw()
		})
	})
}

// desktopSide is the small control column of full screen, at the right:
// the connection, the screens, and the keys the desktop's keyboard has
// not, without a bar across the screen.
func (a *App) desktopSide(s *Session, d *desktopState, live bool) {
	ui.Column().Key("desktop-side").Style(style.Position(style.Absolute), style.Top(10), style.Right(10), style.Width(118), style.Padding(8), style.Gap(4), style.Radius(8), style.Background(style.RGBA(16, 18, 22, 200))).Children(func() {
		ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(style.RGBA(63, 185, 80, 255)), style.NoShrink(true))
			ui.Text(locales.DesktopConnected()).Style(style.FontSize(10), style.TextColor(style.RGBA(220, 224, 230, 255)))
		})
		if live {
			a.desktopSideButton(locales.DesktopRefresh(), false, func() { a.desktopRefresh(d) })
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.screens > 1 {
			ui.Text(locales.DesktopScreens()).Style(style.FontSize(9), style.TextColor(style.RGBA(150, 156, 166, 255)))
			a.sideButton(locales.DesktopAllScreens(), d.sel < 0, func() {
				d.selectScreen(-1)
				d.wantFocus = true
				a.redraw()
			})
			for i := 0; i < d.screens; i++ {
				i := i
				a.sideButton(strconv.Itoa(i+1), d.sel == i, func() {
					d.selectScreen(i)
					d.wantFocus = true
					a.redraw()
				})
			}
		}
		if live {
			a.sideButton("Ctrl+Alt+Del", false, func() {
				a.desktopKeys(d, "ctrl-alt-del")
				d.wantFocus = true
			})
		}
		a.sideButton(locales.DesktopExitFullScreen(), false, func() {
			a.setFullScreen(false)
			d.wantFocus = true
			a.redraw()
		})
		a.sideButtonTone(locales.DesktopDisconnect(), style.RGBA(185, 55, 55, 255), func() {
			a.disconnectSession(s)
		})
	})
}

// desktopStats is the small performance panel of full screen, at the
// left: what the connection is showing.
func (a *App) desktopStats(s *Session, d *desktopState) {
	proto := "RDP"
	encoding := locales.DesktopBitmap()
	if s.isVNC() {
		proto, encoding = "VNC", "RAW"
	}
	row := func(label, value string) {
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Text(label).Style(style.FontSize(9), style.Width(88), style.TextColor(style.RGBA(150, 156, 166, 255)))
			ui.Text(value).Style(style.FontSize(9), style.TextColor(style.RGBA(226, 230, 235, 255)))
		})
	}
	ui.Column().Key("desktop-stats").Style(style.Position(style.Absolute), style.Top(10), style.Left(10), style.Width(190), style.Padding(9), style.Gap(3), style.Radius(8), style.Background(style.RGBA(16, 18, 22, 200))).Children(func() {
		ui.Text(proto+" · "+locales.DesktopStats()).Style(style.FontSize(10), style.TextColor(style.RGBA(226, 230, 235, 255)))
		row(locales.DesktopStatus(), locales.DesktopOK())
		row(locales.DesktopSize(), fmt.Sprintf("%d × %d", d.w, d.h))
		row(locales.DesktopFPS(), fmt.Sprintf("%.0f fps", d.fps))
		row(locales.DesktopFrames(), strconv.Itoa(d.frames))
		row(locales.DesktopEncoding(), encoding)
	})
}

// sideButton is one row of the full-screen side column: true when it was
// clicked.
func (a *App) desktopSideButton(label string, chosen bool, fn func()) bool {
	bg := style.RGBA(48, 52, 60, 255)
	if chosen {
		bg = theme.Accent
	}
	b := ui.Box().Style(style.Width(style.Fill), style.Height(25), style.Padding(0, 6), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.Background(bg), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	b.Children(func() { ui.Text(label).Style(style.FontSize(10), style.TextColor(style.RGBA(230, 233, 238, 255))) })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
	if b.Clicked() {
		fn()
		return true
	}
	return false
}

func (a *App) sideButton(label string, chosen bool, fn func()) {
	a.desktopSideButton(label, chosen, fn)
}

func (a *App) sideButtonTone(label string, bg style.Color, fn func()) {
	b := ui.Box().Style(style.Width(style.Fill), style.Height(25), style.Padding(0, 6), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.Background(bg), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	b.Children(func() { ui.Text(label).Style(style.FontSize(10), style.TextColor(style.RGBA(255, 255, 255, 255))) })
	b.OnClick(func() {
		defer touch()

		fn()
	})
}

// desktopPill is one of the floating controls: a small label, all in the
// window's colors, that takes no keyboard focus.
func (a *App) desktopPill(label string, chosen bool, fn func()) {
	bg := style.RGBA(48, 52, 60, 255)
	text := style.RGBA(230, 233, 238, 255)
	if chosen {
		bg = theme.Accent
		text = style.RGBA(255, 255, 255, 255)
	}
	pill := ui.Box().Style(style.Height(24), style.Padding(0, 7), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.Background(bg), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	pill.Children(func() { ui.Text(label).Style(style.FontSize(11), style.TextColor(text)) })
	pill.OnClick(func() {
		defer touch()

		fn()
	})
}

// desktopRefresh asks the desktop to repaint all of itself, as a window
// moved out from under it does.
func (a *App) desktopRefresh(d *desktopState) {
	rc, vc := d.rdp, d.vnc
	switch {
	case vc != nil:
		d.ask(func() { vc.Refresh() })
	case rc != nil:
		d.ask(func() { rc.Refresh() })
	}
}

// desktopSendFiles offers files from this computer on the RDP clipboard:
// the remote user pastes them from Explorer as if copied there.
func (a *App) desktopSendFiles(s *Session) {
	files, err := a.plat.OpenFiles(locales.DesktopSendFile(), false)
	if err != nil || len(files) == 0 {
		return
	}
	d := s.desktop()
	d.ask(func() {
		if d.rdp != nil {
			d.rdp.SetClipboardFiles(files)
		}
	})
}

// desktopSyncClipboard gives the server the local clipboard when it
// changed, so that a paste in the desktop pastes what was copied here.
func (a *App) desktopSyncClipboard(s *Session, d *desktopState) {
	c := ui.Current()
	if s.status != statusConnected || !d.connected() {
		return
	}
	// Files take the clipboard when it has them: an Explorer copy is a
	// file list, not text, and RDP carries it over its own file stream.
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	data := c.Services().ReadClipboardData(transfer.FileList)
	if paths, err := data.Files(); err == nil && len(paths) > 0 {
		key := strings.Join(paths, "\x00")
		if !d.clipKnown || key != d.clipFiles {
			d.clipKnown, d.clipFiles, d.clipboard = true, key, ""
			d.filePaths = paths
			a.desktopClipboardFiles(d, paths)
		}
		return
	}
	if d.clipFiles != "" {
		d.clipFiles, d.filePaths = "", nil
		a.desktopClipboardFiles(d, nil)
	}
	// TODO(mygo 1.0): c.ReadClipboard is gone: c.Clipboard().Text() (Data for other formats)
	if text := c.ReadClipboard(); !d.clipKnown || text != d.clipboard {
		d.clipKnown, d.clipboard = true, text
		if text != "" {
			a.desktopClipboard(d, text)
		}
	}
}

// desktopPaste puts the local clipboard on the desktop's and presses
// Ctrl+V there: the toolbar's way to paste into a remote window.
func (a *App) desktopPaste(d *desktopState) {
	rc, vc := d.rdp, d.vnc
	paths, text := append([]string(nil), d.filePaths...), d.clipboard
	d.ask(func() {
		switch {
		case rc != nil:
			if len(paths) > 0 {
				rc.SetClipboardFiles(paths)
			} else {
				rc.SetClipboard(text)
			}
			time.Sleep(120 * time.Millisecond)
			for _, k := range []struct {
				sc   uint16
				ext  bool
				down bool
			}{{0x1d, false, true}, {0x2f, false, true}, {0x2f, false, false}, {0x1d, false, false}} {
				rc.KeyExtended(k.sc, k.ext, k.down)
			}
		case vc != nil:
			vc.CutText(text)
			time.Sleep(60 * time.Millisecond)
			for _, k := range []struct {
				sym  uint32
				down bool
			}{{vnc.KeyControlL, true}, {'v', true}, {'v', false}, {vnc.KeyControlL, false}} {
				vc.Key(k.sym, k.down)
			}
		}
	})
}

// desktopClipboardFiles gives the RDP server local files to paste. VNC has
// no standard file clipboard, so it has none.
func (a *App) desktopClipboardFiles(d *desktopState, paths []string) {
	rc := d.rdp
	if rc == nil {
		return
	}
	d.ask(func() { rc.SetClipboardFiles(paths) })
}

// desktopClipboard gives the server the local clipboard's text, so that a
// paste in its desktop pastes what was copied here.
func (a *App) desktopClipboard(d *desktopState, text string) {
	rc, vc := d.rdp, d.vnc
	switch {
	case vc != nil:
		d.ask(func() { vc.CutText(text) })
	case rc != nil:
		d.ask(func() { rc.SetClipboard(text) })
	}
}

// desktopWake nudges the pointer once a connection is up: Windows may keep
// the panel of a machine that was idle or asleep dark until it sees input,
// even though the session is back.
func (a *App) desktopWake(d *desktopState) {
	rc, vc := d.rdp, d.vnc
	switch {
	case vc != nil:
		d.ask(func() { vc.Pointer(0, 0, 0) })
	case rc != nil:
		d.ask(func() { rc.Mouse(0, 0, rdp.Move) })
	}
}

// desktopReleaseAll lets go of the keys whose presses the desktop got,
// as the focus leaves the screen: a Ctrl held over the toolbar must not
// stay down there.
func (a *App) desktopReleaseAll(d *desktopState) {
	rc, vc := d.rdp, d.vnc
	keys := make([]desktopKey, 0, len(d.sent))
	for _, k := range d.sent {
		keys = append(keys, k)
	}
	d.sent = map[ui.KeyCode]desktopKey{}
	d.ask(func() {
		for _, k := range keys {
			switch {
			case vc != nil:
				if k.sym != 0 {
					vc.Key(k.sym, false)
				}
			case rc != nil:
				if k.sc != 0 {
					rc.Key(k.sc, false)
				}
			}
		}
	})
}

// desktopBar is the row over a desktop: its size, how it fills the
// view, the screens it is made of, and the keys the desktop's own
// keyboard has not.
func (a *App) desktopBar(s *Session, d *desktopState) {
	w, h := d.viewSize()
	live := s.status == statusConnected && d.connected()
	// TODO(mygo 1.0): .BorderColor(theme.Border.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(6, 10), style.Gap(8), style.Align(style.Center), style.BorderColor(theme.Border.Alpha(0.3)), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Textf("%d × %d", w, h).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.screens > 1 {
			opts := make([]string, d.screens+1)
			opts[0] = locales.DesktopAllScreens()
			for i := 0; i < d.screens; i++ {
				opts[i+1] = locales.DesktopScreen(i + 1)
			}
			choice := opts[0]
			if d.sel >= 0 && d.sel < d.screens {
				choice = opts[d.sel+1]
			}
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if selectInput(&choice, opts).Style(style.Width(140)).Changed() {
				screen := -1
				for i, o := range opts[1:] {
					if o == choice {
						screen = i
						break
					}
				}
				d.selectScreen(screen)
				d.wantFocus = true
				a.redraw()
			}
		}
		ui.Spacer()
		label := locales.DesktopFullScreen()
		if a.fullScreen.on {
			label = locales.DesktopExitFullScreen()
		}
		// TODO(mygo 1.0): this handler changes d.wantFocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(label).OnClick(func() {
			defer touch()

			a.setFullScreen(!a.fullScreen.on)
			d.wantFocus = true
			a.redraw()
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if live && ui.Button(locales.DesktopCtrlAltDel()).Clicked() {
			a.desktopKeys(d, "ctrl-alt-del")
			d.wantFocus = true
		}
		fit := ui.Button(locales.DesktopFit()).Disabled(!live)
		actual := ui.Button(locales.DesktopActual()).Disabled(!live)
		if d.fit {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			fit.Background(theme.Accent)
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			actual.Background(theme.Accent)
		}
		// TODO(mygo 1.0): this handler changes d.fit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		fit.OnClick(func() {
			defer touch()

			d.fit = true
			d.wantFocus = true
			a.redraw()
		})
		actual.OnClick(func() {
			defer touch()

			d.fit = false
			d.wantFocus = true
			a.redraw()
		})
	})
}

// desktopInput passes one event to the desktop, and tells whether it
// took it: keys the window's shortcuts do not need go to the desktop,
// as they do to a terminal.
func (a *App) desktopInput(s *Session, d *desktopState, box ui.Rect, cover bool, ev ui.InputEvent) bool {
	if !d.connected() || s.status != statusConnected {
		return false
	}
	view := d.viewRect()
	if view.Empty() {
		view = image.Rect(0, 0, d.w, d.h)
	}
	vw, vh := view.Dx(), view.Dy()
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	switch ev.Kind {
	case ui.InputKeyDown:
		a.desktopKeyDown(d, ev)
		return true
	case ui.InputKeyUp:
		a.desktopKeyUp(d, ev)
		return true
	case ui.InputText:
		a.desktopText(d, ev.Text)
		return true
	case ui.InputCompose:
		return true
	case ui.InputPointerDown, ui.InputPointerUp:
		x, y, inside := desktopPointMode(box, vw, vh, d.fit, cover, ev.X, ev.Y)
		if inside {
			x, y = x+view.Min.X, y+view.Min.Y
			d.lastX, d.lastY = x, y
		} else {
			if ev.Kind == ui.InputPointerDown {
				return false // the letterbox is no part of the desktop
			}
			x, y = d.lastX, d.lastY
		}
		a.desktopButton(d, ev, x, y)
		return true
	case ui.InputPointerMove:
		x, y, inside := desktopPointMode(box, vw, vh, d.fit, cover, ev.X, ev.Y)
		if !inside {
			return false
		}
		x, y = x+view.Min.X, y+view.Min.Y
		d.lastX, d.lastY = x, y
		a.desktopMove(d, x, y)
		return true
	case ui.InputScroll:
		a.desktopScroll(d, ev)
		return true
	}
	return false
}

// desktopPoint maps a point of the view to the desktop's pixels,
// through the part of the view the screen fills.
func desktopPoint(b ui.Rect, fw, fh int, fit bool, x, y float32) (dx, dy int, inside bool) {
	return desktopPointMode(b, fw, fh, fit, false, x, y)
}

// desktopPointMode maps a pointer in the view to the desktop. cover
// scales the desktop to fill the view, cropping its edges: what full
// screen does with a screen of another shape.
func desktopPointMode(b ui.Rect, fw, fh int, fit, cover bool, x, y float32) (dx, dy int, inside bool) {
	r := desktopRectMode(b.W, b.H, fw, fh, fit, cover)
	if r.W <= 0 || r.H <= 0 {
		return 0, 0, false
	}
	if x < r.X || y < r.Y || x >= r.X+r.W || y >= r.Y+r.H {
		return 0, 0, false
	}
	if fit || cover {
		return int((x - r.X) * float32(fw) / r.W), int((y - r.Y) * float32(fh) / r.H), true
	}
	// 1:1, the screen is at its own size, centered, its sides cropped by
	// a view smaller than it.
	return int(x-r.X) + (fw-int(r.W))/2, int(y-r.Y) + (fh-int(r.H))/2, true
}

// desktopRect is where the screen shows in a view of boxW×boxH, in the
// view's own coordinates.
func desktopRect(boxW, boxH float32, fw, fh int, fit bool) ui.Rect {
	return desktopRectMode(boxW, boxH, fw, fh, fit, false)
}

func desktopRectMode(boxW, boxH float32, fw, fh int, fit, cover bool) ui.Rect {
	if fw <= 0 || fh <= 0 || boxW <= 0 || boxH <= 0 {
		return ui.Rect{}
	}
	w, h := float32(fw), float32(fh)
	switch {
	case cover:
		k := max(boxW/w, boxH/h)
		w, h = w*k, h*k
	case fit:
		k := min(boxW/w, boxH/h)
		w, h = w*k, h*k
	default:
		w, h = min(w, boxW), min(h, boxH)
	}
	return ui.Rect{X: (boxW - w) / 2, Y: (boxH - h) / 2, W: w, H: h}
}

// desktopKeyDown sends the key as a keyboard's, or as text the screen
// types: the view's text event carries the character, and a key that has
// one is not sent twice.
func (a *App) desktopKeyDown(d *desktopState, ev ui.InputEvent) {
	k, ok := desktopKeyOf(ev.Code)
	if !ok {
		return
	}
	if k.lock {
		if !ev.Repeat {
			a.desktopKeyTap(d, k)
		}
		return
	}
	// A key that types a character still goes as its scancode, held down:
	// the server repeats it while the key is down, as the local keyboard
	// does. Text events are then only for characters no key of this
	// keyboard names, such as an input method's.
	if k.text != 0 && ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 {
		d.textKey = ev.Code
	}
	a.desktopKeySend(d, ev.Code, k, true)
}

// desktopKeyUp releases the key, when its press went to the desktop.
func (a *App) desktopKeyUp(d *desktopState, ev ui.InputEvent) {
	if k, ok := d.sent[ev.Code]; ok {
		a.desktopKeySend(d, ev.Code, k, false)
		delete(d.sent, ev.Code)
	}
	if d.textKey == ev.Code {
		d.textKey = 0
	}
}

// desktopKeySend sends a press or release of k, through the connection.
func (a *App) desktopKeySend(d *desktopState, code ui.KeyCode, k desktopKey, down bool) {
	rc, vc := d.rdp, d.vnc
	if down {
		d.sent[code] = k
	}
	d.ask(func() {
		switch {
		case vc != nil:
			if k.sym != 0 {
				vc.Key(k.sym, down)
			}
		case rc != nil:
			if k.sc != 0 {
				rc.KeyExtended(k.sc, desktopKeyExtended(code), down)
			}
		}
	})
}

// desktopKeyTap sends a key's press and release at once, as a lock key
// toggles.
func (a *App) desktopKeyTap(d *desktopState, k desktopKey) {
	rc, vc := d.rdp, d.vnc
	d.ask(func() {
		switch {
		case vc != nil:
			if k.sym != 0 {
				vc.Key(k.sym, true)
				vc.Key(k.sym, false)
			}
		case rc != nil:
			if k.sc != 0 {
				rc.Key(k.sc, true)
				rc.Key(k.sc, false)
			}
		}
	})
}

// desktopText types what the keyboard typed here, whatever the remote
// layout is.
func (a *App) desktopText(d *desktopState, text string) {
	if text == "" || d.textKey != 0 {
		return
	}
	rc, vc := d.rdp, d.vnc
	d.ask(func() {
		for _, r := range text {
			if r < 0x20 {
				continue // Enter, Tab and the rest are keys of their own
			}
			switch {
			case rc != nil:
				rc.Text(r)
			case vc != nil:
				if sym, ok := vnc.Keysym(r); ok {
					vc.Key(sym, true)
					vc.Key(sym, false)
				}
			}
		}
	})
}

// desktopKeys sends the keys of the toolbar's shortcuts, as "ctrl-alt-del".
func (a *App) desktopKeys(d *desktopState, name string) {
	rc, vc := d.rdp, d.vnc
	d.ask(func() {
		switch {
		case rc != nil:
			if name == "ctrl-alt-del" {
				rc.Key(0x1d, true)
				rc.Key(0x38, true)
				rc.KeyExtended(0x53, true, true)
				rc.KeyExtended(0x53, true, false)
				rc.Key(0x38, false)
				rc.Key(0x1d, false)
			}
		case vc != nil:
			if name == "ctrl-alt-del" {
				vc.Key(vnc.KeyControlL, true)
				vc.Key(vnc.KeyAltL, true)
				vc.Key(vnc.KeyDelete, true)
				vc.Key(vnc.KeyDelete, false)
				vc.Key(vnc.KeyAltL, false)
				vc.Key(vnc.KeyControlL, false)
			}
		}
	})
}

// desktopButton presses or releases a pointer button, the moved pointer
// with it as a desktop needs it.
func (a *App) desktopButton(d *desktopState, ev ui.InputEvent, x, y int) {
	down := ev.Kind == ui.InputPointerDown
	rc, vc := d.rdp, d.vnc
	switch {
	case vc != nil:
		bit := uint8(0)
		switch ev.Button {
		case 0:
			bit = 1
		case 1:
			bit = 4
		case 2:
			bit = 2
		}
		if down {
			d.buttons |= bit
		} else {
			d.buttons &^= bit
		}
		mask := d.buttons
		d.ask(func() { vc.Pointer(mask, x, y) })
	case rc != nil:
		flag := uint16(0)
		switch ev.Button {
		case 0:
			flag = rdp.Left
		case 1:
			flag = rdp.Right
		case 2:
			flag = rdp.Middle
		}
		if down {
			d.rdpFlags |= rdp.Down | flag
			d.ask(func() { rc.Mouse(x, y, rdp.Down|flag) })
		} else {
			// A button's flag without Down is its release; the moves after
			// it carry no flag for it.
			d.rdpFlags &^= rdp.Down | flag
			d.ask(func() { rc.Mouse(x, y, flag) })
		}
	}
}

// desktopMove moves the pointer over the desktop.
func (a *App) desktopMove(d *desktopState, x, y int) {
	rc, vc := d.rdp, d.vnc
	switch {
	case vc != nil:
		mask := d.buttons
		d.ask(func() { vc.Pointer(mask, x, y) })
	case rc != nil:
		flags := d.rdpFlags
		d.ask(func() { rc.Mouse(x, y, flags|rdp.Move) })
	}
}

// desktopScroll scrolls at the pointer: a notch of the wheel for each
// few DIPs a touchpad or the wheel scrolled.
func (a *App) desktopScroll(d *desktopState, ev ui.InputEvent) {
	d.wheelY += ev.DY
	d.wheelX += ev.DX
	dy := int(math.Round(float64(d.wheelY) / 40))
	dx := int(math.Round(float64(d.wheelX) / 40))
	if dy == 0 && dx == 0 {
		return
	}
	d.wheelY -= float32(dy) * 40
	d.wheelX -= float32(dx) * 40
	x, y := d.lastX, d.lastY
	rc, vc := d.rdp, d.vnc
	switch {
	case rc != nil:
		d.ask(func() {
			if dy != 0 {
				rc.Wheel(x, y, -dy, false)
			}
			if dx != 0 {
				rc.Wheel(x, y, -dx, true)
			}
		})
	case vc != nil:
		d.ask(func() {
			for range abs(dy) {
				bit := uint8(16) // the wheel down
				if dy < 0 {
					bit = 8 // the wheel up
				}
				vc.Pointer(d.buttons|bit, x, y)
				vc.Pointer(d.buttons, x, y)
			}
			for range abs(dx) {
				bit := uint8(64) // the wheel right
				if dx < 0 {
					bit = 32 // the wheel left
				}
				vc.Pointer(d.buttons|bit, x, y)
				vc.Pointer(d.buttons, x, y)
			}
		})
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
