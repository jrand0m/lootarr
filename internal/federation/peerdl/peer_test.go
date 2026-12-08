// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// testFile is one file a fake peer serves.
type testFile struct {
	name string
	data []byte
}

func randomFile(name string, size int, seed int64) testFile {
	b := make([]byte, size)
	rand.New(rand.NewSource(seed)).Read(b)
	return testFile{name: name, data: b}
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// fakePeer serves a manifest and ranged reads like a peer node, and can cut a
// response short, corrupt one, or change its files.
type fakePeer struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	files    []testFile
	etag     string
	cuts     []int    // bytes to deliver before dropping the next range responses
	corrupt  int      // how many complete file deliveries get one byte flipped
	status   int      // when set, every request answers it
	ranges   []string // Range headers seen
	etags    []string // etag query values seen on file reads
	served   int64    // body bytes written
	auth     []string
	manifest int
	swapAt   int // at the n-th range request, swap runs first
	swap     func(p *fakePeer)
	stale    bool // every ranged read answers 412
}

func newPeer(t *testing.T, files ...testFile) *fakePeer {
	p := &fakePeer{t: t, files: files, etag: "e1"}
	p.srv = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakePeer) source() *HTTPSource {
	return NewHTTPSource(p.srv.Client(), p.srv.URL, "me", "tok", "movie:imdb:tt1", "")
}

func (p *fakePeer) set(mut func(p *fakePeer)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	mut(p)
}

func (p *fakePeer) handle(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.auth = append(p.auth, r.Header.Get("X-Lootarr-Node")+"|"+r.Header.Get("Authorization"))
	status := p.status
	p.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/manifest"):
		p.serveManifest(w)
	case strings.Contains(r.URL.Path, "/files/"):
		p.serveRange(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *fakePeer) serveManifest(w http.ResponseWriter) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.manifest++
	type file struct {
		Index  int    `json:"index"`
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	}
	out := struct {
		Item    string `json:"item"`
		Release string `json:"release"`
		ETag    string `json:"etag"`
		Files   []file `json:"files"`
	}{Item: "movie:imdb:tt1", Release: "Example (2021)", ETag: p.etag}
	for i, f := range p.files {
		out.Files = append(out.Files, file{i, f.name, int64(len(f.data)), sum(f.data)})
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (p *fakePeer) serveRange(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	idx, _ := strconv.Atoi(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
	p.ranges = append(p.ranges, r.Header.Get("Range"))
	p.etags = append(p.etags, r.URL.Query().Get("etag"))
	if p.swap != nil && len(p.ranges) == p.swapAt {
		p.swap(p)
	}
	if p.stale || r.URL.Query().Get("etag") != p.etag {
		p.mu.Unlock()
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	var a, b int
	_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &a, &b)
	data := p.files[idx].data
	b = min(b, len(data)-1)
	body := append([]byte(nil), data[a:b+1]...)
	if p.corrupt > 0 && b == len(data)-1 {
		p.corrupt--
		body[len(body)-1] ^= 0xff
	}
	cut := -1
	if len(p.cuts) > 0 {
		cut, p.cuts = p.cuts[0], p.cuts[1:]
	}
	p.mu.Unlock()

	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", a, b, len(data)))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusPartialContent)
	if cut >= 0 && cut < len(body) {
		body = body[:cut]
	}
	_, _ = w.Write(body)
	p.mu.Lock()
	p.served += int64(len(body))
	p.mu.Unlock()
	if cut >= 0 && cut < int(b-a+1) {
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
}

func (p *fakePeer) rangeHeaders() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.ranges...)
}

func (p *fakePeer) bytesServed() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.served
}

func totalSize(files []testFile) int {
	n := 0
	for _, f := range files {
		n += len(f.data)
	}
	return n
}

func sameBytes(t *testing.T, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("content differs (%d bytes, want %d)", len(got), len(want))
	}
}
