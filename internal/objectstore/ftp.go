package objectstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"
)

// FTPConfig is how an FTP server is reached: its address, the login, and
// the timeout of a request.
type FTPConfig struct {
	Endpoint string
	User     string
	Password string
	Timeout  time.Duration
}

// FTP is a server's files over FTP: a connection is opened for each
// request, as the protocol speaks one command at a time, so a transfer
// does not hold the panel.
type FTP struct {
	cfg  FTPConfig
	addr string
}

// NewFTP opens the server.
func NewFTP(cfg FTPConfig) (*FTP, error) {
	addr := strings.TrimSpace(cfg.Endpoint)
	if addr == "" {
		return nil, fmt.Errorf("no FTP server")
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "21")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	return &FTP{cfg: cfg, addr: addr}, nil
}

// Kind is the storage's name.
func (f *FTP) Kind() string { return "FTP" }

// Home is the server's root.
func (f *FTP) Home() string { return "" }

// ftpPath is key as the server names it: from its root.
func ftpPath(key string) string {
	key = CleanKey(key)
	if key == "" {
		return "/"
	}
	return "/" + key
}

// connect logs in for one request.
func (f *FTP) connect(ctx context.Context) (*ftp.ServerConn, error) {
	c, err := ftp.Dial(f.addr, ftp.DialWithContext(ctx), ftp.DialWithTimeout(f.cfg.Timeout))
	if err != nil {
		return nil, err
	}
	user, pass := f.cfg.User, f.cfg.Password
	if user == "" {
		user, pass = "anonymous", "anonymous@"
	}
	if err := c.Login(user, pass); err != nil {
		c.Quit()
		return nil, err
	}
	return c, nil
}

// List reads what the prefix holds, a level of it.
func (f *FTP) List(ctx context.Context, dir string) ([]Entry, error) {
	c, err := f.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Quit()
	entries, err := c.List(ftpPath(dir))
	if err != nil {
		return nil, ftpNotFound(err)
	}
	var out []Entry
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		key := JoinKey(dir, e.Name)
		out = append(out, Entry{
			Key: key, Name: e.Name, Size: int64(e.Size), ModTime: e.Time,
			Dir: e.Type == ftp.EntryTypeFolder,
		})
	}
	return out, nil
}

// Get opens an object, and ends its connection when the body is closed.
func (f *FTP) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	c, err := f.connect(ctx)
	if err != nil {
		return nil, err
	}
	r, err := c.Retr(ftpPath(key))
	if err != nil {
		c.Quit()
		return nil, ftpNotFound(err)
	}
	return &ftpBody{r: r, c: c}, nil
}

type ftpBody struct {
	r *ftp.Response
	c *ftp.ServerConn
}

func (b *ftpBody) Read(p []byte) (int, error) { return b.r.Read(p) }

func (b *ftpBody) Close() error {
	err := b.r.Close()
	b.c.Quit()
	return err
}

// Put writes an object, of the bytes r holds from its start.
func (f *FTP) Put(ctx context.Context, key string, r io.ReadSeeker, size int64, contentType string, progress Progress) error {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	c, err := f.connect(ctx)
	if err != nil {
		return err
	}
	defer c.Quit()
	body := &ctxCountingReader{ctx: ctx, r: r, progress: progress}
	return c.Stor(ftpPath(key), body)
}

// Delete removes an object, or a folder and what it holds.
func (f *FTP) Delete(ctx context.Context, key string, dir bool) error {
	c, err := f.connect(ctx)
	if err != nil {
		return err
	}
	defer c.Quit()
	if dir {
		err = c.RemoveDirRecur(ftpPath(key))
	} else {
		err = c.Delete(ftpPath(key))
	}
	return ftpNotFound(err)
}

// Mkdir makes a folder, and the folders above it that are missing.
func (f *FTP) Mkdir(ctx context.Context, key string) error {
	key = CleanKey(key)
	if key == "" {
		return nil
	}
	c, err := f.connect(ctx)
	if err != nil {
		return err
	}
	defer c.Quit()
	path := ""
	for _, part := range strings.Split(key, "/") {
		path += "/" + part
		if _, err := c.GetEntry(path); err == nil {
			continue
		}
		if err := c.MakeDir(path); err != nil {
			return err
		}
	}
	return nil
}

// Stat reads one entry's size and time.
func (f *FTP) Stat(ctx context.Context, key string) (Entry, error) {
	c, err := f.connect(ctx)
	if err != nil {
		return Entry{}, err
	}
	defer c.Quit()
	e, err := c.GetEntry(ftpPath(key))
	if err != nil {
		return Entry{}, ftpNotFound(err)
	}
	key = CleanKey(key)
	return Entry{Key: key, Name: BaseKey(key), Size: int64(e.Size), ModTime: e.Time, Dir: e.Type == ftp.EntryTypeFolder}, nil
}

// Probe asks the server to answer.
func (f *FTP) Probe(ctx context.Context) error {
	c, err := f.connect(ctx)
	if err != nil {
		return err
	}
	defer c.Quit()
	if _, err := c.CurrentDir(); err != nil {
		return err
	}
	return nil
}

// notFound turns the server's "550 not found" into ErrNotFound.
func ftpNotFound(err error) error {
	var te *textproto.Error
	if errors.As(err, &te) && te.Code == 550 {
		return ErrNotFound
	}
	return err
}
