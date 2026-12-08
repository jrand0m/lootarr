// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/store"
)

// Searcher is a node's automation for hinted grabs: its indexers answer the
// releases the test gives them, its profile rejects what Reject says, and
// normal searches go to the library's log. Accepted grabs land in the
// node's queue.
type Searcher struct {
	lib   *Library
	queue *Queue

	mu       sync.Mutex
	releases map[domain.ObjectKey][]domain.Release
	reject   func(domain.Release) string
	grabbed  []Grabbed
	// addPeer sends a peer release to the peer download client.
	addPeer func(context.Context, federation.Target, federation.HintedRelease) (int64, error)
}

// Grabbed is one accepted hinted grab.
type Grabbed struct {
	Target   federation.Target
	Hinted   federation.HintedRelease
	Download int64
}

// NewSearcher searches through lib and grabs into q.
func NewSearcher(lib *Library, q *Queue) *Searcher {
	return &Searcher{lib: lib, queue: q, releases: map[domain.ObjectKey][]domain.Release{}}
}

// Answer makes the indexer with key answer rels to every search.
func (s *Searcher) Answer(key domain.ObjectKey, rels ...domain.Release) {
	guard.Do(&s.mu, func() { s.releases[key] = rels })
}

// Reject makes the profile reject a release with the reason fn returns
// ("" accepts).
func (s *Searcher) Reject(fn func(domain.Release) string) {
	guard.Do(&s.mu, func() { s.reject = fn })
}

// Grabbed lists the accepted hinted grabs.
func (s *Searcher) Grabbed() []Grabbed {
	return guard.Read(&s.mu, func() []Grabbed { return slices.Clone(s.grabbed) })
}

// Search records a normal search.
func (s *Searcher) Search(ctx context.Context, item domain.ItemRef) error {
	return s.lib.Search(ctx, item)
}

// SearchOne answers the indexer's releases.
func (s *Searcher) SearchOne(_ context.Context, _ federation.Target, ix domain.ObjectKey) ([]domain.Release, error) {
	return guard.Read(&s.mu, func() []domain.Release { return slices.Clone(s.releases[ix]) }), nil
}

func (s *Searcher) decide(h federation.HintedRelease) federation.Decision {
	if s.reject != nil {
		if why := s.reject(h.Release); why != "" {
			return federation.Decision{Reasons: []string{why}}
		}
	}
	return federation.Decision{Accepted: true}
}

// DecideHinted decides by the profile.
func (s *Searcher) DecideHinted(_ context.Context, _ federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	return guard.Read(&s.mu, func() federation.Decision { return s.decide(h) }), nil
}

// GrabHinted decides by the profile and queues an accepted release.
func (s *Searcher) GrabHinted(_ context.Context, t federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	s.mu.Lock()
	d := s.decide(h)
	s.mu.Unlock()
	if !d.Accepted {
		return d, nil
	}
	if h.Payload != nil && h.Payload.Kind == "peer" && s.addPeer != nil {
		id, err := s.addPeer(context.Background(), t, h)
		s.record(t, h, id)
		return d, err
	}
	id := s.queue.Put(store.StoredDownload{Download: domain.Download{Protocol: h.Release.Protocol, Title: h.Release.Title,
		Downloader: h.Downloader, State: domain.StateQueued, Links: []domain.DownloadLink{{Item: t.Item, Status: domain.LinkPending}}}},
		domain.Grab{ItemRefs: []domain.ItemRef{t.Item}, Release: h.Release, Downloader: h.Downloader, Replaces: h.Replaces})
	s.record(t, h, id)
	return d, nil
}

func (s *Searcher) record(t federation.Target, h federation.HintedRelease, id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grabbed = append(s.grabbed, Grabbed{Target: t, Hinted: h, Download: id})
}

// extend gives the node's service its queue, indexers and automation.
func (n *Node) extend(d *federation.Deps) {
	d.Queue, d.Indexers, d.Search = n.Queue, n.Indexers, n.Search
	n.extendTransfers(d)
}

// Import records that the node imported rel for items from a download sent
// by indexer ("" for a hand-added payload), and publishes import.completed.
func (n *Node) Import(kind domain.MediaKind, rel domain.Release, quality string, indexer domain.ObjectKey, items ...domain.ItemRef) int64 {
	if indexer != "" {
		rel.Indexers = []domain.IndexerRef{{Key: indexer}}
	}
	id := n.Queue.Put(store.StoredDownload{Download: domain.Download{Protocol: rel.Protocol, Kind: kind, Title: rel.Title, State: domain.StateImported}},
		domain.Grab{Kind: kind, ItemRefs: items, Release: rel, Decision: domain.Decision{Accepted: true, Quality: quality}})
	out := domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}
	for _, it := range items {
		out.Items = append(out.Items, domain.ImportItem{Item: it, Outcome: "imported", Quality: quality})
	}
	_, _ = n.Bus.Publish(domain.Event{Type: domain.EvImportCompleted, Kind: kind, Data: domain.ImportEventData{Outcome: out}})
	return id
}

// queueEvents are the download events the app hands to the federation.
var queueEvents = []domain.EventType{domain.EvImportCompleted, domain.EvSearchCompleted}

// wire records every byte the nodes send each other, decompressed.
type wire struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	cuts    []int // file range answers dropped after so many bytes
	corrupt int   // file range answers with a flipped byte
	ranged  int64 // file bytes received
}

// Wire is everything the nodes sent each other so far.
func (h *Harness) Wire() []byte {
	h.wire.mu.Lock()
	defer h.wire.mu.Unlock()
	return slices.Clone(h.wire.buf.Bytes())
}

func (w *wire) roundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		w.record(body, r.Header.Get("Content-Encoding") == "gzip")
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return resp, err
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	w.record(body, resp.Header.Get("Content-Encoding") == "gzip")
	resp.Body = w.faulted(r.URL.Path, body)
	return resp, nil
}

func (w *wire) record(body []byte, gzipped bool) {
	if gzipped {
		if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
			body, _ = io.ReadAll(zr)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(body)
}
