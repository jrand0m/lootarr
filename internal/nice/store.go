// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Entry is one indexer's stored answer to one request.
type Entry struct {
	Indexer domain.ObjectKey
	Key     string // Key of the request
	Scope   string // Scope of the request
	Season  int
	// Narrowed is true for a request that named episodes; such an answer
	// never stands in for another request.
	Narrowed bool
	// Complete says the indexer vouched the answer holds everything it has.
	Complete bool
	StoredAt time.Time
	// SwarmAt is when the seeder counts were last asked (StoredAt at first).
	SwarmAt  time.Time
	Releases []domain.Release
}

// Store keeps stored answers. Expired answers are dropped on every Put and
// at most max answers are kept, the newest.
type Store interface {
	Put(ctx context.Context, e Entry, expire time.Time, max int) error
	// Exact is the newest answer to exactly this request stored since.
	Exact(ctx context.Context, indexer domain.ObjectKey, key string, since time.Time) (Entry, bool, error)
	// Wider is the newest complete, not narrowed answer of the scope for the
	// season (0 = the whole series) stored since.
	Wider(ctx context.Context, indexer domain.ObjectKey, scope string, season int, since time.Time) (Entry, bool, error)
	// Swarm replaces an answer's releases with fresh seeder counts.
	Swarm(ctx context.Context, indexer domain.ObjectKey, key string, rels []domain.Release, at time.Time) error
}

// Memory is a Store in memory (tests and a missing database).
type Memory struct {
	mu      sync.Mutex
	entries []Entry
}

// Put stores an answer, replacing the one for the same request.
func (m *Memory) Put(_ context.Context, e Entry, expire time.Time, max int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = slices.DeleteFunc(m.entries, func(x Entry) bool {
		return (x.Indexer == e.Indexer && x.Key == e.Key) || x.StoredAt.Before(expire)
	})
	m.entries = append(m.entries, e)
	slices.SortStableFunc(m.entries, func(a, b Entry) int { return b.StoredAt.Compare(a.StoredAt) })
	m.entries = m.entries[:min(len(m.entries), max)]
	return nil
}

func (m *Memory) find(match func(Entry) bool) (Entry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries { // newest first
		if match(e) {
			e.Releases = slices.Clone(e.Releases)
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

// Exact finds the answer to exactly this request.
func (m *Memory) Exact(_ context.Context, ix domain.ObjectKey, key string, since time.Time) (Entry, bool, error) {
	return m.find(func(e Entry) bool { return e.Indexer == ix && e.Key == key && !e.StoredAt.Before(since) })
}

// Wider finds a complete answer that stands in for the season.
func (m *Memory) Wider(_ context.Context, ix domain.ObjectKey, scope string, season int, since time.Time) (Entry, bool, error) {
	return m.find(func(e Entry) bool {
		return e.Indexer == ix && e.Scope == scope && e.Season == season && e.Complete && !e.Narrowed && !e.StoredAt.Before(since)
	})
}

// Swarm replaces an answer's releases.
func (m *Memory) Swarm(_ context.Context, ix domain.ObjectKey, key string, rels []domain.Release, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, e := range m.entries {
		if e.Indexer == ix && e.Key == key {
			m.entries[i].Releases, m.entries[i].SwarmAt = slices.Clone(rels), at
		}
	}
	return nil
}
