// Package vnc adapts the desktop session of the ported motty RFB stack to
// the small interface the app's view uses.
package vnc

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"finallyshell/internal/desktop"
	deskvnc "finallyshell/internal/desktop/vnc"
)

// ErrSRPOnly is kept for the view's error description: this stack does not
// speak TightVNC 4's SRP-6a authentication.
var ErrSRPOnly = errors.New("the VNC server uses SRP-6a authentication only")

type Client struct {
	session *deskvnc.Session
	changed chan struct{}
	done    chan struct{}
	err     error
	once    sync.Once

	mu      sync.Mutex
	bgra    []byte
	in, out atomic.Uint64
	frames  atomic.Uint64
	seen    uint64
}

// Dial connects to a VNC server and starts reading its screen.
func Dial(ctx context.Context, addr, password string) (*Client, error) {
	c := &Client{changed: make(chan struct{}, 1), done: make(chan struct{})}
	c.frames.Store(1)
	dialer := countingDialer{in: &c.in, out: &c.out}
	opts := desktop.Options{
		Password:   password,
		Clipboard:  true,
		ColorDepth: 32,
		Encoding:   desktop.EncodingAuto,
		Notify: func() {
			c.frames.Add(1)
			select {
			case c.changed <- struct{}{}:
			default:
			}
		},
	}
	session, err := deskvnc.Open(ctx, dialer.dial, addr, opts)
	if err != nil {
		return nil, err
	}
	c.session = session
	go func() {
		<-session.Done()
		c.end(session.Err())
	}()
	return c, nil
}

func (c *Client) Size() (w, h int)         { return c.session.Size() }
func (c *Client) Changed() <-chan struct{} { return c.changed }
func (c *Client) Done() <-chan struct{}    { return c.done }
func (c *Client) Err() error               { return c.err }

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

// Key sends an X11 keysym.
func (c *Client) Key(sym uint32, down bool) error { return c.session.SendKeysym(sym, down) }

// Pointer sends RFB's pointer button mask.
func (c *Client) Pointer(mask uint8, x, y int) error { return c.session.SendPointerMask(mask, x, y) }

// Version is the RFB minor version in use.
func (c *Client) Version() int { return c.session.Version() }

// Security is the RFB security type in use.
func (c *Client) Security() int { return c.session.Security() }

// Traffic is the bytes read and written since the connection started.
func (c *Client) Traffic() (in, out uint64) { return c.in.Load(), c.out.Load() }

// Encrypted reports whether the session's traffic is protected.
func (c *Client) Encrypted() bool { return c.session.Info().Encrypted }

// CutText gives the server text to paste.
func (c *Client) CutText(text string) error { return c.session.SetClipboard(text) }

// Refresh asks for the whole desktop again.
func (c *Client) Refresh() error { return c.session.Refresh() }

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

// Keysyms of the keys the desktop adds to the text, as RFC 6143 §7.5.4.
const (
	KeyBackspace = 0xff08
	KeyTab       = 0xff09
	KeyReturn    = 0xff0d
	KeyEscape    = 0xff1b
	KeyInsert    = 0xff63
	KeyDelete    = 0xffff
	KeyHome      = 0xff50
	KeyLeft      = 0xff51
	KeyUp        = 0xff52
	KeyRight     = 0xff53
	KeyDown      = 0xff54
	KeyPageUp    = 0xff55
	KeyPageDown  = 0xff56
	KeyEnd       = 0xff57
	KeyF1        = 0xffbe
	KeyF2        = 0xffbf
	KeyF3        = 0xffc0
	KeyF4        = 0xffc1
	KeyF5        = 0xffc2
	KeyF6        = 0xffc3
	KeyF7        = 0xffc4
	KeyF8        = 0xffc5
	KeyF9        = 0xffc6
	KeyF10       = 0xffc7
	KeyF11       = 0xffc8
	KeyF12       = 0xffc9
	KeyShiftL    = 0xffe1
	KeyShiftR    = 0xffe2
	KeyControlL  = 0xffe3
	KeyControlR  = 0xffe4
	KeyCapsLock  = 0xffe5
	KeyAltL      = 0xffe9
	KeyAltR      = 0xffea
	KeySuperL    = 0xffeb
	KeySuperR    = 0xffec
)

// Keysym returns the keysym of a rune.
func Keysym(r rune) (uint32, bool) {
	switch {
	case r == '\n' || r == '\r':
		return KeyReturn, true
	case r == '\t':
		return KeyTab, true
	case r == '\b':
		return KeyBackspace, true
	case r >= 0x20 && r <= 0x7e:
		return uint32(r), true
	case r > 0xff:
		return 0x01000000 | uint32(r), true
	case r >= 0x20:
		return uint32(r), true
	}
	return 0, false
}
