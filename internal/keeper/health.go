// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// clientHealth is what the keeper remembers of a client's last sync.
type clientHealth struct {
	lastSync   *time.Time
	lastError  string
	archived   int
	backfilled bool // the first sync of the client is done
	clientWait time.Duration
}

// healthBook is the keeper's only state between runs.
type healthBook struct {
	mu sync.Mutex
	m  map[domain.ObjectKey]clientHealth
}

// locked runs f holding the book's lock.
func (b *healthBook) locked(f func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f()
}

func (b *healthBook) get(key domain.ObjectKey) (h clientHealth) {
	b.locked(func() { h = b.m[key] })
	return h
}

func (b *healthBook) update(key domain.ObjectKey, f func(*clientHealth)) {
	b.locked(func() {
		h := b.m[key]
		f(&h)
		b.m[key] = h
	})
}

// LifecycleView is a client's torrent lifecycle: its settings and how its
// last sync went.
type LifecycleView struct {
	Supported               bool       `json:"supported"`
	AutoRemove              bool       `json:"autoRemove"`
	KeepSeeding             []string   `json:"keepSeeding"`
	SeedQueueLimit          string     `json:"seedQueueLimit"`
	EffectiveSeedQueueLimit int64      `json:"effectiveSeedQueueLimit"` // seconds; 0 = never
	LastSync                *time.Time `json:"lastSync,omitempty"`
	LastError               string     `json:"lastError,omitempty"`
	Archived                int        `json:"archived"`
	Backfilled              bool       `json:"backfilled"`
}

// Lifecycle describes a client's torrent lifecycle; the client's own
// seeding limit is the one its last sync read.
func (s *Service) Lifecycle(_ context.Context, client domain.ObjectKey) LifecycleView {
	eff := s.d.Config().Effective(client)
	h := s.health.get(client)
	_, ok := s.client(client)
	return LifecycleView{Supported: ok, AutoRemove: eff.AutoRemove, KeepSeeding: eff.KeepSeeding,
		SeedQueueLimit: eff.SeedQueueLimit.String(), EffectiveSeedQueueLimit: int64(eff.SeedQueueLimit.Resolve(h.clientWait) / time.Second),
		LastSync: h.lastSync, LastError: h.lastError, Archived: h.archived, Backfilled: h.backfilled}
}
