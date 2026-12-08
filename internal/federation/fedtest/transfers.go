// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// transferRig is a node's side of peer transfers: its root folder, search
// misses, rule runner, a clock that never waits and a disk that can fill up.
type transferRig struct {
	root    string
	staging string
	misses  *Misses
	rules   *rules.Runner
	clock   *sleepClock
	disk    *disk
}

func newTransferRig(t *testing.T, n *Node) transferRig {
	r := transferRig{root: t.TempDir(), staging: filepath.Join(t.TempDir(), "peer-downloads"), misses: &Misses{n: map[domain.ItemRef]int{}}, clock: &sleepClock{now: time.Now()},
		disk: &disk{limit: -1}}
	r.rules = rules.New(testkit.Store(t).Rules(), n.Bus, n.h.Clock.Now)
	if err := r.rules.Register(federation.PeerFallbackRule(func() *federation.Service { return n.Service })); err != nil {
		t.Fatal(err)
	}
	return r
}

// FallBack sets every peer's fallback settings before Start.
func (h *Harness) FallBack(fb config.PeerFallback) { h.fallback = fb }

// Root is the node's root folder for every kind.
func (n *Node) Root() string { return n.xfer.root }

// Misses is the node's search state.
func (n *Node) Misses() *Misses { return n.xfer.misses }

func (n *Node) extendTransfers(d *federation.Deps) {
	x := n.xfer
	d.Library, d.Searches, d.Rules, d.TransferClock = n.Files, x.misses, x.rules, x.clock
	d.Roots = func(domain.MediaKind) []string { return []string{x.root} }
	d.TransferStaging = func(folder string) peerdl.Staging { return x.disk.staging(folder) }
	n.Search.addPeer = n.addPeerDownload
}

// Have writes a library file of item at rel below the root folder.
func (n *Node) Have(item domain.ItemRef, rel string, body []byte) string {
	p := filepath.Join(n.xfer.root, filepath.FromSlash(rel))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, body, 0o644)
	mtime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_ = os.Chtimes(p, mtime, mtime)
	n.Files.Add(item, p, "bluray-1080p")
	return p
}

// DiskFull makes peer downloads fail once after bytes were written.
func (n *Node) DiskFull(after int64) { n.xfer.disk.set(after) }

// Dead queues a torrent for item that has shown no life for three days.
func (n *Node) Dead(item domain.ItemRef) int64 {
	return n.Queue.Put(store.StoredDownload{Download: domain.Download{Downloader: "qbit", DownloadID: "dead", Protocol: domain.ProtoTorrent,
		Kind: item.Kind, State: domain.StateStalled, Size: 1 << 30, AddedAt: n.h.Clock.Now().Add(-72 * time.Hour),
		Links: []domain.DownloadLink{{Item: item, Status: domain.LinkPending}}}}, domain.Grab{Kind: item.Kind, ItemRefs: []domain.ItemRef{item}})
}

// addPeerDownload sends a peer release to the peer download client, as the
// queue would.
func (n *Node) addPeerDownload(ctx context.Context, t federation.Target, h federation.HintedRelease) (int64, error) {
	dl, ok := n.Service.Downloader()
	if !ok {
		return 0, errors.New("no peer download client")
	}
	id, err := dl.Add(ctx, plugin.AddRequest{Payload: *h.Payload, Category: "lootarr-" + string(t.Item.Kind)})
	if err != nil {
		return 0, err
	}
	return n.Queue.Put(store.StoredDownload{Download: domain.Download{Downloader: federation.PeerDownloader, DownloadID: id,
		Protocol: domain.ProtoPeer, Kind: t.Item.Kind, Title: h.Release.Title, State: domain.StateQueued, Category: "lootarr-" + string(t.Item.Kind),
		Links: []domain.DownloadLink{{Item: t.Item, Status: domain.LinkPending}}}},
		domain.Grab{Kind: t.Item.Kind, ItemRefs: []domain.ItemRef{t.Item}, Release: h.Release, Downloader: federation.PeerDownloader,
			DownloadID: id, Replaces: h.Replaces}), nil
}

// Poll runs one queue poll: the federation sees the active downloads, the
// peer client reports (and resumes) its jobs, and the transfers run out.
func (n *Node) Poll() {
	ctx := context.Background()
	n.Service.AfterPoll(ctx, n.Queue.Active())
	n.h.Settle()
	if dl, ok := n.Service.Downloader(); ok {
		_, _ = dl.List(ctx, n.categories())
		dl.(interface{ Wait() }).Wait()
	}
	n.h.Settle()
}

func (n *Node) categories() []string {
	return []string{"lootarr-movie", "lootarr-tv", "lootarr-music"}
}

// PeerDownloads are the peer client's jobs.
func (n *Node) PeerDownloads() []plugin.Snapshot {
	dl, ok := n.Service.Downloader()
	if !ok {
		return nil
	}
	list, _ := dl.List(context.Background(), n.categories())
	return list
}

// ImportFinished imports the completed peer downloads into the library and
// publishes import.completed for each.
func (n *Node) ImportFinished() int {
	done := 0
	for _, snap := range n.PeerDownloads() {
		d, ok := n.Queue.ByClient(federation.PeerDownloader, snap.DownloadID)
		if !ok || snap.State != domain.StateCompleted || d.State == domain.StateImported {
			continue
		}
		n.importFolder(d, snap.ContentPath)
		done++
	}
	n.h.Settle()
	return done
}

func (n *Node) importFolder(d store.StoredDownload, folder string) {
	item := d.Links[0].Item
	_ = filepath.WalkDir(folder, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(folder, p)
		body, _ := os.ReadFile(p)
		n.Have(item, filepath.Join("imported", d.DownloadID, rel), body)
		return nil
	})
	d.State = domain.StateImported
	n.Queue.Update(d)
	out := domain.ImportOutcome{DownloadID: d.ID, Status: domain.ImportImported,
		Items: []domain.ImportItem{{Item: item, Outcome: "imported"}}}
	_, _ = n.Bus.Publish(domain.Event{Type: domain.EvImportCompleted, Kind: d.Kind, Data: domain.ImportEventData{Outcome: out}})
}

// Active lists the downloads still in the queue's care.
func (q *Queue) Active() []store.StoredDownload {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []store.StoredDownload
	for _, d := range q.downloads {
		if d.State != domain.StateImported {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b store.StoredDownload) int { return int(a.ID - b.ID) })
	return out
}

// ByClient finds a download by its client and client id.
func (q *Queue) ByClient(downloader domain.ObjectKey, id string) (store.StoredDownload, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, d := range q.downloads {
		if d.Downloader == downloader && d.DownloadID == id {
			return d, true
		}
	}
	return store.StoredDownload{}, false
}

// Misses is a node's fake search state.
type Misses struct {
	mu sync.Mutex
	n  map[domain.ItemRef]int
}

// Set records n searches in a row without a grab for item.
func (m *Misses) Set(item domain.ItemRef, n int) { m.mu.Lock(); defer m.mu.Unlock(); m.n[item] = n }

// State is the item's search state.
func (m *Misses) State(_ context.Context, item domain.ItemRef) (domain.SearchState, error) {
	return domain.SearchState{Item: item, Misses: guard.Read(&m.mu, func() int { return m.n[item] })}, nil
}

// sleepClock paces transfers without waiting.
type sleepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *sleepClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *sleepClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return ctx.Err()
}

// disk is the staging disk; it fills up after limit bytes (-1: never).
type disk struct {
	mu      sync.Mutex
	limit   int64
	written int64
}

func (k *disk) set(limit int64) { k.mu.Lock(); defer k.mu.Unlock(); k.limit, k.written = limit, 0 }

func (k *disk) take(n int) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.limit >= 0 && k.written+int64(n) > k.limit {
		return false
	}
	k.written += int64(n)
	return true
}

func (k *disk) staging(folder string) peerdl.Staging {
	return limitedStaging{DirStaging: peerdl.NewDirStaging(folder), disk: k}
}

type limitedStaging struct {
	*peerdl.DirStaging
	disk *disk
}

func (s limitedStaging) Append(name string) (io.WriteCloser, error) {
	w, err := s.DirStaging.Append(name)
	if err != nil {
		return nil, err
	}
	return limitedWriter{w, s.disk}, nil
}

type limitedWriter struct {
	io.WriteCloser
	disk *disk
}

func (w limitedWriter) Write(p []byte) (int, error) {
	if !w.disk.take(len(p)) {
		return 0, &os.PathError{Op: "write", Path: "staging", Err: syscall.ENOSPC}
	}
	return w.WriteCloser.Write(p)
}

// ── faults on the wire ─────────────────────────────────────────────────────

// CutRanges drops the next file range answers after the given numbers of bytes.
func (h *Harness) CutRanges(after ...int) {
	h.wire.mu.Lock()
	defer h.wire.mu.Unlock()
	h.wire.cuts = append(h.wire.cuts, after...)
}

// CorruptNextRange flips one byte of the next file range answer.
func (h *Harness) CorruptNextRange() {
	h.wire.mu.Lock()
	defer h.wire.mu.Unlock()
	h.wire.corrupt++
}

// RangeBytes is how many file bytes the nodes received.
func (h *Harness) RangeBytes() int64 {
	h.wire.mu.Lock()
	defer h.wire.mu.Unlock()
	return h.wire.ranged
}

// faulted applies the pending faults to a file range answer.
func (w *wire) faulted(path string, body []byte) io.ReadCloser {
	if !strings.Contains(path, "/files/") {
		return io.NopCloser(bytes.NewReader(body))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.corrupt > 0 && len(body) > 0 {
		w.corrupt--
		body = slices.Clone(body)
		body[len(body)/2] ^= 0xff
	}
	if len(w.cuts) > 0 && w.cuts[0] < len(body) {
		cut := w.cuts[0]
		w.cuts = w.cuts[1:]
		w.ranged += int64(cut)
		return io.NopCloser(io.MultiReader(bytes.NewReader(body[:cut]), failing{}))
	}
	w.ranged += int64(len(body))
	return io.NopCloser(bytes.NewReader(body))
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
