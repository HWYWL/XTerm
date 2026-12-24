package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/redis"
	"finallyshell/locales"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
)

// The panes' limits: a divider's drag leaves each pane at least this
// many DIPs, so that none can be dragged away.
var (
	paneLimitsRight = splitLimits{first: 120, second: 120, percent: true}
	paneLimitsDown  = splitLimits{first: 60, second: 60, vertical: true, percent: true}
)

// paneDim is the veil over the panes without the focus, while a session
// shows several.
var paneDim = style.RGBA(0, 0, 0, 0.22)

// paneBorder is how wide the focused pane's border is.
const paneBorder = 2

// panePadTop and panePadLeft are the room a pane's box keeps around its
// terminal, for its border and its rounded corners; the terminal starts
// there in the box's coordinates.
const (
	panePadTop  = 4
	panePadLeft = 6
)

// connectionProbeTimeout is how long a pane whose shell ended waits to
// hear that the connection lives, before it takes the connection for
// lost; tests shorten it.
var connectionProbeTimeout = 10 * time.Second

// canSplit tells whether s's focused pane can split: a session whose
// shell runs.
func canSplit(s *Session) bool {
	return s != nil && !s.isNewTab() && !s.isPanelTab() && s.status == statusConnected && s.term() != nil
}

// splitPane opens a new pane beside s's focused pane, as dir says, and
// focuses it: another shell on the session's connection, with the
// settings of the first, or another run of a local terminal's program.
// The pane comes once the shell is there; a shell the server refuses, as
// past its MaxSessions, adds nothing, and a toast says why.
func (a *App) splitPane(s *Session, dir splitDir) {
	if !canSplit(s) {
		return
	}
	at, p := s.pane(), newPane()
	if s.isLocal() {
		term, err := a.openLocalPane(s, p)
		a.paneOpened(s, at, p, dir, nil, shellSpec{}, term, err)
		return
	}
	if s.isRedis() {
		// Each pane has a connection of its own, as the protocol has no
		// channels to share.
		opts, spec := s.redisOpts, a.shellSpec(s.Host)
		ctx := s.ctx
		go func() {
			client, err := redis.Dial(ctx, opts)
			if err != nil {
				a.post(func() { a.notify(describeError(err)) })
				return
			}
			term, cli, err := a.redisTerminal(s, p, client, spec.topts, opts.DB)
			a.post(func() {
				if err == nil {
					p.redis = cli
				}
				a.paneOpened(s, at, p, dir, nil, spec, term, err)
			})
		}()
		return
	}
	if s.isDirect() {
		// Each pane has a connection of its own: a port, a server's
		// socket or a device's shell has no channels to share.
		spec := a.shellSpec(s.Host)
		console := s.rawConsole()
		ctx := s.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		go func() {
			conn, err := a.dialDirect(ctx, s)
			if err != nil {
				a.post(func() { a.notify(describeError(err)) })
				return
			}
			term, err := a.openDirectTerminal(s, p, conn, console, spec.topts)
			if err != nil {
				conn.Close()
			}
			a.post(func() { a.paneOpened(s, at, p, dir, s.client, spec, term, err) })
		}()
		return
	}
	client, spec := s.client, a.shellSpec(s.Host)
	go func() {
		term, err := a.openPaneShell(s, p, client, spec)
		a.post(func() { a.paneOpened(s, at, p, dir, client, spec, term, err) })
	}()
}

// paneOpened puts p beside at, as splitPane asked, now that its shell on
// client opened (term) or failed (err). A session that closed or
// reconnected meanwhile does not take it.
func (a *App) paneOpened(s *Session, at, p *pane, dir splitDir, client *ssh.Client, spec shellSpec, term *terminal.Terminal, err error) {
	if err != nil {
		a.notify(paneError(err))
		return
	}
	if !slices.Contains(a.sessions, s) || s.status != statusConnected || s.client != client || s.pane() == nil {
		term.Close()
		return
	}
	if !s.panes.has(at) { // closed meanwhile
		at = s.pane()
	}
	s.panes.insert(at, p, dir, false)
	p.term = term
	s.panes.focus, s.panes.zoomed, s.panes.refocus = p, false, true
	s.panes.opened(p)
	if !s.isLocal() {
		a.startPane(s, p, spec)
	}
}

// paneError says why a new pane did not open: the server refused another
// shell, or what else went wrong.
func paneError(err error) string {
	var refused *ssh.OpenChannelError
	if errors.As(err, &refused) && refused.Reason == ssh.Prohibited {
		return locales.ErrPaneRefused()
	}
	return describeError(err)
}

// startPane follows the folder and the foreground program of p's shell,
// which just opened on s's connection, as long as both last.
func (a *App) startPane(s *Session, p *pane, spec shellSpec) {
	if s.isRedis() || s.isDirect() { // no shell to follow
		a.updateTerminal(p.term, spec.topts)
		return
	}
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := context.WithCancel(parent)
	p.stop = stop
	a.startShellDir(ctx, s, p, s.client, p.term, spec.exec)
	a.updateTerminal(p.term, spec.topts)
}

// stopFollower stops what reads p's shell, the follower of its folder and
// foreground program, leaving its terminal as it is.
func (p *pane) stopFollower() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
}

// end ends p's shell and its follower, and closes its terminal, keeping
// its place in the tree. The screen the terminal kept for the one of the
// next connection stays (pane.keep).
func (p *pane) end() {
	p.stopFollower()
	p.closeWire()
	if p.term != nil {
		p.term.Close()
		p.term = nil
	}
	p.redis = nil
}

// paneExited takes the end of the shell of p, one of s's panes. While
// the session has other panes, a shell that exited closes its pane;
// one that ended as the connection dropped takes the session down with
// the others, which keep their places for Reconnect: a request on the
// connection tells the two apart. The last pane's end is the session's,
// as with a single terminal.
func (a *App) paneExited(s *Session, p *pane) {
	t := p.term
	if t == nil || !s.panes.has(p) || !slices.Contains(a.sessions, s) || s.status != statusConnected {
		return // ended by the app, or the session is down already
	}
	select {
	case <-t.Done():
	default:
		return // a terminal opened since, in its place
	}
	switch {
	case s.isRedis() && s.split():
		a.closePane(s, p)
	case s.isRedis():
		// The command line says whether it left or the server dropped
		// it: `quit` ends the tab, a lost connection keeps it.
		if p.redis != nil && p.redis.quitFlag.Load() {
			s.status, s.err = statusClosed, errShellExited
			p.sayEnd(locales.StatusExited())
		} else {
			a.connectionLost(s)
		}
	case s.isLocal() && s.split():
		a.closePane(s, p)
	case s.isLocal():
		s.status, s.err = statusClosed, errShellExited
		p.sayEnd(locales.StatusExited())
	case s.cancel == nil: // the user disconnected
	case !s.split():
		a.connectionLost(s)
	default:
		client := s.client
		go func() {
			alive := connectionAlive(client)
			a.post(func() {
				if s.client != client || s.status != statusConnected {
					return
				}
				switch {
				case !alive:
					a.connectionLost(s)
				case p.term == t && s.split():
					a.closePane(s, p)
				case p.term == t:
					a.connectionLost(s)
				}
			})
		}()
	}
}

// connectionLost marks s lost: its connection dropped.
func (a *App) connectionLost(s *Session) {
	s.status, s.err = statusClosed, errConnectionLost
	// The panes of a serial or Telnet session each hold a connection of
	// their own: the one that dropped took its tab down, so the others are
	// closed with it rather than left open.
	if s.isDirect() {
		s.disconnect()
	}
	for _, p := range s.panes.panes() {
		p.sayEnd(locales.ConnectionLost())
	}
	a.stopRecording(s, locales.RecordSessionEnded())
	s.stopTunnels()
}

// connectionAlive asks the server for an answer on client's connection:
// any answer, even a refusal, tells that it lives. It blocks.
func connectionAlive(client *ssh.Client) bool {
	if client == nil {
		return false
	}
	answered := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		answered <- err
	}()
	select {
	case err := <-answered:
		return err == nil
	case <-time.After(connectionProbeTimeout):
		return false
	}
}

// closePane closes p, one of s's panes, ending its shell: the pane
// beside it takes its room, and the focus when p had it. The last pane
// stays: closing it is closing the session.
func (a *App) closePane(s *Session, p *pane) {
	if !s.split() || !s.panes.has(p) {
		return
	}
	focused := p == s.pane()
	s.panes.remove(p)
	s.panes.renumber()
	p.end()
	if focused {
		s.panes.refocus = true
		a.followShellDir(s)
	}
}

// closeCurrent is the Close tab key: it closes the focused pane of the
// session shown while it has several, as Ghostty does, and the session
// with its last.
func (a *App) closeCurrent() {
	s := a.current()
	switch {
	case s == nil:
	case s.split() && !s.isPanelTab():
		a.closePane(s, s.pane())
	default:
		a.closeSession(s)
	}
}

// focusPane gives p the focus among s's panes; the file panel goes to
// its shell's folder, as it follows the focused pane's. keyboard gives
// its terminal the keyboard too, which a click gives it by itself.
func (a *App) focusPane(s *Session, p *pane, keyboard bool) {
	if p == nil || p == s.pane() || !s.panes.has(p) {
		return
	}
	s.panes.focus = p
	s.panes.refocus = s.panes.refocus || keyboard
	a.followShellDir(s)
}

// movePaneFocus moves the focus of s's panes to the one next to it in
// direction d, out of zoom.
func (a *App) movePaneFocus(s *Session, d paneDir) {
	if s == nil || !s.split() {
		return
	}
	if q := s.panes.neighbor(s.pane(), d); q != nil {
		s.panes.zoomed = false
		a.focusPane(s, q, true)
	}
}

// toggleZoom shows s's focused pane alone, filling the terminal area, or
// all its panes again.
func (a *App) toggleZoom(s *Session) {
	if s == nil || !s.split() {
		return
	}
	s.panes.zoomed = !s.panes.zoomed
	s.panes.refocus = true
}

// notify shows msg in a toast as the window builds its next frame: for
// what goroutines report, which have no frame to show it in.
func (a *App) notify(msg string) {
	a.notices = append(a.notices, msg)
	a.redraw()
}

// showNotices shows the toasts notify asked for.
func (a *App) showNotices() {
	c := ui.Current()
	for _, msg := range a.notices {
		c.Toast(msg)
	}
	a.notices = nil
}

// paneArea shows s's panes: its terminal alone while it has one, or
// while one is zoomed; else the tree of its splits.
func (a *App) paneArea(s *Session) {
	c := ui.Current()
	t := &s.panes
	if a.moving != nil && (!t.has(a.moving) || !s.split() || t.zoomed) {
		a.moving = nil // closed, or another session shows, while it dragged
	}
	if !s.split() || t.zoomed {
		// Rounded as the pane of glass around it, so that the terminal's
		// ground and its image keep inside the card's corners.
		a.terminalBackdrop(cardRadius).Style(style.Grow(1), style.Padding(4, 0, 0, 6)).Children(func() {
			a.paneTerminal(s, t.focus)
		})
		return
	}
	// The dividers in the terminal's colors, a faint line between the
	// panes rather than the window's border color across a dark terminal.
	th := *c.Theme()
	th.Border = a.termColors().Foreground.Alpha(0.16)
	// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep th in a *ui.Signal and pass it
	ui.Themed(&th).Key("panes").Style(style.Grow(1), style.Background(style.Transparent)).Children(func() {
		a.paneNode(s, t.root)
	})
}

// paneNode shows n of s's pane tree: a pane, or a split of its two
// children whose divider drags, and equalizes them on a double click.
func (a *App) paneNode(s *Session, n *paneNode) {
	if n.pane != nil {
		a.paneBox(s, n.pane)
		return
	}
	first := func() { a.paneNode(s, n.first) }
	second := func() { a.paneNode(s, n.second) }
	var split *ui.SplitElement
	limits := paneLimitsRight
	if n.dir == splitRight {
		split = splitPanes(&n.pct, false, true, first, second).Reset(50)
	} else {
		split = splitPanes(&n.pct, true, true, first, second).Reset(50)
		limits = paneLimitsDown
	}
	split.Limits(ui.SplitLimits{FirstMin: limits.first, SecondMin: limits.second})
	clampSplit(split.Style(style.Width(style.Fill), style.Height(style.Fill)).Key(n.id), &n.pct, limits)
}

// paneViewState is the pointer and drag state of a pane that its view
// reads from frame to frame.
type paneViewState struct {
	x, y      float32
	hover     bool
	w         float32 // the box's width, as last seen
	strip     bool    // whether the pointer was in the grip's strip
	box       ui.Element
	dragOver  *pane
	dragX     float32
	dragY     float32
	hasDragAt bool
	held      bool
	dragging  bool
}

// panePointer notes the pointer at (x, y) in the pane's box, making the
// view again only as it enters or leaves the strip that shows the grip.
func panePointer(st *paneViewState, x, y float32) {
	st.x, st.y, st.hover = x, y, true
	if st.box.Valid() {
		if w := st.box.Bounds().W; w > 0 {
			st.w = w
		}
	}
	in := st.w > 0 && y < gripStripH && abs32(x-st.w/2) < gripStripW/2
	if in != st.strip {
		st.strip = in
		touch()
	}
}

var paneViewStates = map[*pane]*paneViewState{}

func paneViewOf(p *pane) *paneViewState {
	st := paneViewStates[p]
	if st == nil {
		st = &paneViewState{}
		paneViewStates[p] = st
	}
	return st
}

// paneBox is p, one of the panes s shows side by side: the focused one
// with a border in the accent color, the others under a veil. Both are
// painted over the terminal and take no input: a press anywhere in the
// pane reaches the terminal, selection and mouse reports included, and
// focuses the pane on its way. Its grip, at the middle of its top edge,
// shows while the pointer is near it, and drags the pane onto another,
// which shows the four sides it can go to.
func (a *App) paneBox(s *Session, p *pane) {
	focused := p == s.panes.focus
	box := a.terminalBackdrop(cardRadius).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(4, paneBorder, paneBorder, 6))
	box.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown {
			defer touch()
			a.focusPane(s, p, false)
		}
	})
	st := paneViewOf(p)
	st.box = box
	box.OnPointerMove(func(x, y float32) {
		panePointer(st, x, y)
	})
	box.OnHover(func(in bool) {
		defer touch()
		st.hover = in
	})
	box.OnDragOver(func(d paneDrag, in bool) {
		if in {
			if d.s == s && d.p != p && s.panes.has(d.p) {
				st.dragOver = d.p
			}
		} else if st.dragOver == d.p {
			st.dragOver = nil
		}
	})
	box.OnDragMove(func(d paneDrag, at ui.Point) {
		if d.s == s && d.p != p && s.panes.has(d.p) {
			lx, ly, _ := box.WindowToLocal(at.X, at.Y)
			st.dragX, st.dragY = lx, ly
			st.hasDragAt = true
		}
	})
	box.OnDrop(func(d paneDrag, at ui.Point) {
		defer touch()
		st.dragOver, st.hasDragAt = nil, false
		if src := paneViewStates[d.p]; src != nil {
			src.dragging, src.held, src.hasDragAt = false, false, false
		}
		if a.moving == d.p {
			a.moving, a.movingLine = nil, ""
		}
		if d.s != s {
			return
		}
		bounds := box.Bounds()
		lx, ly, _ := box.WindowToLocal(at.X, at.Y)
		a.movePane(s, d.p, p, dropSide(lx, ly, bounds.W, bounds.H))
	})
	// Where the pointer is over the pane, which the terminal inside takes
	// the input of: for the grip's strip, and the side a pane dragged
	// over it goes to.
	px, py, hover := st.x, st.y, st.hover
	if st.hasDragAt {
		px, py = st.dragX, st.dragY
	}
	over := st.dragOver
	if over != nil && (over == p || !s.panes.has(over)) {
		over = nil
		st.dragOver = nil
	}
	moving := false // p is dragged, which its grip tells below
	accent, bg, fg := theme.Accent, a.termColors().Background, a.termColors().Foreground
	box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		side := dropSide(px, py, r.W, r.H)
		moves := over != nil && !s.panes.stays(over, p, side)
		switch {
		case moving:
			pt.Fill(r, paneMovingDim, cardRadius)
		case !focused:
			pt.Fill(r, paneDim, cardRadius)
		default:
			// Rounded as the pane's ground, so that its corners are not
			// squared off by the ring of the pane in use.
			h := float32(paneBorder) / 2
			pt.Border(ui.Rect{X: r.X + h, Y: r.Y + h, W: r.W - paneBorder, H: r.H - paneBorder}, accent, paneBorder, max(0, cardRadius-h))
		}
		if over != nil {
			card := ui.Rect{X: r.X + px - paneCardHotspot, Y: r.Y + py - paneCardHotspot, W: paneCardW + 2*paneCardHotspot, H: 72}
			drawDropZones(pt, r, side, moves, card, accent, bg, fg)
		}
	})
	strip := hover && st.w > 0 && py < gripStripH && abs32(px-st.w/2) < gripStripW/2
	show := strip && over == nil && a.moving == nil && !p.find.open
	box.Children(func() {
		a.paneTerminal(s, p)
		moving = a.paneGrip(s, p, show)
	})
}

// paneMovingDim is the veil over the pane its grip drags, darker than
// paneDim.
var paneMovingDim = style.RGBA(0, 0, 0, 0.45)

// The strip at the middle of a pane's top edge that shows its grip while
// the pointer is in it, and the grip, in DIPs: the grip alone takes the
// pointer, so that the terminal takes it in the rest of the strip, as a
// full-screen program's mouse reports.
const (
	gripStripW, gripStripH = 160, 24
	gripW, gripH           = 40, 10
)

// paneCardW is how wide the copy of a dragged pane is (paneCard), and
// paneCardHotspot about how far its corner is from the pointer, which
// pressed the grip.
const paneCardW, paneCardHotspot = 260, 24

// paneDrag is a pane dragged by its grip onto another of its session's.
type paneDrag struct {
	s *Session
	p *pane
}

// paneGrip is the grip of p, one of s's panes, while show says or it
// is pressed (App.moving): a pill a press drags p by, which follows the pointer as a
// card of p (paneCard) until it is dropped on another pane (paneBox),
// or Esc gives it up. It reports whether it drags p.
func (a *App) paneGrip(s *Session, p *pane, show bool) bool {
	if !show && a.moving != p {
		return false
	}
	st := paneViewOf(p)
	syncMoving := func() {
		switch {
		case (st.held || st.dragging) && a.moving != p:
			a.moving, a.movingLine = p, ""
			if p.term != nil {
				a.movingLine = lastLine(p.term.Text())
			}
		case !st.held && !st.dragging && a.moving == p:
			a.moving, a.movingLine = nil, ""
		}
	}
	syncMoving()
	dragging := st.dragging
	ui.Row().Key("grip").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Justify(style.Center)).PassThrough(true).Children(func() {
		g := ui.Box().Drag(paneDrag{s, p}).KeepFocus().Label(locales.PaneGrip())
		// The grip stays while it is pressed, after Esc too: the press
		// ends with the element, and the drag with the press.
		// These run while the grip is pressed or dragged: the view is
		// not rebuilt here, as that would take the drag's source away.
		g.OnPress(func(down bool) {
			st.held = down
			syncMoving()
		})
		g.OnDragging(func(on bool) {
			st.dragging = on
			syncMoving()
		})
		if dragging {
			// Only its copy shows, under the pointer.
			g.Style(ui.LiveOpacity(float32(0)), style.Cursor(style.CursorGrabbing)).Children(func() { a.paneCard(s, p) })
			return
		}
		bg := theme.Accent.Alpha(0.6)
		g.Style(style.Width(gripW), style.Height(gripH), style.Cursor(style.CursorGrab), style.Background(bg), style.Hover(style.Background(theme.Accent))).Tooltip(locales.PaneGrip()).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(r, bg, r.H/2)
			// Two rows of three dots.
			dot := style.RGBA(255, 255, 255, 0.9)
			for i := range 3 {
				for j := range 2 {
					x := r.X + r.W/2 + float32(i-1)*4
					y := r.Y + r.H/2 + float32(j)*4 - 2
					pt.Fill(ui.Rect{X: x - 1, Y: y - 1, W: 2, H: 2}, dot, 1)
				}
			}
		})
	})
	return dragging
}

// paneCard is the copy of p, one of s's panes, that follows the pointer
// while p is dragged: its number among the panes, the title its program
// set or the session's name, and the last line on its screen.
func (a *App) paneCard(s *Session, p *pane) {
	colors := a.termColors()
	title := s.label()
	if p.term != nil {
		if t := p.term.Title(); t != "" {
			title = t
		}
	}
	n := slices.Index(s.panes.panes(), p) + 1
	// TODO(mygo 1.0): .Background(colors.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(paneCardW), style.Gap(4), style.Padding(8, 12), style.Radius(6), style.Background(colors.Background), style.BorderWidth(2), style.BorderColor(theme.Accent), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: style.RGBA(0, 0, 0, 0.35)})).Children(func() {
		// TODO(mygo 1.0): .TextColor(colors.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(paneNumber(n)+"  "+title).Style(style.FontSize(13), style.TextColor(colors.Foreground), style.SingleLine(true), style.Ellipsis("…"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.movingLine != "" {
			// TODO(mygo 1.0): .TextColor(colors.Foreground.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.movingLine).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(colors.Foreground.Alpha(0.8)), style.SingleLine(true), style.Ellipsis("…"))
		}
	})
}

// paneNumber is n as a circled digit, ① to ⑳, or the number past them.
func paneNumber(n int) string {
	if n >= 1 && n <= 20 {
		return string(rune('①' + n - 1))
	}
	return strconv.Itoa(n)
}

// lastLine is the last line of text with more than spaces, without the
// spaces at its end.
func lastLine(text string) string {
	for text != "" {
		i := strings.LastIndexByte(text, '\n')
		line := strings.TrimRight(text[i+1:], " \t\r")
		if strings.TrimSpace(line) != "" {
			return line
		}
		if i < 0 {
			break
		}
		text = text[:i]
	}
	return ""
}

// dropSide is the side of a pane w by h DIPs that (x, y) in it is
// nearest to: the pane split by its diagonals, so that every point picks
// one side.
func dropSide(x, y, w, h float32) paneDir {
	if w <= 0 || h <= 0 {
		return paneRight
	}
	u, v := x/w, y/h
	switch m := min(u, 1-u, v, 1-v); m {
	case u:
		return paneLeft
	case 1 - u:
		return paneRight
	case v:
		return paneUp
	}
	return paneDown
}

// drawDropZones paints the four sides of r, a pane's box, that a pane
// dragged over it can go to, over its terminal, muted: side, the one
// under the pointer, lit up with what dropping does, unless it would
// change nothing (moves false); the others outlined, with their names.
// The names keep out of card, where the dragged pane's copy is.
func drawDropZones(pt *ui.Painter, r ui.Rect, side paneDir, moves bool, card ui.Rect, accent, bg, fg style.Color) {
	const gap = 8
	in := ui.Rect{X: r.X + gap, Y: r.Y + gap, W: r.W - 2*gap, H: r.H - 2*gap}
	sw, th := in.W*0.22, in.H*0.22
	mid := ui.Rect{X: in.X + sw + gap, W: in.W - 2*sw - 2*gap, H: th}
	zones := [...]ui.Rect{
		paneLeft:  {X: in.X, Y: in.Y, W: sw, H: in.H},
		paneRight: {X: in.X + in.W - sw, Y: in.Y, W: sw, H: in.H},
		paneUp:    {X: mid.X, Y: in.Y, W: mid.W, H: th},
		paneDown:  {X: mid.X, Y: in.Y + in.H - th, W: mid.W, H: th},
	}
	names := [...]func() string{paneLeft: locales.DropZoneLeft, paneRight: locales.DropZoneRight, paneUp: locales.DropZoneUp, paneDown: locales.DropZoneDown}
	drops := [...]func() string{paneLeft: locales.DropOnLeft, paneRight: locales.DropOnRight, paneUp: locales.DropOnUp, paneDown: locales.DropOnDown}
	pt.Fill(r, bg.Alpha(0.8), 0)
	pt.Fill(r, accent.Alpha(0.06), 0)
	for d, z := range zones {
		if z.W <= 0 || z.H <= 0 {
			continue
		}
		label, color := names[d](), fg.Alpha(0.75)
		if paneDir(d) == side && moves {
			pt.Fill(z, accent.Alpha(0.7), 6)
			pt.Border(z, accent, 2, 6)
			label, color = drops[d](), style.RGB(255, 255, 255)
		} else {
			pt.Fill(z, accent.Alpha(0.12), 6)
			pt.StrokeDashed(z, accent.Alpha(0.9), 6, 1.5)
		}
		span := ui.Span{Text: label, Style: style.Of(style.FontSize(13), style.TextColor(color))}
		layout := ui.ShapeRichText([]ui.Span{span}, style.Attr{}, z.W-12)
		at := labelSpot(z, layout.Width, layout.Height, card)
		pt.RichText(at.X, at.Y, z.W-12, span)
	}
}

// labelSpot is where a label w by h goes in zone z: its middle, else a
// quarter of the way from an end, the first spot clear of card.
func labelSpot(z ui.Rect, w, h float32, card ui.Rect) ui.Rect {
	place := func(fx, fy float32) ui.Rect {
		return ui.Rect{X: z.X + z.W*fx - w/2, Y: z.Y + z.H*fy - h/2, W: w, H: h}
	}
	spots := []ui.Rect{place(0.5, 0.5)}
	if z.H > z.W {
		spots = append(spots, place(0.5, 0.2), place(0.5, 0.8))
	} else {
		spots = append(spots, place(0.2, 0.5), place(0.8, 0.5))
	}
	for _, s := range spots {
		if s.X+s.W <= card.X || card.X+card.W <= s.X || s.Y+s.H <= card.Y || card.Y+card.H <= s.Y {
			return s
		}
	}
	return spots[0]
}

// movePane moves p, one of s's panes, to side d of at, another, as
// dropping its grip there does: p takes the focus, and the file panel
// goes to its shell's folder.
func (a *App) movePane(s *Session, p, at *pane, d paneDir) {
	if s.split() && s.panes.move(p, at, d) {
		a.followShellDir(s)
	}
}

// swapPane trades the place of s's focused pane with the pane next to it
// in direction d, as the Move pane keys do.
func (a *App) swapPane(s *Session, d paneDir) {
	if s != nil && s.split() {
		s.panes.swap(s.pane(), d)
	}
}

// paneTerminal is the terminal of p, one of s's panes, with its find
// bar; the focused one's takes the keyboard as the panes or the command
// bar ask. A terminal of a session that is not connected takes no keys,
// so its cursor does not blink: the connection is gone, not the output.
func effectIntensity(n int) float32 {
	if n <= 0 {
		return 0.5
	}
	return float32(n) / 100
}

func (a *App) paneTerminal(s *Session, p *pane) {
	if p == nil || p.term == nil {
		return
	}
	view := terminal.View(p.term).Style(style.Width(style.Fill), style.Height(style.Fill))
	// The pane's box learns where the pointer is over the terminal, for
	// its grip: a terminal takes the pointer's moves itself, so the box
	// around it would never hear them.
	chainPointerMove(view, func(x, y float32) {
		panePointer(paneViewOf(p), x+panePadLeft, y+panePadTop)
	})
	// The terminal receives keys before the window's shortcuts; its view
	// takes them first, so the app's shortcuts still run while it has the
	// keyboard.
	view.OnKey(func(ev ui.KeyEvent) bool { return a.terminalShortcut(ev.Mods, ev.Key) })
	if fx := terminalEffect(a.settings.TermCRT, a.settings.TermGlow, effectIntensity(a.settings.TermEffectIntensity)); fx != nil {
		view = view.Effect(fx)
	}
	focused := p == s.panes.focus && s.status == statusConnected
	if focused {
		autoFocusOnce(view)
		if s.panes.refocus {
			s.panes.refocus = false
			// Another control had the keyboard, as the menu that asked
			// for the split: give it back to the terminal.
			view.Focus()
		}
	}
	a.findBar(p, view)
	if focused {
		a.barFocus(s, view)
	}
}

// paneMenu is the panes' part of the menu of s's row, and the menu of
// the command bar's Split button: splitting the focused pane, zooming
// it, equalizing them, trading its place with a neighbor's and closing
// it, with the keys that do the same. Each gives the focused pane's
// terminal the keyboard.
//
// MyGo's terminal view builds its own context menu (Copy, Paste, Select
// All, Clear), which is the one a right-click in the terminal opens, the
// innermost element's: an app cannot add to it, so these items are on
// the session's row and the bar's button.
func (a *App) paneMenu(m *ui.Menu, s *Session) {
	item := func(label string, id shortcutID) *ui.MenuItem {
		it := m.Item(label)
		if k := a.shortcut(id); !k.none() {
			it.Shortcut(k.Mods, k.Key)
		}
		return it
	}
	can, split := canSplit(s), s.split()
	item(locales.SplitRight(), scSplitRight).Disabled(!can).OnClick(func() {
		defer touch()
		a.splitPane(s, splitRight)
	})
	item(locales.SplitDown(), scSplitDown).Disabled(!can).OnClick(func() {
		defer touch()
		a.splitPane(s, splitDown)
	})
	m.Separator()
	item(locales.ZoomPane(), scZoomPane).Checked(split && s.panes.zoomed).Disabled(!split).OnClick(func() {
		defer touch()
		a.toggleZoom(s)
	})
	m.Item(locales.EqualizePanes()).Disabled(!split).OnClick(func() {
		defer touch()

		s.panes.equalize()
		s.panes.refocus = true
	})
	m.Submenu(locales.MovePane(), func(m *ui.Menu) {
		for _, mv := range []struct {
			label func() string
			id    shortcutID
			d     paneDir
		}{
			{locales.MovePaneLeft, scMovePaneLeft, paneLeft},
			{locales.MovePaneRight, scMovePaneRight, paneRight},
			{locales.MovePaneUp, scMovePaneUp, paneUp},
			{locales.MovePaneDown, scMovePaneDown, paneDown},
		} {
			mv := mv
			it := m.Item(mv.label())
			if k := a.shortcut(mv.id); !k.none() {
				it.Shortcut(k.Mods, k.Key)
			}
			canMove := split && s.panes.neighbor(s.pane(), mv.d) != nil
			it.Disabled(!canMove).OnClick(func() {
				defer touch()
				if canMove {
					a.swapPane(s, mv.d)
				}
			})
		}
	}).Disabled(!split)
	item(locales.ClosePane(), scCloseTab).Disabled(!split).OnClick(func() {
		defer touch()
		a.closePane(s, s.pane())
	})
}

// splitButton is the command bar's Split button, at its end: it opens
// paneMenu, for s's focused pane, above the bar, lined up with the
// button's end: drawn in the window, as the system's menu would open
// below the button, over the panel under the bar. The menu takes the
// keyboard as it opens; an item chosen gives it back to the pane's
// terminal, in the next frame, as the panes are built before the bar.
func (a *App) splitButton(s *Session) {
	label := locales.CmdBarSplit()
	b := ui.Button("").Label(label).Tooltip(label).Style(style.NoShrink(true)).Disabled(!canSplit(s))
	b.Children(func() { ui.Icon(icons.Get("columns-2")).Style(style.FontSize(13)) })
	b.PopoverMenuButton(func(m *ui.Menu) { a.paneMenu(m, s) },
		ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Align: style.End}})
}

// paneBadge is the mark on s's row of how many panes it has, after its
// name, while it has more than one.
func paneBadge(s *Session, active bool) {
	if !s.split() {
		return
	}
	n := s.panes.count()
	fg, bg := theme.TextMuted, theme.Border.Alpha(0.6)
	if active {
		fg, bg = theme.AccentText, theme.AccentText.Alpha(0.22)
	}
	label := locales.PaneCount(n)
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("panes").Style(style.Gap(3), style.Align(style.Center), style.Padding(1, 5), style.Radius(8), style.Background(bg), style.NoShrink(true)).
		Label(label).Tooltip(label).Children(func() {
		ui.Icon(icons.Get("layout-grid")).Style(style.FontSize(11), style.TextColor(fg))
		ui.Text(strconv.Itoa(n)).Style(style.FontSize(11), style.TextColor(fg))
	})
}
