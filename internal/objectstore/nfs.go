package objectstore

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/vmware/go-nfs-client/nfs"
	"github.com/vmware/go-nfs-client/nfs/rpc"
)

// NFSConfig is how an NFS server is reached: where its mount service is,
// and the export to mount.
type NFSConfig struct {
	Endpoint string
	Export   string
	Timeout  time.Duration
}

// NFS is an export of an NFS server, mounted as a file system. It speaks
// NFS version 3, with the login of this computer (AUTH_SYS).
type NFS struct {
	cfg    NFSConfig
	mount  *nfs.Mount
	target *nfs.Target
}

// NewNFS mounts the export.
func NewNFS(cfg NFSConfig) (*NFS, error) {
	addr := strings.TrimSpace(cfg.Endpoint)
	if addr == "" {
		return nil, fmt.Errorf("no NFS server")
	}
	if strings.TrimSpace(cfg.Export) == "" {
		return nil, fmt.Errorf("no NFS export")
	}
	// DialMount asks the portmapper on 111 by itself: it takes the host
	// alone, so a port that was typed is dropped.
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	mount, err := nfs.DialMount(addr)
	if err != nil {
		return nil, err
	}
	export := strings.TrimSpace(cfg.Export)
	if !strings.HasPrefix(export, "/") {
		export = "/" + export
	}
	uid, gid := os.Getuid(), os.Getgid()
	if uid < 0 {
		uid = 0
	}
	if gid < 0 {
		gid = 0
	}
	machine, err := os.Hostname()
	if err != nil || machine == "" {
		machine = "xterm"
	}
	target, err := mount.Mount(export, rpc.NewAuthUnix(machine, uint32(uid), uint32(gid)).Auth())
	if err != nil {
		mount.Unmount()
		return nil, err
	}
	return &NFS{cfg: cfg, mount: mount, target: target}, nil
}

// Kind is the storage's name.
func (n *NFS) Kind() string { return "NFS" }

// Home is the export's root.
func (n *NFS) Home() string { return "" }

// nfsPath is key as the export names it: an absolute path.
func nfsPath(key string) string {
	key = CleanKey(key)
	if key == "" {
		return "/"
	}
	return "/" + key
}

// List reads what the prefix holds, a level of it.
func (n *NFS) List(ctx context.Context, dir string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := n.target.ReadDirPlus(nfsPath(dir))
	if err != nil {
		return nil, notFound(err)
	}
	var out []Entry
	for _, e := range entries {
		name := e.Name()
		if name == "." || name == ".." {
			continue
		}
		key := JoinKey(dir, name)
		out = append(out, Entry{
			Key: key, Name: name, Size: e.Size(), ModTime: e.ModTime(), Dir: e.IsDir(),
		})
	}
	return out, nil
}

// Get opens an object, which ends its connection when closed.
func (n *NFS) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := n.target.Open(nfsPath(key))
	if err != nil {
		return nil, notFound(err)
	}
	return f, nil
}

// Put writes an object, of the bytes r holds from its start.
func (n *NFS) Put(ctx context.Context, key string, r io.ReadSeeker, size int64, contentType string, progress Progress) error {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	path := nfsPath(key)
	n.target.Remove(path) // replace what is there: OpenFile does not truncate
	f, err := n.target.OpenFile(path, 0o644)
	if err != nil {
		return err
	}
	body := &ctxCountingWriter{ctx: ctx, w: f, progress: progress}
	if _, err := io.Copy(body, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Delete removes an object, or a folder and what it holds.
func (n *NFS) Delete(ctx context.Context, key string, dir bool) error {
	path := nfsPath(key)
	if dir {
		return notFound(n.target.RemoveAll(path))
	}
	return notFound(n.target.Remove(path))
}

// Mkdir makes a folder, and the folders above it that are missing.
func (n *NFS) Mkdir(ctx context.Context, key string) error {
	key = CleanKey(key)
	if key == "" {
		return nil
	}
	path := ""
	for _, part := range strings.Split(key, "/") {
		path += "/" + part
		if _, err := n.target.Mkdir(path, 0o755); err != nil && !os.IsExist(err) {
			if _, _, lerr := n.target.Lookup(path); lerr != nil {
				return err
			}
		}
	}
	return nil
}

// Stat reads one entry's size and time.
func (n *NFS) Stat(ctx context.Context, key string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	fi, _, err := n.target.Lookup(nfsPath(key))
	if err != nil {
		return Entry{}, notFound(err)
	}
	key = CleanKey(key)
	return Entry{Key: key, Name: BaseKey(key), Size: fi.Size(), ModTime: fi.ModTime(), Dir: fi.IsDir()}, nil
}

// Probe asks the export for its information.
func (n *NFS) Probe(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := n.target.FSInfo()
	return err
}

// Close unmounts the export.
func (n *NFS) Close() error {
	if n.mount != nil {
		return n.mount.Unmount()
	}
	return nil
}
