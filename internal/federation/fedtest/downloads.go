package fedtest

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/store"
)

// Queue is a node's fake download queue: downloads with the grabs that
// sent them, and the removals asked of it.
type Queue struct {
	mu        sync.Mutex
	next      int64
	downloads map[int64]store.StoredDownload
	grabs     map[int64]domain.Grab
	removed   []Removal
}

// Removal is one Remove call.
type Removal struct {
	ID                     int64
	Cause                  string
	DeleteFiles, Blocklist bool
}

// NewQueue is an empty queue.
func NewQueue() *Queue {
	return &Queue{downloads: map[int64]store.StoredDownload{}, grabs: map[int64]domain.Grab{}}
}

// Put records a download sent by g and returns the download's id.
func (q *Queue) Put(d store.StoredDownload, g domain.Grab) int64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.next++
	g.ID, d.ID, d.GrabID = q.next, q.next, q.next
	q.downloads[d.ID], q.grabs[g.ID] = d, g
	return d.ID
}

// Update replaces a download as its client would report it.
func (q *Queue) Update(d store.StoredDownload) {
	with(&q.mu, func() { q.downloads[d.ID] = d })
}

// Get returns a download.
func (q *Queue) Get(_ context.Context, id int64) (store.StoredDownload, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	d, ok := q.downloads[id]
	if !ok {
		return d, fmt.Errorf("download %d not found", id)
	}
	return d, nil
}

// Grab returns a grab.
func (q *Queue) Grab(_ context.Context, id int64) (domain.Grab, bool, error) {
	g, ok := guard(&q.mu, func() (domain.Grab, bool) { g, ok := q.grabs[id]; return g, ok })
	return g, ok, nil
}

// Remove records the removal and drops the download.
func (q *Queue) Remove(_ context.Context, id int64, cause string, deleteFiles, blocklist bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.downloads[id]; !ok {
		return fmt.Errorf("download %d not found", id)
	}
	delete(q.downloads, id)
	q.removed = append(q.removed, Removal{ID: id, Cause: cause, DeleteFiles: deleteFiles, Blocklist: blocklist})
	return nil
}

// Removed lists the removals so far.
func (q *Queue) Removed() []Removal {
	return guard1(&q.mu, func() []Removal { return slices.Clone(q.removed) })
}

// Indexers is a node's fake set of running indexers.
type Indexers struct {
	mu       sync.Mutex
	ids      []federation.IndexerIdentity
	trackers map[string][]string
}

// NewIndexers runs the given indexers.
func NewIndexers(ids ...federation.IndexerIdentity) *Indexers {
	x := &Indexers{trackers: map[string][]string{}}
	for _, id := range ids {
		x.Run(id)
	}
	return x
}

// Run adds a running indexer; a public one's trackers become known.
func (x *Indexers) Run(id federation.IndexerIdentity) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.ids = append(x.ids, id)
	if id.Public {
		x.trackers[id.Def] = id.Trackers
	}
}

// Know makes a public definition's trackers known without running it.
func (x *Indexers) Know(def string, trackers ...string) {
	with(&x.mu, func() { x.trackers[def] = trackers })
}

// Identities lists the running indexers.
func (x *Indexers) Identities() []federation.IndexerIdentity {
	return guard1(&x.mu, func() []federation.IndexerIdentity { return slices.Clone(x.ids) })
}

// Trackers lists a public definition's trackers.
func (x *Indexers) Trackers(def string) []string {
	return guard1(&x.mu, func() []string { return x.trackers[def] })
}

// with runs f holding mu.
func with(mu *sync.Mutex, f func()) {
	mu.Lock()
	defer mu.Unlock()
	f()
}

// guard1 is f's result, read holding mu.
func guard1[T any](mu *sync.Mutex, f func() T) T {
	mu.Lock()
	defer mu.Unlock()
	return f()
}

// guard is f's results, read holding mu.
func guard[T, U any](mu *sync.Mutex, f func() (T, U)) (T, U) {
	mu.Lock()
	defer mu.Unlock()
	return f()
}
