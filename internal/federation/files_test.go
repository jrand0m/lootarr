// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/tv"
)

// virtualClock sleeps without waiting and adds up the time slept; with
// hold set, a sleep blocks until release is closed.
type virtualClock struct {
	mu      sync.Mutex
	now     time.Time
	slept   time.Duration
	hold    bool
	sleeper chan struct{} // closed when a sleep begins under hold
	release chan struct{}
}

func newVirtualClock() *virtualClock {
	return &virtualClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC), sleeper: make(chan struct{}), release: make(chan struct{})}
}

func (c *virtualClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *virtualClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	hold := c.hold
	c.mu.Unlock()
	if hold {
		select {
		case <-c.sleeper:
		default:
			close(c.sleeper)
		}
		select {
		case <-c.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now, c.slept = c.now.Add(d), c.slept+d
	return nil
}

func (c *virtualClock) total() time.Duration { c.mu.Lock(); defer c.mu.Unlock(); return c.slept }

// server is node sa serving its files to peer ee, which shares movies, TV
// and music with it.
type server struct {
	*node
	files *fedtest.Files
	root  string
	clock *virtualClock
}

func newServer(t *testing.T, tweak func(*config.Federation)) *server {
	t.Helper()
	sv := &server{node: newNode(t, tweak), files: fedtest.NewFiles(), root: t.TempDir(), clock: newVirtualClock()}
	sv.deps = func(d *federation.Deps) {
		d.Library, d.TransferClock = sv.files, sv.clock
		d.Roots = func(domain.MediaKind) []string { return []string{sv.root} }
	}
	sv.start()
	return sv
}

// put writes a library file of item under the root folder.
func (sv *server) put(item domain.ItemRef, rel string, body []byte) string {
	sv.t.Helper()
	p := filepath.Join(sv.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		sv.t.Fatal(err)
	}
	writeAt(sv.t, p, body, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	sv.files.Add(item, p, "bluray-1080p")
	return p
}

func writeAt(t *testing.T, p string, body []byte, mtime time.Time) {
	t.Helper()
	if err := os.WriteFile(p, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func (sv *server) get(path string, header http.Header) *httptest.ResponseRecorder {
	sv.t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		r.Header[k] = v
	}
	r.Header.Set(federation.HeaderNode, "ee")
	r.Header.Set("Authorization", "Bearer t")
	w := httptest.NewRecorder()
	sv.s.Handler().ServeHTTP(w, r)
	return w
}

func itemPath(key string) string { return "/federation/v1/items/" + url.PathEscape(key) }

// manifest asks until the checksums are ready.
func (sv *server) manifest(key, unit string) peerdl.Manifest {
	sv.t.Helper()
	path := itemPath(key) + "/manifest?" + url.Values{"unit": {unit}}.Encode()
	w := sv.get(path, nil)
	if w.Code == http.StatusAccepted {
		if w.Header().Get("Retry-After") == "" {
			sv.t.Fatal("preparing without Retry-After")
		}
		sv.s.Settle()
		w = sv.get(path, nil)
	}
	if w.Code != http.StatusOK {
		sv.t.Fatalf("manifest %s %q: %d %s", key, unit, w.Code, w.Body)
	}
	var m peerdl.Manifest
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		sv.t.Fatal(err)
	}
	return m
}

func (sv *server) file(key, unit, etag string, index int, rangeHeader string) *httptest.ResponseRecorder {
	q := url.Values{"unit": {unit}, "etag": {etag}}.Encode()
	h := http.Header{}
	if rangeHeader != "" {
		h.Set("Range", rangeHeader)
	}
	return sv.get(itemPath(key)+"/files/"+strconv.Itoa(index)+"?"+q, h)
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func names(m peerdl.Manifest) []string {
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Name)
	}
	return out
}

func (sv *server) addMovie(tmdb int64) domain.Movie {
	sv.t.Helper()
	m, _, err := sv.lib.Movies().Add(bg, movies.AddRequest{TMDBID: tmdb})
	if err != nil {
		sv.t.Fatal(err)
	}
	sv.deliver()
	return m
}

func TestManifestPerUnit(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	sv.put(m.Ref(), "Movies/The Matrix (1999)/The Matrix (1999).mkv", []byte("movie body"))
	sv.put(m.Ref(), "Movies/The Matrix (1999)/Subs/en.srt", []byte("subs"))
	sv.lib.KnowSeries(1399, map[int]int{1: 2})
	s, _, _ := sv.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	sv.lib.KnowArtist(artist, albumA)
	ar, _, _ := sv.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	sv.deliver()
	eps, _ := sv.lib.TV().Episodes(bg, s.ID)
	sv.put(eps[1].Ref(), "TV/Show/Season 01/Show S01E02.mkv", []byte("episode two"))
	albums, _ := sv.lib.Music().Albums(bg, ar.ID)
	sv.put(albums[0].Ref(), "Music/Artist/Album/CD1/01 - One.flac", []byte("track one"))
	sv.put(albums[0].Ref(), "Music/Artist/Album/CD2/01 - Two.flac", []byte("track two"))

	mv := sv.manifest("movie:tmdb:603", "")
	if !slices.Equal(names(mv), []string{"The Matrix (1999).mkv", "Subs/en.srt"}) || mv.Files[0].SHA256 != sha([]byte("movie body")) ||
		mv.Files[0].Size != 10 || mv.Files[1].Index != 1 || mv.ETag == "" || mv.Quality != "bluray-1080p" || mv.Item != "movie:tmdb:603" {
		t.Fatalf("movie manifest %+v", mv)
	}
	if ep := sv.manifest("tv:tmdb:1399", "S01E02"); !slices.Equal(names(ep), []string{"Show S01E02.mkv"}) || ep.Unit != "S01E02" {
		t.Fatalf("episode manifest %+v", ep)
	}
	if pack := sv.manifest("tv:tmdb:1399", "S01"); !slices.Equal(names(pack), []string{"Show S01E02.mkv"}) {
		t.Fatalf("season manifest %+v", pack)
	}
	if al := sv.manifest("music:mb:"+artist, albumA); !slices.Equal(names(al), []string{"CD1/01 - One.flac", "CD2/01 - Two.flac"}) {
		t.Fatalf("album manifest %+v", al)
	}
	for _, unit := range []string{"S01E01", "S09"} {
		if w := sv.get(itemPath("tv:tmdb:1399")+"/manifest?unit="+unit, nil); w.Code != http.StatusNotFound {
			t.Fatalf("unit %s without files: %d", unit, w.Code)
		}
	}
	if w := sv.get(itemPath("movie:tmdb:604")+"/manifest", nil); w.Code != http.StatusNotFound {
		t.Fatalf("unknown item: %d", w.Code)
	}
}

func TestFilesAreServedInRangesUntilTheyChange(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	body := []byte("0123456789abcdef")
	p := sv.put(m.Ref(), "Movies/M/m.mkv", body)
	before, _ := os.Stat(p)
	man := sv.manifest("movie:tmdb:603", "")

	w := sv.file("movie:tmdb:603", "", man.ETag, 0, "bytes=2-5")
	if w.Code != http.StatusPartialContent || w.Body.String() != "2345" {
		t.Fatalf("range: %d %q", w.Code, w.Body)
	}
	if w := sv.file("movie:tmdb:603", "", man.ETag, 1, ""); w.Code != http.StatusNotFound {
		t.Fatalf("index past the list: %d", w.Code)
	}
	after, _ := os.Stat(p)
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("serving touched the source file")
	}

	writeAt(t, p, []byte("upgraded body"), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if w := sv.file("movie:tmdb:603", "", man.ETag, 0, "bytes=0-3"); w.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale etag: %d", w.Code)
	}
	if next := sv.manifest("movie:tmdb:603", ""); next.ETag == man.ETag {
		t.Fatal("the etag did not change with the file")
	}
}

func TestOnlyConfinedRegularFilesAreServed(t *testing.T) {
	sv := newServer(t, nil)
	outside := filepath.Join(t.TempDir(), "secret.mkv")
	writeAt(t, outside, []byte("not in a root folder"), time.Now())

	m := sv.addMovie(603)
	sv.files.Add(m.Ref(), outside, "bluray-1080p")
	if w := sv.get(itemPath("movie:tmdb:603")+"/manifest", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a file outside the root folders: %d", w.Code)
	}

	m2 := sv.addMovie(604)
	link := filepath.Join(sv.root, "Movies", "link.mkv")
	_ = os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	sv.files.Add(m2.Ref(), link, "bluray-1080p")
	if w := sv.get(itemPath("movie:tmdb:604")+"/manifest", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a symlink: %d", w.Code)
	}
}

func TestFilesOfKindsNotSharedAreRefused(t *testing.T) {
	sv := newServer(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Kinds = []domain.MediaKind{domain.KindMusic}
		c.Peers["ee"] = p
	})
	if w := sv.get(itemPath("movie:tmdb:603")+"/manifest", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("movie manifest for a music-only peer: %d", w.Code)
	}
	if w := sv.file("movie:tmdb:603", "", "x", 0, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("movie file for a music-only peer: %d", w.Code)
	}
	if w := sv.get(itemPath("nonsense")+"/manifest", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("malformed key: %d", w.Code)
	}
}

func TestUploadsAreBoundedInNumberAndRate(t *testing.T) {
	sv := newServer(t, func(c *config.Federation) { c.Transfers.MaxUploads, c.Transfers.UploadLimit = 1, 256<<10 })
	m := sv.addMovie(603)
	body := make([]byte, 1<<20)
	sv.put(m.Ref(), "Movies/M/m.mkv", body)
	man := sv.manifest("movie:tmdb:603", "")

	if w := sv.file("movie:tmdb:603", "", man.ETag, 0, ""); w.Code != http.StatusOK || w.Body.Len() != len(body) {
		t.Fatalf("full read: %d %d", w.Code, w.Body.Len())
	}
	if got := sv.clock.total(); got < 2900*time.Millisecond || got > 3100*time.Millisecond {
		t.Fatalf("1 MiB at 256 KiB/s waited %v, want about 3s after the first second's burst", got)
	}

	sv.clock.mu.Lock()
	sv.clock.hold = true
	sv.clock.mu.Unlock()
	done := make(chan int)
	go func() { done <- sv.file("movie:tmdb:603", "", man.ETag, 0, "").Code }()
	<-sv.clock.sleeper // the first upload holds the only slot
	w := sv.file("movie:tmdb:603", "", man.ETag, 0, "bytes=0-9")
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		t.Fatalf("second upload while the slot is taken: %d", w.Code)
	}
	close(sv.clock.release)
	if code := <-done; code != http.StatusOK {
		t.Fatalf("held upload ended with %d", code)
	}
	if w := sv.file("movie:tmdb:603", "", man.ETag, 0, "bytes=0-9"); w.Code != http.StatusPartialContent {
		t.Fatalf("after the slot was freed: %d", w.Code)
	}
	_, _ = io.Copy(io.Discard, w.Body)
}

func TestFilesOnStorageThatIsAwayAreAskedForLater(t *testing.T) {
	sv := newServer(t, nil)
	m := sv.addMovie(603)
	p := sv.put(m.Ref(), "The Matrix (1999)/a.mkv", []byte("film"))
	man := sv.manifest(movieKey, "")
	gone, known := true, true
	away := testkit.TakeAway(&gone, sv.root, domain.KindMovie)
	deps := sv.deps
	sv.deps = func(d *federation.Deps) {
		deps(d)
		d.Storage = func(k domain.MediaKind, paths ...string) error {
			if !known {
				return nil
			}
			return away(k, paths...)
		}
		d.Confirm = func(_ context.Context, k domain.MediaKind, paths ...string) error { return away(k, paths...) }
	}
	sv.s.Stop()
	sv.start()
	later := func(w *httptest.ResponseRecorder, when string) {
		t.Helper()
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || strings.Contains(w.Body.String(), sv.root) {
			t.Fatalf("%s: %d %s", when, w.Code, w.Body)
		}
	}
	later(sv.get(itemPath(movieKey)+"/manifest", nil), "manifest")
	later(sv.file(movieKey, "", man.ETag, 0, ""), "file")
	known = false // lost since the last check
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	later(sv.get(itemPath(movieKey)+"/manifest", nil), "manifest, just lost")
	gone = false
	if w := sv.get(itemPath(movieKey)+"/manifest", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a file that is really gone: %d", w.Code)
	}
}
