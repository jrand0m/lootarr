// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"io"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// heldSource lists one file and holds every range read until its context
// ends, handing that context to the test.
type heldSource struct {
	file    testFile
	reading chan context.Context
}

func (h *heldSource) Manifest(context.Context) (Manifest, error) {
	return Manifest{ETag: "e1", Files: []ManifestFile{{Name: h.file.name, Size: int64(len(h.file.data)), SHA256: sum(h.file.data)}}}, nil
}

func (h *heldSource) Range(ctx context.Context, _ ManifestFile, _ string, _, _ int64) (io.ReadCloser, error) {
	h.reading <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}

// countingRepo counts the stored job rows.
type countingRepo struct {
	store.Federation
	mu   sync.Mutex
	puts int
}

func (c *countingRepo) PutTransfer(ctx context.Context, t store.FedTransfer) error {
	c.mu.Lock()
	c.puts++
	c.mu.Unlock()
	return c.Federation.PutTransfer(ctx, t)
}

type heldRig struct {
	repo   *countingRepo
	src    *heldSource
	opened int
	d      *Downloader
}

func newHeldRig(t *testing.T) *heldRig {
	r := &heldRig{repo: &countingRepo{Federation: testkit.Store(t).Federation()},
		src: &heldSource{file: randomFile("a.mkv", 10, 1), reading: make(chan context.Context, 4)}}
	r.d = NewDownloader(DownloaderConfig{Repo: r.repo, Dir: filepath.Join(t.TempDir(), "staging"), Clock: newClock(noon),
		Peer: func(string) (Peer, error) {
			return Peer{Open: func(string, string) Source { r.opened++; return r.src }}, nil
		}})
	t.Cleanup(r.d.Stop)
	return r
}

func (r *heldRig) add(t *testing.T) string {
	t.Helper()
	id, err := r.d.Add(context.Background(), plugin.AddRequest{Category: "lootarr-movies",
		Payload: plugin.Payload{Kind: PayloadKind, URL: PeerURL("ee", "movie:tmdb:603", "", 0)}})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDownloaderStopBeforeStartIsFine(t *testing.T) {
	NewDownloader(DownloaderConfig{}).Stop()
}

func TestDownloaderAddedBeforeStartRunsOnStart(t *testing.T) {
	r := newHeldRig(t)
	id := r.add(t)
	r.d.Wait()
	if r.opened != 0 {
		t.Fatal("a job may not run before the downloader starts")
	}
	row, _, _ := r.repo.TransferByClient(context.Background(), id)
	if !row.CreatedAt.Equal(noon) {
		t.Fatalf("created at %v, want the configured clock's %v", row.CreatedAt, noon)
	}
	if err := r.d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-r.src.reading
}

func TestDownloaderDoesNotRunJobsAfterStop(t *testing.T) {
	r := newHeldRig(t)
	_ = r.d.Start(context.Background())
	r.d.Stop()
	r.add(t)
	r.d.Wait()
	if r.opened != 0 {
		t.Fatal("a stopped downloader must not run jobs")
	}
}

func TestDownloaderRunsAJobOnce(t *testing.T) {
	r := newHeldRig(t)
	_ = r.d.Start(context.Background())
	id := r.add(t)
	<-r.src.reading
	row, _, _ := r.repo.TransferByClient(context.Background(), id)
	row.State = string(StateStalled)
	if err := r.repo.SetTransferProgress(context.Background(), id, store.FedProgress{State: row.State, At: noon}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.d.List(context.Background(), []string{"lootarr-movies"}); err != nil {
		t.Fatal(err)
	}
	r.add(t)
	r.d.Stop()
	if r.opened != 1 {
		t.Fatalf("the running job was started %d times", r.opened)
	}
}

func TestDownloaderStopsItsJobsOnlyWhenRefusing(t *testing.T) {
	r := newHeldRig(t)
	_ = r.d.Start(context.Background())
	r.add(t)
	ctx := <-r.src.reading
	if err := r.d.CheckSavePaths([]string{"/elsewhere"}); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("an accepted save path must not stop the running jobs")
	}
	if err := r.d.CheckSavePaths([]string{filepath.Dir(r.d.c.Dir)}); err == nil {
		t.Fatal("staging inside a save path was accepted")
	}
	if ctx.Err() == nil {
		t.Fatal("refusing must stop the running jobs")
	}
	r.d.Wait()
}

func TestDownloaderDoesNotRetryStalledJobsWhileRefusing(t *testing.T) {
	r := newHeldRig(t)
	_ = r.d.Start(context.Background())
	id := r.add(t)
	<-r.src.reading
	_ = r.d.CheckSavePaths([]string{filepath.Dir(r.d.c.Dir)})
	r.d.Wait()
	_ = r.repo.SetTransferProgress(context.Background(), id, store.FedProgress{State: string(StateStalled), At: noon})
	if _, err := r.d.List(context.Background(), []string{"lootarr-movies"}); err != nil {
		t.Fatal(err)
	}
	r.d.Wait()
	if r.opened != 1 {
		t.Fatalf("a refusing downloader ran the stalled job again (%d runs)", r.opened)
	}
}

func TestDownloaderStoresTheManifestOncePerVersion(t *testing.T) {
	r := newHeldRig(t)
	sink := &jobSink{repo: r.repo, row: store.FedTransfer{ClientID: "x"}, clock: newClock(noon)}
	man := Manifest{ETag: "e9", Files: []ManifestFile{{Name: "a", Size: 1}}}
	before := r.repo.puts
	for i := 0; i < 3; i++ {
		sink.Report(context.Background(), Status{State: StateDownloading, Manifest: man, Done: int64(i)})
	}
	if got := r.repo.puts - before; got != 1 {
		t.Fatalf("the manifest was stored %d times for one version", got)
	}
}

func TestDownloaderProgressOfTinyAndEmptyJobs(t *testing.T) {
	r := newHeldRig(t)
	for _, j := range []store.FedTransfer{
		{ClientID: "empty", Category: "c", State: string(StateCompleted), Size: 0, CreatedAt: noon, UpdatedAt: noon},
		{ClientID: "tiny", Category: "c", State: string(StateCompleted), Size: 1, CreatedAt: noon, UpdatedAt: noon},
	} {
		if err := r.repo.PutTransfer(context.Background(), j); err != nil {
			t.Fatal(err)
		}
	}
	_ = r.repo.SetTransferProgress(context.Background(), "tiny", store.FedProgress{State: string(StateCompleted), Done: 1, At: noon})
	list, err := r.d.List(context.Background(), []string{"c"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"empty": 0, "tiny": 1}
	for _, s := range list {
		if s.Progress != want[s.DownloadID] || math.IsNaN(s.Progress) {
			t.Errorf("%s progress = %v, want %v", s.DownloadID, s.Progress, want[s.DownloadID])
		}
	}
	if len(list) != 2 {
		t.Fatalf("listed %d jobs", len(list))
	}
}
