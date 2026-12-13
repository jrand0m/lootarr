// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

const (
	budgetTorrents = 1000
	budgetMetadata = 50 << 10 // bytes of each .torrent file
	budgetHeap     = 16 << 20 // live heap a sync may add
)

// heapPeak is the largest live heap seen: each sample collects garbage
// first, so it counts only what is still referenced.
type heapPeak struct {
	mu  sync.Mutex
	max uint64
}

func (h *heapPeak) sample() {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	h.mu.Lock()
	h.max = max(h.max, m.HeapAlloc)
	h.mu.Unlock()
}

// every samples the heap until stop is called.
func (h *heapPeak) every(d time.Duration) (stop func()) {
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(d)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				h.sample()
			}
		}
	}()
	return func() { close(done); <-finished }
}

// budgetClient is an archive-capable client whose .torrent files are made
// when asked, so the test holds none of them; it samples the heap while the
// keeper waits on it, an exported file in hand.
type budgetClient struct {
	*archClient
	peak  *heapPeak
	files map[string][]lifecycle.File
}

func (c *budgetClient) ExportTorrent(_ context.Context, id string) ([]byte, error) {
	b := paddedMetainfo(c.files[id], budgetMetadata)
	c.peak.sample()
	return b, nil
}

func (c *budgetClient) Setup(ctx context.Context) (plugin.ClientSetup, error) {
	c.peak.sample()
	return c.archClient.Setup(ctx)
}

// paddedMetainfo is a .torrent for files filled to about size bytes with
// random piece hashes, as real ones are.
func paddedMetainfo(files []lifecycle.File, size int) []byte {
	head := strings.TrimSuffix(string(metainfo(files)), "ee") + "12:piece lengthi4194304e6:pieces"
	n := size - len(head) - len("51200:ee")
	pieces := make([]byte, n-n%sha1.Size)
	var seed [32]byte
	binary.LittleEndian.PutUint64(seed[:], uint64(len(files[0].Path)))
	_, _ = rand.NewChaCha8(seed).Read(pieces)
	return []byte(fmt.Sprintf("%s%d:%see", head, len(pieces), pieces))
}

// budgetTorrent lists the i-th torrent in the client: a movie with extras,
// one in four grabbed by lootarr and imported.
func (e *env) budgetTorrent(c *budgetClient, i int) {
	name := fmt.Sprintf("Budget.Movie.%d.2019.1080p.BluRay.x264-GROUP", i)
	sum := sha1.Sum([]byte(name))
	hash := hex.EncodeToString(sum[:])
	c.files[hash] = []lifecycle.File{{Path: name + "/" + name + ".mkv", Size: 8 << 30}, {Path: name + "/" + name + ".nfo", Size: 4 << 10},
		{Path: name + "/Sample/sample.mkv", Size: 50 << 20}, {Path: name + "/Subs/English.srt", Size: 90 << 10}}
	done := t0.Add(-time.Duration(i) * time.Hour)
	seed := []plugin.SeedPhase{plugin.SeedActive, plugin.SeedStopped, plugin.SeedQueued}[i%3]
	c.snaps = append(c.snaps, plugin.Snapshot{DownloadID: hash, Name: name, Category: "movies", State: domain.StateCompleted,
		SavePath: e.save, Size: 8<<30 + 50<<20, SeedPhase: seed, CompletedOn: &done, Private: i%10 == 0,
		Magnet: "magnet:?xt=urn:btih:" + hash + "&dn=" + name + "&tr=udp%3A%2F%2Ftracker.example.org%3A1337%2Fannounce" +
			"&tr=https%3A%2F%2Ftracker.example.net%2F0123456789abcdef%2Fannounce&tr=udp%3A%2F%2Fopen.example.com%3A6969%2Fannounce"})
	if i%4 == 0 {
		e.download(torrent{name: name, hash: hash}, domain.StateImported, domain.KindMovie)
	}
}

// TestASyncOfAThousandTorrentsStaysWithinItsHeapBudget runs the first sync
// of a client listing 1,000 torrents: every record is written, every 50 KiB
// .torrent file exported and stored, and the grabbed ones judged. The live
// heap (HeapAlloc right after a forced collection) is sampled every
// millisecond during the sync and inside every client call the keeper
// makes, an exported file in hand; the largest sample, less the heap before
// the sync, is what the sync holds at its peak and must stay below 16 MiB.
func TestASyncOfAThousandTorrentsStaysWithinItsHeapBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("a 1,000-torrent sync with a collection per sample")
	}
	e := newEnv(t)
	peak := &heapPeak{}
	c := &budgetClient{archClient: e.client, peak: peak, files: map[string][]lifecycle.File{}}
	for i := 1; i <= budgetTorrents; i++ {
		e.budgetTorrent(c, i)
	}
	e.cfg.ExportsPerRun = budgetTorrents
	svc := New(Deps{Torrents: e.st.Torrents(), Library: e.st.Library(), Downloads: e.st.Queue(), Queue: e.q,
		Clients: func() []queue.Downloader { return []queue.Downloader{{Key: "qb", Impl: c}} },
		Config:  func() config.TorrentLifecycle { return e.cfg }, Roots: func() []string { return []string{e.library} },
		Importable: importable, Limiter: e.lim, Jobs: e.jobs, Pub: e.rec, Now: func() time.Time { return e.now },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})

	before := &heapPeak{}
	before.sample()
	stop := peak.every(time.Millisecond)
	must(t, svc.Sync(e.ctx))
	stop()

	recs, err := e.st.Torrents().ByClient(e.ctx, "qb")
	must(t, err)
	stored := 0
	for _, r := range recs {
		if r.Metadata == store.MetaStored && len(r.Files) == 4 {
			stored++
		}
	}
	if len(recs) != budgetTorrents || stored != budgetTorrents {
		t.Fatalf("the sync archives every torrent with its metadata: %d records, %d stored", len(recs), stored)
	}
	held := peak.max - before.max
	t.Logf("live heap: %.1f MiB before the sync, %.1f MiB at its peak, %.1f MiB held by the sync (budget %d MiB)",
		mib(before.max), mib(peak.max), mib(held), budgetHeap>>20)
	if peak.max > before.max+budgetHeap {
		t.Fatalf("a sync of %d torrents holds %.1f MiB of live heap, budget %d MiB", budgetTorrents, mib(held), budgetHeap>>20)
	}
}

func mib(b uint64) float64 { return float64(b) / (1 << 20) }
