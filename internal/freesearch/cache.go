// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Result bounds: each indexer adds at most PerIndexer releases to a search
// and a search keeps at most PerSearch; the last Keep searches are kept for
// KeepFor so a result can still be decided and grabbed.
const (
	PerIndexer = 500
	PerSearch  = 3000
	Keep       = 2
	KeepFor    = time.Hour
)

// Results keeps the releases of the last few free searches in memory, by
// release id, so the one the owner picks can be grabbed. Download links
// never leave the server, so the browser cannot send a release back.
type Results struct {
	mu       sync.Mutex
	searches []*batch // oldest first
	now      func() time.Time
	log      *slog.Logger
}

// batch is one search's releases.
type batch struct {
	at   time.Time
	byID map[string]domain.Release
}

// NewResults returns an empty store; nothing is allocated until a search.
func NewResults(now func() time.Time, log *slog.Logger) *Results {
	return &Results{now: now, log: log}
}

// Start begins a new search's batch, dropping expired searches and the
// oldest beyond Keep.
func (r *Results) Start() *batch {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expire()
	r.drop(len(r.searches) - (Keep - 1))
	b := &batch{at: r.now(), byID: map[string]domain.Release{}}
	r.searches = append(r.searches, b)
	return b
}

// Put keeps a release of a search; the first copy of an id wins. It is
// false when the search is full.
func (r *Results) Put(b *batch, rel domain.Release) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := b.byID[rel.ID]; ok {
		return true
	}
	if len(b.byID) >= PerSearch {
		return false
	}
	b.byID[rel.ID] = rel
	return true
}

// Get finds a kept release by id, newest search first.
func (r *Results) Get(id string) (domain.Release, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expire()
	for i := len(r.searches) - 1; i >= 0; i-- {
		if rel, ok := r.searches[i].byID[id]; ok {
			return rel, true
		}
	}
	return domain.Release{}, false
}

// expire drops the searches older than KeepFor.
func (r *Results) expire() {
	cut := r.now().Add(-KeepFor)
	n := 0
	for n < len(r.searches) && r.searches[n].at.Before(cut) {
		n++
	}
	r.drop(n)
}

// drop forgets the n oldest searches; none when n is not positive.
func (r *Results) drop(n int) {
	if n <= 0 {
		return
	}
	releases := 0
	for _, b := range r.searches[:n] {
		releases += len(b.byID)
	}
	r.searches = append([]*batch(nil), r.searches[n:]...)
	r.log.Debug("free search results dropped", "searches", n, "releases", releases)
}
