package objectstore

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// s3Server is a server of the tests: it answers the listing, the objects,
// and checks that every request is signed.
func s3Server(t *testing.T, pathStyle bool) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	keys := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AK/") {
			t.Errorf("%s %s: not signed: %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			t.Error("the signature's headers are missing")
		}
		mu.Lock()
		keys = append(keys, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
			prefix := r.URL.Query().Get("prefix")
			io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult>
  <IsTruncated>false</IsTruncated>
  <Contents><Key>`+prefix+`a.txt</Key><LastModified>2026-01-02T03:04:05Z</LastModified><Size>12</Size></Contents>
  <Contents><Key>`+prefix+`b.txt</Key><LastModified>2026-01-02T03:04:05Z</LastModified><Size>3</Size></Contents>
  <CommonPrefixes><Prefix>`+prefix+`docs/</Prefix></CommonPrefixes>
</ListBucketResult>`)
		case r.Method == http.MethodGet:
			io.WriteString(w, "hello")
		case r.Method == http.MethodPut:
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete, r.Method == http.MethodHead:
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &keys
}

// A bucket lists the folders its keys share and the objects under the
// prefix, signs every request, and writes, reads and deletes the keys the
// panel names.
func TestS3Store(t *testing.T) {
	srv, seen := s3Server(t, true)
	s, err := NewS3(S3Config{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "cache",
		AccessKey: "AK", SecretKey: "SK", PathStyle: true,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	ctx := context.Background()
	entries, err := s.List(ctx, "")
	if err != nil {
		t.Fatalf("%v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries %+v", entries)
	}
	if !entries[2].Dir || entries[2].Key != "docs" {
		t.Errorf("the folder %+v", entries[2])
	}
	if entries[0].Key != "a.txt" || entries[0].Size != 12 || entries[0].ModTime.IsZero() {
		t.Errorf("the object %+v", entries[0])
	}
	// The bucket is in the path, as the path style asks.
	if got := (*seen)[0]; !strings.HasPrefix(got, "GET /cache/?") {
		t.Errorf("the listing went to %q", got)
	}

	if err := s.Put(ctx, "dir/a.txt", strings.NewReader("hello"), 5, "text/plain", nil); err != nil {
		t.Fatalf("%v", err)
	}
	r, err := s.Get(ctx, "dir/a.txt")
	if err != nil {
		t.Fatalf("%v", err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "hello" {
		t.Errorf("read %q", b)
	}
	if err := s.Delete(ctx, "dir/a.txt", false); err != nil {
		t.Fatalf("%v", err)
	}
	// A folder is a key of no bytes, ending with the slash, as the consoles
	// make one.
	if err := s.Mkdir(ctx, "folder"); err != nil {
		t.Errorf("mkdir: %v", err)
	}
	found := false
	for _, got := range *seen {
		if strings.HasPrefix(got, "PUT /cache/folder/?") {
			found = true
		}
	}
	if !found {
		t.Errorf("the folder's key is not written: %v", *seen)
	}
	for _, got := range *seen {
		if strings.Contains(got, "docs/") && strings.HasPrefix(got, "PUT") {
			t.Errorf("a listing was written: %q", got)
		}
	}
}

// A bucket is in the host name of an endpoint that does not ask for the
// path style, as the clouds' endpoints have it.
func TestS3VirtualHost(t *testing.T) {
	s, err := NewS3(S3Config{
		Endpoint: "https://oss-cn-hangzhou.aliyuncs.com", Bucket: "cache",
		AccessKey: "AK", SecretKey: "SK",
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	req, err := s.request(context.Background(), http.MethodGet, "dir/a b.txt", nil, emptySHA, nil)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if req.URL.Host != "cache.oss-cn-hangzhou.aliyuncs.com" {
		t.Errorf("host %q", req.URL.Host)
	}
	if got := req.URL.EscapedPath(); got != "/dir/a%20b.txt" {
		t.Errorf("path %q", got)
	}
	if !strings.Contains(req.Header.Get("Authorization"), "SignedHeaders=host;x-amz-content-sha256;x-amz-date") {
		t.Errorf("authorization %q", req.Header.Get("Authorization"))
	}
}

// A path-style endpoint puts the bucket in the path, as MinIO wants it.
func TestS3PathStyle(t *testing.T) {
	srv, seen := s3Server(t, true)
	s, err := NewS3(S3Config{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "cache",
		AccessKey: "AK", SecretKey: "SK", PathStyle: true,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	if _, err := s.List(context.Background(), "backups"); err != nil {
		t.Fatalf("%v", err)
	}
	if got := (*seen)[0]; !strings.HasPrefix(got, "GET /cache/?") || !strings.Contains(got, "prefix=backups%2F") {
		t.Errorf("the listing went to %q", got)
	}
}

// s3Parts is what the tests' multipart server saw: the requests in order,
// the parts with their sizes, the parts the upload was completed with, and
// whether it was aborted.
type s3Parts struct {
	mu        sync.Mutex
	order     []string
	sizes     []int64
	completed []completePart
	aborted   bool
}

// s3PartServer answers the parts of a multipart upload, and fails the part
// failPart when it is not zero.
func s3PartServer(t *testing.T, seen *s3Parts, failPart int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AK/") {
			t.Errorf("%s %s: not signed", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && q.Has("uploads"):
			seen.mu.Lock()
			seen.order = append(seen.order, "open")
			seen.mu.Unlock()
			io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<InitiateMultipartUploadResult><Bucket>cache</Bucket><Key>big.bin</Key><UploadId>up-1</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPut && q.Get("partNumber") != "":
			n, _ := io.Copy(io.Discard, r.Body)
			num, err := strconv.Atoi(q.Get("partNumber"))
			if err != nil {
				t.Errorf("part number %q", q.Get("partNumber"))
			}
			seen.mu.Lock()
			seen.order = append(seen.order, fmt.Sprintf("part %d", num))
			seen.sizes = append(seen.sizes, n)
			seen.mu.Unlock()
			if num == failPart {
				http.Error(w, "the part failed", http.StatusInternalServerError)
				return
			}
			w.Header().Set("ETag", fmt.Sprintf("%q", "etag-"+strconv.Itoa(num)))
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && q.Get("uploadId") != "":
			var body completeUpload
			if err := xml.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("the complete body: %v", err)
			}
			seen.mu.Lock()
			seen.order = append(seen.order, "complete")
			seen.completed = body.Parts
			seen.mu.Unlock()
			io.WriteString(w, `<CompleteMultipartUploadResult><ETag>"whole"</ETag></CompleteMultipartUploadResult>`)
		case r.Method == http.MethodDelete && q.Get("uploadId") != "":
			seen.mu.Lock()
			seen.order = append(seen.order, "abort")
			seen.aborted = true
			seen.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// An object above the part size goes up in parts: the upload is opened,
// each part sent with its own number, and the parts completed in order,
// with the ETags the server gave them.
func TestS3PutParts(t *testing.T) {
	seen := &s3Parts{}
	srv := s3PartServer(t, seen, 0)
	s, err := NewS3(S3Config{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "cache",
		AccessKey: "AK", SecretKey: "SK", PathStyle: true,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	s.partAbove = 1
	s.partSize = 5 << 20

	data := bytes.Repeat([]byte("x"), 12<<20)
	var mu sync.Mutex
	var top int64
	err = s.Put(context.Background(), "big.bin", bytes.NewReader(data), int64(len(data)), "application/octet-stream", func(done int64) {
		mu.Lock()
		top = max(top, done)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	mu.Lock()
	got := top
	mu.Unlock()
	if got != int64(len(data)) {
		t.Errorf("progress stopped at %d, of %d", got, len(data))
	}

	seen.mu.Lock()
	defer seen.mu.Unlock()
	if want := []int64{5 << 20, 5 << 20, 2 << 20}; fmt.Sprint(seen.sizes) != fmt.Sprint(want) {
		t.Errorf("the parts were %v, want %v", seen.sizes, want)
	}
	if len(seen.order) != 5 || seen.order[0] != "open" || seen.order[4] != "complete" {
		t.Errorf("the requests were %v", seen.order)
	}
	if len(seen.completed) != 3 {
		t.Fatalf("the upload was completed with %d parts", len(seen.completed))
	}
	for i, p := range seen.completed {
		if p.Number != i+1 || p.ETag != fmt.Sprintf("%q", "etag-"+strconv.Itoa(i+1)) {
			t.Errorf("part %d of the completion is %+v", i+1, p)
		}
	}
	if seen.aborted {
		t.Error("a good upload was aborted")
	}
}

// A part that fails aborts the upload, so the server drops what it holds.
func TestS3PutPartsAborts(t *testing.T) {
	seen := &s3Parts{}
	srv := s3PartServer(t, seen, 2)
	s, err := NewS3(S3Config{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "cache",
		AccessKey: "AK", SecretKey: "SK", PathStyle: true,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	s.partAbove = 1
	s.partSize = 5 << 20

	data := bytes.Repeat([]byte("x"), 12<<20)
	if err := s.Put(context.Background(), "big.bin", bytes.NewReader(data), int64(len(data)), "", nil); err == nil {
		t.Fatal("the failed part was not reported")
	}
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if !seen.aborted {
		t.Error("the upload was not aborted")
	}
	for _, got := range seen.order {
		if got == "complete" {
			t.Error("a failed upload was completed")
		}
	}
}

// A request stops when its context is cancelled: the panel's stop button
// calls cancel, and the request must let go of the server.
func TestS3Cancel(t *testing.T) {
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	s, err := NewS3(S3Config{Endpoint: srv.URL, Bucket: "cache", AccessKey: "AK", SecretKey: "SK", PathStyle: true})
	if err != nil {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-started
		cancel()
	}()
	if err := s.Put(ctx, "big.bin", strings.NewReader("hello"), 5, "", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("the cancelled request ended with %v", err)
	}
}

// The transfer's own context says how long it may take: one that allows
// more than the configured timeout still finishes, and a call with no
// deadline of its own gets the configured one.
func TestS3RequestDeadlines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	s, err := NewS3(S3Config{
		Endpoint: srv.URL, Bucket: "cache", AccessKey: "AK", SecretKey: "SK",
		PathStyle: true, Timeout: 30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Put(ctx, "slow.bin", strings.NewReader("hello"), 5, "", nil); err != nil {
		t.Errorf("a transfer its context allows was cut off: %v", err)
	}
	if err := s.Put(context.Background(), "slow.bin", strings.NewReader("hello"), 5, "", nil); err == nil {
		t.Error("a call with no deadline was not bounded")
	}
}
