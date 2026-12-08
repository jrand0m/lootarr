// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"bytes"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

func randomBody(n int, seed int64) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

// holder is a and b sharing movies with fallback fb; a has the movie with
// the given files imported, b wants it.
type holder struct {
	h     *fedtest.Harness
	a, b  *fedtest.Node
	movie domain.ItemRef // on b
	files map[string][]byte
	paths []string // on a
}

func newHolder(t *testing.T, fb config.PeerFallback, files map[string][]byte) *holder {
	h := fedtest.New(t)
	h.Node("a")
	h.Node("b")
	h.Link("a", "b", domain.KindMovie)
	h.FallBack(fb)
	h.Start()
	a, b := h.N("a"), h.N("b")
	m, _, err := a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	if err != nil {
		t.Fatal(err)
	}
	hd := &holder{h: h, a: a, b: b, files: files}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		hd.paths = append(hd.paths, a.Have(m.Ref(), "Movies/The Matrix (1999)/"+name, files[name]))
	}
	h.Advance(5 * time.Second)
	a.Lib.ResetCalls()
	bm, ok := b.Lib.Movies().ByTMDB(603)
	if !ok {
		t.Fatal("the movie did not reach b")
	}
	hd.movie = bm.Ref()
	return hd
}

// pollUntilDone polls b until its peer download completes (at most rounds polls).
func (hd *holder) pollUntilDone(t *testing.T, rounds int) {
	t.Helper()
	for i := 0; i < rounds; i++ {
		hd.h.Advance(time.Second) // the peer API's request pace refills
		hd.b.Poll()
		if list := hd.b.PeerDownloads(); len(list) == 1 && list[0].State == domain.StateCompleted {
			return
		}
	}
	t.Fatalf("not completed after %d polls: %+v", rounds, hd.b.PeerDownloads())
}

// sameLibraryFiles checks b imported exactly a's files.
func (hd *holder) sameLibraryFiles(t *testing.T) {
	t.Helper()
	files, _ := hd.b.Files.FilesOf(bg, hd.movie)
	if len(files) != len(hd.files) {
		t.Fatalf("b has %d files, want %d", len(files), len(hd.files))
	}
	for _, f := range files {
		got, _ := os.ReadFile(f.Path)
		if !bytes.Equal(got, hd.files[filepath.Base(f.Path)]) {
			t.Fatalf("%s differs", f.Path)
		}
	}
}

var automatic = config.PeerFallback{Stalled: "automatic", NotFound: "manual", AfterMisses: 3}

func TestStalledFallsBackToPeer(t *testing.T) {
	hd := newHolder(t, automatic, map[string][]byte{"The Matrix (1999).mkv": randomBody(3<<20, 1), "en.srt": randomBody(2000, 2)})
	dead := hd.b.Dead(hd.movie)
	hd.pollUntilDone(t, 5)
	if n := hd.b.ImportFinished(); n != 1 {
		t.Fatalf("imported %d peer downloads", n)
	}
	hd.sameLibraryFiles(t)
	removed := hd.b.Queue.Removed()
	if len(removed) != 1 || removed[0] != (fedtest.Removal{ID: dead, Cause: "peer_fallback", DeleteFiles: true, Blocklist: true}) {
		t.Fatalf("removed %+v", removed)
	}
	if s := hd.b.Lib.Searched(); len(s) != 0 {
		t.Fatalf("searched again: %v", s)
	}
}

func TestNotFoundOffer(t *testing.T) {
	hd := newHolder(t, automatic, map[string][]byte{"m.mkv": randomBody(1<<20, 3)})
	hd.b.Misses().Set(hd.movie, 3)
	missed := func() {
		_, _ = hd.b.Bus.Publish(domain.Event{Type: domain.EvSearchCompleted, Kind: domain.KindMovie,
			Items: []domain.EventItem{{Ref: hd.movie}}, Data: domain.SearchEventData{Origin: domain.OriginAutomatic}})
		hd.h.Advance(time.Second)
	}
	missed() // a is still computing its checksums
	missed()
	offers, _ := hd.b.Store.Offers(bg, "movie:tmdb:603")
	if len(offers) != 1 || offers[0].Peer != "a" || offers[0].Reason != "not-found" {
		t.Fatalf("offers %+v", offers)
	}
	if len(hd.b.PeerDownloads()) != 0 {
		t.Fatal("a manual policy started a transfer")
	}
	if err := hd.b.Service.AcceptOffer(bg, "movie:tmdb:603", "", "a"); err != nil {
		t.Fatal(err)
	}
	hd.pollUntilDone(t, 3)
	hd.b.ImportFinished()
	hd.sameLibraryFiles(t)
}

func TestTransferResumes(t *testing.T) {
	const size = 64 << 20
	hd := newHolder(t, automatic, map[string][]byte{"m.mkv": randomBody(size, 4)})
	hd.b.Dead(hd.movie)
	hd.h.CutRanges(3<<20, 5<<20, 1<<20)
	hd.pollUntilDone(t, 10)
	hd.b.ImportFinished()
	hd.sameLibraryFiles(t)
	resent := hd.h.RangeBytes() - size
	t.Logf("re-sent %d bytes of %d after 3 cuts", resent, size)
	if resent < 0 || resent*100 > size {
		t.Fatalf("re-sent %d bytes, more than 1 %%", resent)
	}
}

func TestChecksumMismatchRetries(t *testing.T) {
	hd := newHolder(t, automatic, map[string][]byte{"m.mkv": randomBody(1<<20, 5)})
	hd.b.Dead(hd.movie)
	hd.h.CorruptNextRange()
	hd.pollUntilDone(t, 5)
	hd.b.ImportFinished()
	hd.sameLibraryFiles(t)
	if got := hd.h.RangeBytes(); got != 2<<20 {
		t.Fatalf("received %d bytes; the corrupted file must be fetched exactly twice", got)
	}
}

func TestSourceFilesUntouched(t *testing.T) {
	files := map[string][]byte{"m.mkv": randomBody(2<<20, 6), "en.srt": randomBody(100, 7)}
	hd := newHolder(t, automatic, files)
	before := map[string]os.FileInfo{}
	for _, p := range hd.paths {
		before[p], _ = os.Stat(p)
	}
	hd.b.Dead(hd.movie)
	hd.pollUntilDone(t, 5)
	hd.b.ImportFinished()
	for _, p := range hd.paths {
		after, err := os.Stat(p)
		got, _ := os.ReadFile(p)
		if err != nil || after.Size() != before[p].Size() || !after.ModTime().Equal(before[p].ModTime()) || !bytes.Equal(got, files[filepath.Base(p)]) {
			t.Fatalf("%s changed on the serving node", p)
		}
	}
	for _, c := range hd.a.Lib.Calls() {
		t.Fatalf("the serving library was written: %+v", c)
	}
	if len(hd.a.Queue.Removed()) != 0 {
		t.Fatal("the serving node removed a download")
	}
}

func TestDiskFullCleansUp(t *testing.T) {
	hd := newHolder(t, automatic, map[string][]byte{"m.mkv": randomBody(4<<20, 8)})
	hd.b.DiskFull(1 << 20)
	hd.b.Dead(hd.movie)
	var last []domainSnapshot
	for i := 0; i < 5 && (len(last) == 0 || last[0].State != domain.StateFailed); i++ {
		hd.h.Advance(time.Second)
		hd.b.Poll()
		last = snapshots(hd.b)
	}
	if len(last) != 1 || last[0].State != domain.StateFailed || last[0].Error == "" {
		t.Fatalf("peer downloads %+v", last)
	}
	if _, err := os.Stat(last[0].ContentPath); !os.IsNotExist(err) {
		t.Fatal("the partial files are still there")
	}
	if len(hd.b.Queue.Removed()) != 0 {
		t.Fatal("the dead download was removed although nothing was imported")
	}
}

type domainSnapshot struct {
	State       domain.DownloadState
	Error       string
	ContentPath string
}

func snapshots(n *fedtest.Node) []domainSnapshot {
	var out []domainSnapshot
	for _, s := range n.PeerDownloads() {
		out = append(out, domainSnapshot{State: s.State, Error: s.Error, ContentPath: s.ContentPath})
	}
	return out
}
