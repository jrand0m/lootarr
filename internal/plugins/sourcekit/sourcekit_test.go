// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package sourcekit

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugin/conformance"
)

// fakeService is a source protocol server with one album of two files.
type fakeService struct {
	srv  *httptest.Server
	mu   sync.Mutex
	auth []string
	fail bool
}

func newService(t *testing.T) *fakeService {
	f := &fakeService{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeService) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.auth = append(f.auth, r.Header.Get("Authorization")+r.Header.Get("Cookie"))
	fail := f.fail
	f.mu.Unlock()
	switch {
	case fail:
		w.WriteHeader(http.StatusUnauthorized)
	case r.URL.Path == "/search":
		_, _ = w.Write([]byte(`{"items":[{"id":"alb1","artist":"Example Artist","album":"First Album","year":2020,"format":"flac",
			"bitDepth":24,"tracks":["01 Opening.flac","02 Closing.flac"],"size":4096,"url":"https://site.invalid/a"}]}`))
	case r.URL.Path == "/items/alb1/files":
		_, _ = w.Write([]byte(`{"files":[{"name":"01 Opening.flac","url":"` + f.srv.URL + `/f/1","size":3},
			{"name":"../02 Closing.flac","url":"` + f.srv.URL + `/f/2","size":3}]}`))
	case r.URL.Path == "/items/empty/files":
		_, _ = w.Write([]byte(`{"files":[]}`))
	case strings.HasPrefix(r.URL.Path, "/f/"):
		_, _ = w.Write([]byte("abc"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newSource(t *testing.T, f *fakeService) *Source {
	t.Helper()
	site := HTTPSite{Base: f.srv.URL, Token: "tok", Format: "flac", HTTP: http.DefaultClient, Name: "Example"}
	s, err := New(plugin.Instance{Key: "camp", Name: "Camp", PluginID: "x"}, site, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func musicReq() domain.SearchRequest {
	return domain.SearchRequest{Kind: domain.KindMusic, Mode: domain.SearchMusic, Text: "Example Artist First Album",
		IDs: map[string]string{"artist": "Example Artist", "album": "First Album"}}
}

func TestSourceIsAnIndexerAndADownloader(t *testing.T) {
	f := newService(t)
	s := newSource(t, f)
	if caps, err := s.Caps(context.Background()); err != nil || caps.Modes[0] != domain.SearchMusic {
		t.Fatalf("caps %v %v", caps, err)
	}
	if rels, cur, err := s.Feed(context.Background(), domain.KindMusic, "c"); rels != nil || cur != "c" || err != nil {
		t.Fatal("a source has no feed")
	}
	rels, _ := s.Search(context.Background(), musicReq())
	r := rels[0]
	if r.Title != "Example Artist - First Album (2020) [FLAC 24bit]" || r.Protocol != domain.ProtoSource || r.ID != "camp:alb1" ||
		len(r.FileList) != 2 || !s.Owns(r) || s.CategoryFor(domain.KindMusic) != "camp" {
		t.Fatalf("%+v", r)
	}
	if f.auth[0] != "Bearer tok" {
		t.Fatalf("auth %q", f.auth[0])
	}
	if rels, _ := s.Search(context.Background(), domain.SearchRequest{Kind: domain.KindMovie}); rels != nil {
		t.Fatal("movies are not searched on a source")
	}
	p, _ := s.Resolve(context.Background(), r)
	conformance.Downloader(t, s, plugin.AddRequest{Payload: p, Category: "camp"})
}

func waitState(t *testing.T, s *Source, id string) plugin.Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, _ := s.List(context.Background(), nil)
		for _, sn := range list {
			if sn.DownloadID == id && sn.State != domain.StateDownloading {
				return sn
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("fetch did not finish")
	return plugin.Snapshot{}
}

func TestAddFetchesEveryFileIntoTheAlbumFolder(t *testing.T) {
	f := newService(t)
	s := newSource(t, f)
	id, err := s.Add(context.Background(), plugin.AddRequest{Payload: plugin.Payload{Kind: "source", URL: "alb1", Name: "A - B/C"}, Category: "camp"})
	if err != nil {
		t.Fatal(err)
	}
	sn := waitState(t, s, id)
	if sn.State != domain.StateCompleted || sn.Progress != 1 || sn.Size != 6 || filepath.Base(sn.ContentPath) != "A - B-C" {
		t.Fatalf("%+v", sn)
	}
	for _, name := range []string{"01 Opening.flac", ".-02 Closing.flac"} {
		if b, err := os.ReadFile(filepath.Join(sn.ContentPath, name)); err != nil || string(b) != "abc" {
			t.Fatalf("%s: %q %v", name, b, err)
		}
	}
	if list, _ := s.List(context.Background(), []string{"other"}); len(list) != 0 {
		t.Fatal("category filter")
	}
	if err := s.Remove(context.Background(), id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sn.ContentPath); !os.IsNotExist(err) {
		t.Fatal("folder removed")
	}
}

func TestFailuresAreReported(t *testing.T) {
	f := newService(t)
	s := newSource(t, f)
	id, _ := s.Add(context.Background(), plugin.AddRequest{Payload: plugin.Payload{Kind: "source", URL: "empty", Name: "x"}})
	if sn := waitState(t, s, id); sn.State != domain.StateFailed || sn.Error == "" {
		t.Fatalf("%+v", sn)
	}
	if _, err := s.Add(context.Background(), plugin.AddRequest{Payload: plugin.Payload{Kind: "torrent", URL: "m"}}); err == nil {
		t.Fatal("a source fetches only its own releases")
	}
	if _, err := s.Resolve(context.Background(), domain.Release{}); err == nil {
		t.Fatal("no item")
	}
	f.fail = true
	if err := s.Test(context.Background()); plugin.ClassOf(err) != plugin.ClassAuth {
		t.Fatalf("auth failure: %v", err)
	}
	if _, err := New(plugin.Instance{PluginID: "x"}, HTTPSite{}, ""); err == nil {
		t.Fatal("download dir required")
	}
	if _, err := ParseBase("x", "ftp://y"); err == nil {
		t.Fatal("bad base")
	}
	if Title(Item{Artist: "A", Album: "B", Format: "mp3", Bitrate: 320}) != "A - B [MP3 320kbps]" || safeName("..") != "." && safeName("") != "album" {
		t.Fatal("names")
	}
}

func TestFileOnAnotherHostGetsNoCredential(t *testing.T) {
	f := newService(t)
	other := newService(t)
	site := HTTPSite{Base: f.srv.URL, Cookie: "identity=x", HTTP: http.DefaultClient, Name: "Example"}
	body, err := site.Fetch(context.Background(), FileRef{URL: other.srv.URL + "/f/1"})
	if err != nil {
		t.Fatal(err)
	}
	body.Close()
	if other.auth[0] != "" {
		t.Fatalf("credential leaked to another host: %q", other.auth[0])
	}
	if _, err := site.Fetch(context.Background(), FileRef{URL: "file:///etc/passwd"}); err == nil {
		t.Fatal("non-http file address")
	}
	if _, err := site.Fetch(context.Background(), FileRef{URL: f.srv.URL + "/missing"}); err == nil {
		t.Fatal("404 file")
	}
}

func (s *Source) snap(t *testing.T, id string) plugin.Snapshot {
	t.Helper()
	list, _ := s.List(context.Background(), nil)
	for _, sn := range list {
		if sn.DownloadID == id {
			return sn
		}
	}
	t.Fatal("not listed")
	return plugin.Snapshot{}
}

func TestAFetchWaitsForItsFolder(t *testing.T) {
	f := newService(t)
	s := newSource(t, f)
	s.retryAfter = time.Hour
	parent := filepath.Dir(s.dir)
	s.dir = filepath.Join(parent, "mnt")
	if err := os.WriteFile(s.dir, nil, 0o600); err != nil { // not a folder: the disk fails the fetch
		t.Fatal(err)
	}
	id, _ := s.Add(context.Background(), plugin.AddRequest{Payload: plugin.Payload{Kind: "source", URL: "alb1", Name: "A"}})
	s.wg.Wait()
	if sn := s.snap(t, id); sn.State != domain.StateStalled || sn.Error == "" {
		t.Fatalf("%+v", sn)
	}
	if err := os.Remove(s.dir); err != nil {
		t.Fatal(err)
	}
	if sn := s.snap(t, id); sn.State != domain.StateStalled {
		t.Fatalf("too early: %+v", sn)
	}
	s.retryAfter = 0
	s.snap(t, id)
	s.wg.Wait()
	if sn := s.snap(t, id); sn.State != domain.StateCompleted || sn.Error != "" || sn.Size != 6 || sn.Downloaded != 6 {
		t.Fatalf("%+v", sn)
	}
}

func TestAFetchDoesNotGoOnUnderAnUnmountedFolder(t *testing.T) {
	s := newSource(t, newService(t))
	j := &job{folder: filepath.Join(s.dir, "A"), url: "alb1", made: true, got: map[string]bool{}}
	if err := s.fetch(j); !passes(err) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(j.folder); !os.IsNotExist(err) {
		t.Fatal("the folder was made again on the disk below")
	}
	if err := os.Mkdir(j.folder, 0o755); err != nil {
		t.Fatal(err)
	}
	j.got["01 Opening.flac"], j.done = true, 3
	for range 2 { // the second run finds everything done
		if err := s.fetch(j); err != nil || j.done != 6 {
			t.Fatalf("%v %d", err, j.done)
		}
	}
	if _, err := os.Stat(filepath.Join(j.folder, "01 Opening.flac")); !os.IsNotExist(err) {
		t.Fatal("a complete file was fetched again")
	}
}

func TestOnlyDiskTroubleThatMayPassIsWaitedFor(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{errors.New("the site is down"), false}, {onDisk(syscall.EIO), true}, {onDisk(syscall.ENOSPC), false}, {onDisk(syscall.EACCES), false},
	} {
		if passes(c.err) != c.want {
			t.Errorf("%v", c.err)
		}
	}
	if _, err := (diskWriter{failingWriter{}}).Write(nil); !passes(err) {
		t.Fatal(err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, syscall.EIO }

// brokenSite answers with files that end too early.
type brokenSite struct{ Site }

func (brokenSite) Fetch(context.Context, FileRef) (Body, error) {
	return io.NopCloser(io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(io.ErrUnexpectedEOF))), nil
}

func TestAFileThatEndsTooEarlyIsNotKept(t *testing.T) {
	s := newSource(t, newService(t))
	s.site = brokenSite{s.site}
	j := &job{folder: s.dir, got: map[string]bool{}}
	if err := s.fetchOne(j, FileRef{Name: "a.flac"}); !errors.Is(err, io.ErrUnexpectedEOF) || passes(err) || j.got["a.flac"] {
		t.Fatalf("%v %v", err, j.got)
	}
	if left, _ := os.ReadDir(s.dir); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestProgressOfAFetch(t *testing.T) {
	s := newSource(t, newService(t))
	for _, c := range []struct {
		state      domain.DownloadState
		done, size int64
		want       float64
	}{{domain.StateDownloading, 1, 4, 0.25}, {domain.StateDownloading, 0, 1, 0}, {domain.StateDownloading, 0, 0, 1}, {domain.StateFailed, 1, 4, 1}} {
		s.jobs = map[string]*job{"a": {id: "a", state: c.state, done: c.done, size: c.size}}
		if sn := s.snap(t, "a"); sn.Progress != c.want {
			t.Errorf("%+v: %v", c, sn.Progress)
		}
	}
}
