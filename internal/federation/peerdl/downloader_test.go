// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type healthCalls struct {
	mu   sync.Mutex
	last error
	n    int
}

func (h *healthCalls) report(err error) { h.mu.Lock(); defer h.mu.Unlock(); h.last, h.n = err, h.n+1 }

func (h *healthCalls) get() (error, int) { h.mu.Lock(); defer h.mu.Unlock(); return h.last, h.n }

type dlRig struct {
	t      *testing.T
	repo   store.Federation
	dir    string
	peer   *fakePeer
	health *healthCalls
}

func newDLRig(t *testing.T, files ...testFile) *dlRig {
	return &dlRig{t: t, repo: testkit.Store(t).Federation(), dir: filepath.Join(t.TempDir(), "staging"), peer: newPeer(t, files...),
		health: &healthCalls{}}
}

func (r *dlRig) downloader() *Downloader {
	d := NewDownloader(DownloaderConfig{Repo: r.repo, Dir: r.dir, Clock: newClock(noon), Health: r.health.report,
		Peer: func(id string) (Peer, error) {
			if id != "ee" {
				return Peer{}, errors.New("no such peer")
			}
			return Peer{Open: func(item, unit string) Source {
				return NewHTTPSource(r.peer.srv.Client(), r.peer.srv.URL, "sa", "tok", item, unit)
			}}, nil
		}})
	if err := d.Start(context.Background()); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(d.Stop)
	return d
}

func addUnit(t *testing.T, d *Downloader, replaces int64) string {
	t.Helper()
	id, err := d.Add(context.Background(), plugin.AddRequest{Category: "lootarr-movies",
		Payload: plugin.Payload{Kind: PayloadKind, URL: PeerURL("ee", "movie:tmdb:603", "", replaces), Name: "The Matrix"}})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func snapshotOf(t *testing.T, d *Downloader, id string) plugin.Snapshot {
	t.Helper()
	list, err := d.List(context.Background(), []string{"lootarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.DownloadID == id {
			return s
		}
	}
	t.Fatalf("%s not listed in %+v", id, list)
	return plugin.Snapshot{}
}

func TestDownloaderAddsAPersistedTransferAndListsIt(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 3<<20, 1), randomFile("Subs/en.srt", 100, 2))
	d := r.downloader()
	if !slices.Equal(d.Protocols(), []domain.Protocol{domain.ProtoPeer}) {
		t.Fatalf("protocols %v", d.Protocols())
	}
	id := addUnit(t, d, 42)
	row, ok, _ := r.repo.TransferByClient(context.Background(), id)
	if !ok || row.ItemKey != "movie:tmdb:603" || row.Peer != "ee" || row.Replaces != 42 || row.Category != "lootarr-movies" {
		t.Fatalf("stored job %+v %v", row, ok)
	}
	d.Wait()
	s := snapshotOf(t, d, id)
	folder := filepath.Join(r.dir, id)
	if s.State != domain.StateCompleted || s.Progress != 1 || s.Size != 3<<20+100 || s.ContentPath != folder || s.SavePath != r.dir {
		t.Fatalf("snapshot %+v", s)
	}
	if got, _ := os.ReadFile(filepath.Join(folder, "Subs", "en.srt")); len(got) != 100 {
		t.Fatal("file not in the staging folder")
	}
	files, err := d.Files(context.Background(), id)
	if err != nil || len(files) != 2 || files[0] != (plugin.FileEntry{Path: "a.mkv", Size: 3 << 20}) {
		t.Fatalf("files %+v %v", files, err)
	}
	if list, _ := d.List(context.Background(), []string{"other"}); len(list) != 0 {
		t.Fatalf("listed outside its categories: %+v", list)
	}
}

func TestDownloaderRemoveDeletesOnlyItsFolder(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	d := r.downloader()
	id := addUnit(t, d, 0)
	d.Wait()
	other := filepath.Join(r.dir, "other")
	_ = os.MkdirAll(other, 0o755)
	_ = os.WriteFile(filepath.Join(other, "keep"), []byte("x"), 0o644)
	if err := d.Remove(context.Background(), id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.dir, id)); !os.IsNotExist(err) {
		t.Fatal("its staging folder is still there")
	}
	if _, err := os.Stat(filepath.Join(other, "keep")); err != nil {
		t.Fatal("removed someone else's files")
	}
	if _, ok, _ := r.repo.TransferByClient(context.Background(), id); ok {
		t.Fatal("the job is still stored")
	}
	if err := d.Remove(context.Background(), "nope", true); err == nil {
		t.Fatal("removing an unknown download must fail")
	}
}

func TestDownloaderResumesJobsAfterARestart(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 2*RangeSize, 1))
	r.peer.set(func(p *fakePeer) { p.cuts = []int{100} }) // the first range dies after 100 bytes
	d := r.downloader()
	id := addUnit(t, d, 0)
	d.Wait()
	if s := snapshotOf(t, d, id); s.State != domain.StateStalled || s.Downloaded == 0 {
		t.Fatalf("after the cut %+v", s)
	}
	d.Stop()
	d2 := r.downloader()
	d2.Wait()
	if s := snapshotOf(t, d2, id); s.State != domain.StateCompleted {
		t.Fatalf("after restart %+v", s)
	}
}

func TestDownloaderRetriesAStalledJobOnTheNextList(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	r.peer.set(func(p *fakePeer) { p.status = http.StatusBadGateway })
	d := r.downloader()
	id := addUnit(t, d, 0)
	d.Wait()
	if s := snapshotOf(t, d, id); s.State != domain.StateStalled {
		t.Fatalf("unreachable peer: %+v", s)
	}
	d.Wait() // reading the state retried too: let that end before the peer is back
	r.peer.set(func(p *fakePeer) { p.status = 0 })
	snapshotOf(t, d, id) // the queue's poll
	d.Wait()
	if s := snapshotOf(t, d, id); s.State != domain.StateCompleted {
		t.Fatalf("after the peer came back %+v", s)
	}
}

func TestDownloaderRefusesAStagingDirInsideASavePath(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 10, 1))
	d := r.downloader()
	if err := d.CheckSavePaths([]string{filepath.Join(r.dir, "..", "elsewhere")}); err != nil {
		t.Fatalf("a sibling folder: %v", err)
	}
	if err := d.CheckSavePaths([]string{filepath.Dir(r.dir)}); err == nil {
		t.Fatal("staging inside a save path was accepted")
	}
	if err, _ := r.health.get(); err == nil {
		t.Fatal("no health problem reported")
	}
	if _, err := d.Add(context.Background(), plugin.AddRequest{Payload: plugin.Payload{Kind: PayloadKind, URL: PeerURL("ee", "movie:tmdb:603", "", 0)}}); err == nil {
		t.Fatal("added while refusing")
	}
	if err := d.Test(context.Background()); err == nil {
		t.Fatal("test passed while refusing")
	}
	if err := d.CheckSavePaths(nil); err != nil {
		t.Fatal(err)
	}
	if err, _ := r.health.get(); err != nil {
		t.Fatalf("health not cleared: %v", err)
	}
}

func TestDownloaderRejectsOtherPayloads(t *testing.T) {
	d := newDLRig(t).downloader()
	for _, p := range []plugin.Payload{
		{Kind: "magnet", URL: "magnet:?xt=urn:btih:aa"},
		{Kind: PayloadKind, URL: "peer:ee"},
		{Kind: PayloadKind, URL: "peer:zz/movie:tmdb:603/"},
		{Kind: PayloadKind, URL: "peer:ee/not-a-key/"},
		{Kind: PayloadKind, URL: "peer:ee/movie:tmdb:603/../x"},
		{Kind: PayloadKind, URL: "nope:ee/movie:tmdb:603/"},
	} {
		if _, err := d.Add(context.Background(), plugin.AddRequest{Payload: p}); err == nil {
			t.Errorf("%+v accepted", p)
		}
	}
}

func TestPeerURLRoundTrip(t *testing.T) {
	for _, c := range []struct {
		peer, item, unit string
		replaces         int64
	}{{"ee", "movie:tmdb:603", "", 7}, {"ee", "movie:tmdb:603", "", 1}, {"ee2", "tv:tmdb:1399", "S01E02", 0}, {"sa", "music:mb:0a1b2c3d-0000-4000-8000-000000000001", "0a1b2c3d-0000-4000-8000-0000000000aa", 0}} {
		j, err := parsePeerURL(PeerURL(c.peer, c.item, c.unit, c.replaces))
		if err != nil || j.peer != c.peer || j.item != c.item || j.unit != c.unit || j.replaces != c.replaces {
			t.Fatalf("%+v → %+v %v", c, j, err)
		}
	}
}

func TestTransfersWaitForTheStagingFolder(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	d := r.downloader()
	var mu sync.Mutex
	away := errors.New("away")
	d.c.Away = func() error { mu.Lock(); defer mu.Unlock(); return away }
	id := addUnit(t, d, 0)
	if s := snapshotOf(t, d, id); s.State != domain.StateQueued {
		t.Fatalf("%+v", s)
	}
	d.Wait()
	if _, err := os.Stat(r.dir); !os.IsNotExist(err) {
		t.Fatal("a folder was made on the wrong disk")
	}
	// one that was running when the folder went away is stopped, not failed
	ctx, cancel := context.WithCancel(context.Background())
	d.mu.Lock()
	d.running[id] = cancel
	d.mu.Unlock()
	if err := r.repo.SetTransferProgress(ctx, id, store.FedProgress{State: string(StateDownloading)}); err != nil {
		t.Fatal(err)
	}
	if s := snapshotOf(t, d, id); s.State != domain.StateDownloading || ctx.Err() == nil {
		t.Fatalf("%+v %v", s, ctx.Err())
	}
	d.mu.Lock()
	delete(d.running, id)
	d.mu.Unlock()
	mu.Lock()
	away = nil
	mu.Unlock()
	snapshotOf(t, d, id)
	d.Wait()
	if s := snapshotOf(t, d, id); s.State != domain.StateCompleted {
		t.Fatalf("%+v", s)
	}
}
