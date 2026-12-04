package objectstore

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// WebDAVConfig is how a WebDAV server is reached: the URL of its root,
// and the basic auth credential, when it wants one.
type WebDAVConfig struct {
	URL      string
	User     string
	Password string
	// TLSInsecure accepts a self-signed certificate, as a NAS's HTTPS
	// endpoint often has.
	TLSInsecure bool
	Timeout     time.Duration
}

// WebDAV is a folder of a WebDAV server, browsed with its own methods:
// PROPFIND to list, GET and PUT for the data.
type WebDAV struct {
	cfg    WebDAVConfig
	base   *url.URL
	client *http.Client
}

// NewWebDAV opens the folder the URL names.
func NewWebDAV(cfg WebDAVConfig) (*WebDAV, error) {
	raw := strings.TrimSpace(cfg.URL)
	if raw == "" {
		return nil, fmt.Errorf("no WebDAV URL")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("WebDAV URL %q", cfg.URL)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	client := newClient()
	if cfg.TLSInsecure {
		transport := client.Transport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		client.Transport = transport
	}
	return &WebDAV{cfg: cfg, base: u, client: client}, nil
}

// Kind is the storage's name.
func (w *WebDAV) Kind() string { return "WebDAV" }

// Home is the folder the panel opens on.
func (w *WebDAV) Home() string { return "" }

// urlOf is the URL of key, under the server's own path.
func (w *WebDAV) urlOf(key string) string {
	u := *w.base
	base := strings.TrimSuffix(u.Path, "/")
	key = CleanKey(key)
	if key == "" {
		u.Path = base + "/"
	} else {
		for _, part := range strings.Split(key, "/") {
			u.Path = strings.TrimSuffix(u.Path, "/") + "/" + part
		}
	}
	u.RawPath = ""
	return u.String()
}

// listBody is the PROPFIND body: the properties a row shows.
const listBody = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/></d:prop></d:propfind>`

// do sends a request for key, with the basic auth credential, and returns
// the response of a status that worked.
func (w *WebDAV) do(ctx context.Context, method, key string, body io.Reader, headers map[string]string) (*http.Response, error) {
	var cancel context.CancelFunc
	if _, ok := ctx.Deadline(); !ok && w.cfg.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, w.cfg.Timeout)
	}
	stop := func() {
		if cancel != nil {
			cancel()
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, w.urlOf(key), body)
	if err != nil {
		stop()
		return nil, err
	}
	if w.cfg.User != "" || w.cfg.Password != "" {
		req.SetBasicAuth(w.cfg.User, w.cfg.Password)
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Content-Length") {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				req.ContentLength = n
			}
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := w.client.Do(req)
	if err != nil {
		stop()
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == 207 {
		if cancel != nil {
			resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
		}
		return resp, nil
	}
	defer resp.Body.Close()
	stop()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return nil, &StatusError{Op: method, Key: key, Status: resp.StatusCode, Body: string(msg)}
}

// davStatus is the multistatus of a PROPFIND.
type davStatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href  string `xml:"href"`
	Props []struct {
		Prop struct {
			ResourceType struct {
				Collection *struct{} `xml:"collection"`
			} `xml:"resourcetype"`
			Length   string `xml:"getcontentlength"`
			Modified string `xml:"getlastmodified"`
		} `xml:"prop"`
	} `xml:"propstat"`
}

// keyOf is the key href names: a URL or path under the server's own.
func (w *WebDAV) keyOf(href string) (string, bool) {
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	p := u.Path
	if decoded, err := url.PathUnescape(p); err == nil {
		p = decoded
	}
	if base := strings.TrimSuffix(w.base.Path, "/"); base != "" {
		if !strings.HasPrefix(p, base) {
			return "", false
		}
		p = strings.TrimPrefix(p, base)
	}
	return CleanKey(p), true
}

// propFind reads the answers of a PROPFIND into entries.
func (w *WebDAV) propFind(ctx context.Context, key string, depth string) ([]Entry, error) {
	resp, err := w.do(ctx, "PROPFIND", key, strings.NewReader(listBody), map[string]string{
		"Depth": depth, "Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var st davStatus
	if err := xml.NewDecoder(resp.Body).Decode(&st); err != nil {
		return nil, err
	}
	var out []Entry
	for _, r := range st.Responses {
		k, ok := w.keyOf(r.Href)
		if !ok {
			continue
		}
		e := Entry{Key: k, Name: BaseKey(k)}
		for _, p := range r.Props {
			if p.Prop.ResourceType.Collection != nil {
				e.Dir = true
			}
			if n, err := strconv.ParseInt(p.Prop.Length, 10, 64); err == nil {
				e.Size = n
			}
			if t, err := http.ParseTime(p.Prop.Modified); err == nil {
				e.ModTime = t
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// List reads what the prefix holds, a level of it.
func (w *WebDAV) List(ctx context.Context, dir string) ([]Entry, error) {
	entries, err := w.propFind(ctx, dir, "1")
	if err != nil {
		return nil, err
	}
	key := CleanKey(dir)
	var out []Entry
	for _, e := range entries {
		if e.Key == key {
			continue // the folder itself
		}
		rel := e.Key
		if key != "" {
			rel = strings.TrimPrefix(strings.TrimPrefix(rel, key), "/")
		}
		if strings.Contains(rel, "/") {
			continue // a deeper item, not one of this folder's
		}
		out = append(out, e)
	}
	return out, nil
}

// Get opens an object.
func (w *WebDAV) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	resp, err := w.do(ctx, http.MethodGet, key, nil, nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Put writes an object, of the bytes r holds from its start.
func (w *WebDAV) Put(ctx context.Context, key string, r io.ReadSeeker, size int64, contentType string, progress Progress) error {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if dir := path.Dir(CleanKey(key)); dir != "." && dir != "" {
		if err := w.mkdirAll(ctx, dir); err != nil {
			return err
		}
	}
	headers := map[string]string{"Content-Length": strconv.FormatInt(size, 10)}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	body := &ctxCountingReader{ctx: ctx, r: r, progress: progress}
	resp, err := w.do(ctx, http.MethodPut, key, body, headers)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Delete removes an object, or a folder and what it holds.
func (w *WebDAV) Delete(ctx context.Context, key string, dir bool) error {
	key = CleanKey(key)
	if !dir {
		resp, err := w.do(ctx, http.MethodDelete, key, nil, nil)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
	entries, err := w.List(ctx, key)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := w.Delete(ctx, e.Key, e.Dir); err != nil {
			return err
		}
	}
	resp, err := w.do(ctx, http.MethodDelete, key, nil, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// mkdirAll makes the folders of key that are missing: a PUT into one does
// not, as a server wants the folders first.
func (w *WebDAV) mkdirAll(ctx context.Context, key string) error {
	key = CleanKey(key)
	if key == "" {
		return nil
	}
	path := ""
	for _, part := range strings.Split(key, "/") {
		path += "/" + part
		resp, err := w.do(ctx, "MKCOL", path, nil, nil)
		if err == nil {
			resp.Body.Close()
			continue
		}
		var se *StatusError
		if errors.As(err, &se) && se.Status == http.StatusMethodNotAllowed {
			// A folder that is there answers 405; some servers, as a NAS's
			// own WebDAV, do not make folders at all and answer so for
			// every one.
			if e, serr := w.Stat(ctx, path); serr == nil && e.Dir {
				continue
			}
		}
		return err
	}
	return nil
}

// Mkdir makes a folder, and the folders above it that are missing.
func (w *WebDAV) Mkdir(ctx context.Context, key string) error {
	return w.mkdirAll(ctx, key)
}

// Stat reads one entry's size and time.
func (w *WebDAV) Stat(ctx context.Context, key string) (Entry, error) {
	entries, err := w.propFind(ctx, key, "0")
	if err != nil {
		return Entry{}, err
	}
	if len(entries) == 0 {
		return Entry{}, ErrNotFound
	}
	return entries[0], nil
}

// Probe asks the server for its root.
func (w *WebDAV) Probe(ctx context.Context) error {
	_, err := w.propFind(ctx, "", "0")
	return err
}

// Close drops the connections the client keeps idle.
func (w *WebDAV) Close() error {
	w.client.CloseIdleConnections()
	return nil
}
