package objectstore

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/hirochachacha/go-smb2"
)

// SMBConfig is how an SMB share is reached: the server, the share, and the
// login, whose user may carry a domain as DOMAIN\user.
type SMBConfig struct {
	Endpoint string
	Share    string
	User     string
	Password string
	Domain   string
	Timeout  time.Duration
}

// SMB is a share of an SMB server, browsed as a file system.
type SMB struct {
	cfg   SMBConfig
	conn  net.Conn
	sess  *smb2.Session
	share *smb2.Share
}

// NewSMB opens the share.
func NewSMB(cfg SMBConfig) (*SMB, error) {
	addr := strings.TrimSpace(cfg.Endpoint)
	if addr == "" {
		return nil, fmt.Errorf("no SMB server")
	}
	if strings.TrimSpace(cfg.Share) == "" {
		return nil, fmt.Errorf("no SMB share")
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "445")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	cfg.Endpoint = addr
	s := &SMB{cfg: cfg}
	if err := s.connect(); err != nil {
		return nil, err
	}
	return s, nil
}

// connect logs in and mounts the share.
func (s *SMB) connect() error {
	conn, err := net.DialTimeout("tcp", s.cfg.Endpoint, s.cfg.Timeout)
	if err != nil {
		return err
	}
	user, domain := s.cfg.User, s.cfg.Domain
	if i := strings.IndexAny(user, `\/`); i > 0 && domain == "" {
		domain, user = user[:i], user[i+1:]
	}
	d := &smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: user, Password: s.cfg.Password, Domain: domain}}
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
	defer cancel()
	sess, err := d.DialContext(ctx, conn)
	if err != nil {
		conn.Close()
		return err
	}
	share, err := sess.Mount(s.cfg.Share)
	if err != nil {
		sess.Logoff()
		conn.Close()
		return err
	}
	s.conn, s.sess, s.share = conn, sess, share
	return nil
}

// Kind is the storage's name.
func (s *SMB) Kind() string { return "SMB" }

// Home is the share's root.
func (s *SMB) Home() string { return "" }

// smbPath is key as the share names it: backslash separated.
func smbPath(key string) string {
	key = CleanKey(key)
	return strings.ReplaceAll(key, "/", `\`)
}

// List reads what the prefix holds, a level of it.
func (s *SMB) List(ctx context.Context, dir string) ([]Entry, error) {
	infos, err := s.share.WithContext(ctx).ReadDir(smbPath(dir))
	if err != nil {
		return nil, notFound(err)
	}
	var out []Entry
	for _, fi := range infos {
		name := fi.Name()
		if name == "." || name == ".." {
			continue
		}
		key := JoinKey(dir, name)
		out = append(out, Entry{
			Key: key, Name: name, Size: fi.Size(), ModTime: fi.ModTime(), Dir: fi.IsDir(),
		})
	}
	return out, nil
}

// Get opens an object, which ends its connection when closed.
func (s *SMB) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	f, err := s.share.WithContext(ctx).Open(smbPath(key))
	if err != nil {
		return nil, notFound(err)
	}
	return f, nil
}

// Put writes an object, of the bytes r holds from its start.
func (s *SMB) Put(ctx context.Context, key string, r io.ReadSeeker, size int64, contentType string, progress Progress) error {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	f, err := s.share.WithContext(ctx).OpenFile(smbPath(key), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	body := &ctxCountingReader{ctx: ctx, r: r, progress: progress}
	if _, err := io.Copy(f, body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Delete removes an object, or a folder and what it holds.
func (s *SMB) Delete(ctx context.Context, key string, dir bool) error {
	fs := s.share.WithContext(ctx)
	if dir {
		return notFound(fs.RemoveAll(smbPath(key)))
	}
	return notFound(fs.Remove(smbPath(key)))
}

// Mkdir makes a folder, and the folders above it that are missing.
func (s *SMB) Mkdir(ctx context.Context, key string) error {
	return s.share.WithContext(ctx).MkdirAll(smbPath(key), 0o755)
}

// Stat reads one entry's size and time.
func (s *SMB) Stat(ctx context.Context, key string) (Entry, error) {
	fi, err := s.share.WithContext(ctx).Stat(smbPath(key))
	if err != nil {
		return Entry{}, notFound(err)
	}
	key = CleanKey(key)
	return Entry{Key: key, Name: BaseKey(key), Size: fi.Size(), ModTime: fi.ModTime(), Dir: fi.IsDir()}, nil
}

// Probe asks the share for its root.
func (s *SMB) Probe(ctx context.Context) error {
	_, err := s.share.WithContext(ctx).Stat("")
	return notFound(err)
}

// notFound turns the server's "not found" into ErrNotFound.
func notFound(err error) error {
	if err != nil && os.IsNotExist(err) {
		return ErrNotFound
	}
	return err
}

// Close unmounts the share and logs off.
func (s *SMB) Close() error {
	if s.share != nil {
		s.share.Umount()
	}
	if s.sess != nil {
		s.sess.Logoff()
	}
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}
