package objectstore

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// azureBlocks is what the tests' server saw: the blocks in the order they
// came, their sizes, the blocks the list committed, and the blobs written
// in one request.
type azureBlocks struct {
	mu       sync.Mutex
	ids      []string
	sizes    []int64
	commit   []string
	oneShots []int64
}

// azureServer answers the blocks and the list that commits them, and
// checks that the key signs every request.
func azureServer(t *testing.T, seen *azureBlocks) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "SharedKey acct:") {
			t.Errorf("%s %s: not signed", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		switch q.Get("comp") {
		case "block":
			id := q.Get("blockid")
			raw, err := base64.StdEncoding.DecodeString(id)
			if err != nil || len(raw) != 8 {
				t.Errorf("the block id %q is not eight digits", id)
			}
			n, _ := io.Copy(io.Discard, r.Body)
			seen.mu.Lock()
			seen.ids = append(seen.ids, id)
			seen.sizes = append(seen.sizes, n)
			seen.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case "blocklist":
			var body blockList
			if err := xml.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("the block list: %v", err)
			}
			if got := r.Header.Get("Content-Type"); got != "application/xml" {
				t.Errorf("the list's content type is %q", got)
			}
			if got := r.Header.Get("x-ms-blob-content-type"); got != "text/plain" {
				t.Errorf("the blob's content type is %q", got)
			}
			seen.mu.Lock()
			seen.commit = body.Latest
			seen.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case "":
			n, _ := io.Copy(io.Discard, r.Body)
			if got := r.Header.Get("x-ms-blob-type"); got != "BlockBlob" {
				t.Errorf("the blob's type is %q", got)
			}
			seen.mu.Lock()
			seen.oneShots = append(seen.oneShots, n)
			seen.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A blob above the block size goes up in blocks, which the list then
// commits in order, with the blob's content type.
func TestAzurePutBlocks(t *testing.T) {
	seen := &azureBlocks{}
	srv := azureServer(t, seen)
	a, err := NewAzure(AzureConfig{
		Endpoint: srv.URL, Container: "cache", Account: "acct",
		AccessKey: base64.StdEncoding.EncodeToString([]byte("secret")),
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	a.blockAbove = 1
	a.blockSize = 5 << 20

	data := bytes.Repeat([]byte("x"), 12<<20)
	var mu sync.Mutex
	var top int64
	err = a.Put(context.Background(), "big.bin", bytes.NewReader(data), int64(len(data)), "text/plain", func(done int64) {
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
		t.Errorf("the blocks were %v, want %v", seen.sizes, want)
	}
	if len(seen.commit) != 3 || len(seen.commit) != len(seen.ids) {
		t.Fatalf("the list committed %v, of the blocks %v", seen.commit, seen.ids)
	}
	for i := range seen.ids {
		if seen.commit[i] != seen.ids[i] {
			t.Errorf("block %d is %q in the list, %q in the upload", i+1, seen.commit[i], seen.ids[i])
		}
	}
	if len(seen.oneShots) != 0 {
		t.Errorf("a large blob was also written in one request: %v", seen.oneShots)
	}
}

// A blob under the block size keeps to one request, as before.
func TestAzurePutOne(t *testing.T) {
	seen := &azureBlocks{}
	srv := azureServer(t, seen)
	a, err := NewAzure(AzureConfig{
		Endpoint: srv.URL, Container: "cache", Account: "acct",
		AccessKey: base64.StdEncoding.EncodeToString([]byte("secret")),
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	if err := a.Put(context.Background(), "small.txt", strings.NewReader("hello"), 5, "text/plain", nil); err != nil {
		t.Fatalf("%v", err)
	}
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if len(seen.oneShots) != 1 || seen.oneShots[0] != 5 {
		t.Errorf("the blob was written as %v", seen.oneShots)
	}
	if len(seen.ids) != 0 {
		t.Errorf("a small blob went in blocks: %v", seen.ids)
	}
}

// The transfer's own context says how long it may take, as in the S3
// store: a slow blob under a context that allows it goes through, and a
// call with no deadline of its own gets the configured one.
func TestAzureRequestDeadlines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	a, err := NewAzure(AzureConfig{
		Endpoint: srv.URL, Container: "cache", Account: "acct",
		AccessKey: base64.StdEncoding.EncodeToString([]byte("secret")),
		Timeout:   30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Put(ctx, "slow.bin", strings.NewReader("hello"), 5, "", nil); err != nil {
		t.Errorf("a transfer its context allows was cut off: %v", err)
	}
	if err := a.Put(context.Background(), "slow.bin", strings.NewReader("hello"), 5, "", nil); err == nil {
		t.Error("a call with no deadline was not bounded")
	}
}
