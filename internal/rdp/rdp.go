// Package rdp adapts the desktop session of the ported motty RDP stack to
// the small interface the app's view uses.
package rdp

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"finallyshell/internal/desktop"
	deskrdp "finallyshell/internal/desktop/rdp"
	core "finallyshell/internal/rdpcore"
)

// Pointer flags, as the desktop view passes them.
const (
	Move   uint16 = 0x0800
	Down   uint16 = 0x8000
	Left   uint16 = 0x1000
	Right  uint16 = 0x4000
	Middle uint16 = 0x2000
)

// ErrDisconnected is the server ending the session on purpose.
var ErrDisconnected = core.ErrDisconnected

// Config is how a connection reaches its desktop.
type Config struct {
	Addr     string
	User     string
	Password string
	Domain   string
	Width    int
	Height   int
}

// Client is one RDP connection.
type Client struct {
	session *deskrdp.Session
	changed chan struct{}
	done    chan struct{}
	err     error
	once    sync.Once

	mu      sync.Mutex
	bgra    []byte
	held    map[uint16]bool
	in, out atomic.Uint64
	frames  atomic.Uint64
	seen    uint64
}

// Dial connects to an RDP server and starts reading its screen.
func Dial(ctx context.Context, cfg Config, onPaint func()) (*Client, error) {
	c := &Client{changed: make(chan struct{}, 1), done: make(chan struct{}), held: map[uint16]bool{}}
	c.frames.Store(1)
	opts := desktop.Options{
		Password:  cfg.Password,
		Username:  cfg.User,
		Domain:    cfg.Domain,
		Width:     cfg.Width,
		Height:    cfg.Height,
		Clipboard: true,
		Audio:     false,
		Notify:    onPaint,
		AskPassword: func() (string, error) {
			return cfg.Password, nil
		},
	}
	dialer := countingDialer{in: &c.in, out: &c.out}
	session, err := deskrdp.Open(ctx, dialer.dial, cfg.Addr, opts)
	if err != nil {
		return nil, err
	}
	c.session = session
	// Open's Notify is nil if the caller passed one before the session
	// exists; the session already holds it.
	go func() {
		<-session.Done()
		c.end(session.Err())
	}()
	return c, nil
}

func (c *Client) Size() (w, h int) { return c.session.Size() }

// Changed is signalled when a frame may be new.
func (c *Client) Changed() <-chan struct{} { return c.changed }

// Snapshot copies the newest frame into dst as top-down RGBA.
func (c *Client) Snapshot(dst []byte) (w, h int, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	gen := c.frames.Load()
	if gen == c.seen {
		return 0, 0, false
	}
	defer func() { c.seen = gen }()
	pix, w, h := c.session.Snapshot(c.bgra)
	c.bgra = pix
	if w <= 0 || h <= 0 || len(dst) < w*h*4 {
		return 0, 0, false
	}
	for i := 0; i < w*h*4; i += 4 {
		dst[i+0] = pix[i+2]
		dst[i+1] = pix[i+1]
		dst[i+2] = pix[i+0]
		dst[i+3] = 0xff
	}
	return w, h, true
}

func (c *Client) Done() <-chan struct{} { return c.done }
func (c *Client) Err() error            { return c.err }

// Mouse sends the pointer with the flags the desktop view holds.
func (c *Client) Mouse(x, y int, flags uint16) error {
	var b desktop.Buttons
	if flags&Left != 0 {
		b |= desktop.ButtonLeft
	}
	if flags&Middle != 0 {
		b |= desktop.ButtonMiddle
	}
	if flags&Right != 0 {
		b |= desktop.ButtonRight
	}
	return c.session.SendPointer(x, y, b)
}

// Key sends a PC scan code.
func (c *Client) Key(sc uint16, down bool) error {
	return c.key(sc, false, down)
}

// KeyExtended sends a key with the extended scan-code prefix.
func (c *Client) KeyExtended(sc uint16, extended, down bool) error {
	return c.key(sc, extended, down)
}

func (c *Client) key(sc uint16, extended, down bool) error {
	if extended {
		sc |= 0xE000
	}
	repeat := false
	c.mu.Lock()
	if down {
		repeat = c.held[sc]
		c.held[sc] = true
	} else {
		delete(c.held, sc)
	}
	c.mu.Unlock()
	return c.session.SendScancode(sc, down, repeat)
}

// Wheel scrolls, delta positive up.
func (c *Client) Wheel(x, y, delta int, horizontal bool) error {
	if horizontal {
		return c.session.SendWheel(x, y, desktop.Wheel{X: delta}, 0)
	}
	return c.session.SendWheel(x, y, desktop.Wheel{Y: -delta}, 0)
}

// Text types a character that is not a key.
func (c *Client) Text(r rune) error { return c.session.SendText(string(r)) }

// SetClipboard gives the server text to paste.
func (c *Client) SetClipboard(text string) error { return c.session.SetClipboard(text) }

// SetClipboardFiles offers local files to the server's clipboard.
func (c *Client) SetClipboardFiles(paths []string) error {
	_, err := c.session.SetClipboardFiles(paths)
	return err
}

// Refresh asks for a full repaint.
func (c *Client) Refresh() error { return c.session.Refresh() }

// Traffic is the bytes read and written since the connection started.
func (c *Client) Traffic() (in, out uint64) { return c.in.Load(), c.out.Load() }

// RTT is the server's last measured round trip, if it has one.
func (c *Client) RTT() (time.Duration, bool) {
	d, _ := c.session.NetworkRTT()
	return d, d > 0
}

// Encrypted reports whether the session's traffic is protected.
func (c *Client) Encrypted() bool { return c.session.Info().Encrypted }

// Close ends the connection.
func (c *Client) Close() error {
	err := c.session.Close()
	c.end(nil)
	return err
}

func (c *Client) end(err error) {
	c.once.Do(func() {
		c.err = err
		close(c.done)
	})
}
