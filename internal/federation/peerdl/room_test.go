// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func freeSpace(n int64) func() (int64, error) { return func() (int64, error) { return n, nil } }

func TestTransferWaitsQueuedWhileTheDiskLacksRoom(t *testing.T) {
	f := randomFile("a.flac", 100, 1)
	r := newRig(t, f)
	r.tr.Free = freeSpace(100 + 1<<30 - 1) // one byte short of the file plus the 1 GiB margin
	err := r.run()
	if !errors.Is(err, ErrNoRoom) || errors.As(err, new(*Failure)) {
		t.Fatalf("want ErrNoRoom (not final), got %v", err)
	}
	last := r.sink.last()
	if last.State != StateQueued || !strings.Contains(last.Reason, "free space") {
		t.Fatalf("last status = %+v", last)
	}
	if r.peer.bytesServed() != 0 {
		t.Fatal("nothing may be fetched without room")
	}
	r.tr.Free = freeSpace(100 + 1<<30)
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	sameBytes(t, r.content("a.flac"), f.data)
}

func TestTransferRoomCountsWhatIsOnDiskAndATenthMargin(t *testing.T) {
	const size = 20 << 20
	f := randomFile("a.flac", size, 1)
	r := newRig(t, f)
	r.peer.set(func(p *fakePeer) { p.cuts = []int{3 << 20} })
	_ = r.run() // 3 MiB stay as the partial file
	r.tr.Free = freeSpace(size - 3<<20 + 1<<30 - 1)
	if err := r.run(); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("one byte short must wait, got %v", err)
	}
	r.tr.Free = freeSpace(size - 3<<20 + 1<<30)
	if err := r.run(); err != nil {
		t.Fatalf("exactly enough must run: %v", err)
	}
	if got := roomNeeded(Manifest{Files: []ManifestFile{{Size: 20 << 30}}}, 0); got != 22<<30 {
		t.Fatalf("a tenth of a big unit is the margin: %d", got)
	}
}

func TestTransferWithoutAnAnswerOnFreeSpaceRuns(t *testing.T) {
	r := newRig(t, randomFile("a.flac", 100, 1))
	r.tr.Free = func() (int64, error) { return 0, errors.New("unknown") }
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
}

// gated opens sources whose manifest waits for the gate of its item.
type gated struct {
	mu    sync.Mutex
	gates map[string]chan struct{}
	asked []string
	open  func(item, unit string) Source
}

func (g *gated) gate(item string) chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gates[item] == nil {
		g.gates[item] = make(chan struct{})
	}
	return g.gates[item]
}

func (g *gated) source(item, unit string) Source {
	return gatedSource{Source: g.open(item, unit), g: g, item: item}
}

// waitAsked waits until n manifests were asked for.
func (g *gated) waitAsked(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(g.askedFor()) < n && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := len(g.askedFor()); got != n {
		t.Fatalf("%d manifests asked for, want %d", got, n)
	}
}

func (g *gated) askedFor() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.asked...)
}

type gatedSource struct {
	Source
	g    *gated
	item string
}

func (s gatedSource) Manifest(ctx context.Context) (Manifest, error) {
	s.g.mu.Lock()
	s.g.asked = append(s.g.asked, s.item)
	s.g.mu.Unlock()
	select {
	case <-s.g.gate(s.item):
	case <-ctx.Done():
		return Manifest{}, ctx.Err()
	}
	return s.Source.Manifest(ctx)
}

func cappedDownloader(t *testing.T, r *dlRig, g *gated, max int) *Downloader {
	g.open = func(item, unit string) Source {
		return NewHTTPSource(r.peer.srv.Client(), r.peer.srv.URL, "sa", "tok", item, unit)
	}
	d := NewDownloader(DownloaderConfig{Repo: r.repo, Dir: r.dir, Clock: newClock(noon), MaxRunning: func() int { return max },
		Peer: func(id string) (Peer, error) {
			open := g.source
			if id == "dead" {
				open = func(item, unit string) Source {
					return gatedSource{Source: NewHTTPSource(r.peer.srv.Client(), "http://127.0.0.1:1", "sa", "tok", item, unit), g: g, item: item}
				}
			}
			return Peer{Open: open}, nil
		}})
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Stop)
	return d
}

func addFrom(t *testing.T, d *Downloader, peer, item string) string {
	t.Helper()
	id, err := d.Add(context.Background(), plugin.AddRequest{Category: "lootarr-movies",
		Payload: plugin.Payload{Kind: PayloadKind, URL: PeerURL(peer, item, "", 0), Name: item}})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDownloaderRunsAtMostTheCapAndStartsTheNextWhenOneEnds(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	g := &gated{gates: map[string]chan struct{}{}}
	d := cappedDownloader(t, r, g, 1)
	a := addFrom(t, d, "ee", "movie:tmdb:1")
	b := addFrom(t, d, "ee", "movie:tmdb:2")
	close(g.gate("movie:tmdb:2"))
	g.waitAsked(t, 1)
	if got := snapshotOf(t, d, b); got.State != domain.StateQueued {
		t.Fatalf("the second job must wait: %+v", got)
	}
	if asked := g.askedFor(); len(asked) != 1 || asked[0] != "movie:tmdb:1" {
		t.Fatalf("only the first job may run: %v", asked)
	}
	close(g.gate("movie:tmdb:1"))
	d.Wait()
	for _, id := range []string{a, b} {
		if got := snapshotOf(t, d, id); got.State != domain.StateCompleted {
			t.Fatalf("%s: %+v", id, got)
		}
	}
}

func TestDownloaderAStalledEndStartsNothingAndAPollPrefersQueuedJobs(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	g := &gated{gates: map[string]chan struct{}{}}
	d := cappedDownloader(t, r, g, 1)
	dead := addFrom(t, d, "dead", "movie:tmdb:1")
	b := addFrom(t, d, "ee", "movie:tmdb:2")
	close(g.gate("movie:tmdb:2"))
	close(g.gate("movie:tmdb:1"))
	d.Wait()
	stored := func(id string) string {
		row, _, _ := r.repo.TransferByClient(context.Background(), id)
		return row.State
	}
	if stored(dead) != string(StateStalled) || stored(b) != string(StateQueued) {
		t.Fatalf("a stalled end frees the slot but starts nothing: %s %s", stored(dead), stored(b))
	}
	_, _ = d.List(context.Background(), []string{"lootarr-movies"}) // the poll runs the queued job before the stalled one
	d.Wait()
	if stored(b) != string(StateCompleted) {
		t.Fatalf("queued job: %s", stored(b))
	}
	if asked := g.askedFor(); len(asked) != 2 {
		t.Fatalf("the stalled job waits for the slot: %v", asked)
	}
}

func TestDownloaderWithoutACapRunsEveryJob(t *testing.T) {
	r := newDLRig(t, randomFile("a.mkv", 1000, 1))
	g := &gated{gates: map[string]chan struct{}{}}
	d := cappedDownloader(t, r, g, 0)
	addFrom(t, d, "ee", "movie:tmdb:1")
	addFrom(t, d, "ee", "movie:tmdb:2")
	g.waitAsked(t, 2)
	close(g.gate("movie:tmdb:1"))
	close(g.gate("movie:tmdb:2"))
	d.Wait()
}

func TestJobIDNamesOneJobPerPeerItemAndUnit(t *testing.T) {
	a := JobID("ee", "movie:tmdb:1", "")
	if a != clientID(unitJob{peer: "ee", item: "movie:tmdb:1"}) || a == JobID("ff", "movie:tmdb:1", "") ||
		a == JobID("ee", "movie:tmdb:2", "") || a == JobID("ee", "movie:tmdb:1", "x") || !strings.HasPrefix(a, "peer-") {
		t.Fatal(a)
	}
}
