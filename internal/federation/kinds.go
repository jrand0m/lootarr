// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Kinds shared live: the service remembers which kinds it captures and
// which kinds it shares with which peer. After a live configuration change
// a kind captured for the first time gets the reconcile scan (its existing
// library is logged without a restart), and a kind newly shared with a peer
// starts that peer's backfill of the kind afresh.

// sharePair is a kind shared with a peer.
type sharePair struct {
	peer string
	kind domain.MediaKind
}

// shareState is what the service shared when it last looked.
type shareState struct {
	mu    sync.Mutex
	kinds map[domain.MediaKind]bool
	pairs map[sharePair]bool
}

// update remembers the current shares and returns what was not shared before.
func (st *shareState) update(kinds map[domain.MediaKind]bool, pairs map[sharePair]bool) ([]domain.MediaKind, []sharePair) {
	st.mu.Lock()
	defer st.mu.Unlock()
	var newKinds []domain.MediaKind
	for _, k := range slices.Sorted(maps.Keys(kinds)) {
		if !st.kinds[k] {
			newKinds = append(newKinds, k)
		}
	}
	var newPairs []sharePair
	for p := range pairs {
		if !st.pairs[p] {
			newPairs = append(newPairs, p)
		}
	}
	slices.SortFunc(newPairs, comparePairs)
	st.kinds, st.pairs = kinds, pairs
	return newKinds, newPairs
}

func comparePairs(a, b sharePair) int {
	return cmp.Or(strings.Compare(a.peer, b.peer), strings.Compare(string(a.kind), string(b.kind)))
}

// currentShares are the kinds captured now and the (peer, kind) pairs
// shared now, for the kinds with a library port.
func (s *Service) currentShares() (map[domain.MediaKind]bool, map[sharePair]bool) {
	kinds, pairs := map[domain.MediaKind]bool{}, map[sharePair]bool{}
	for id, p := range s.d.Config().Peers {
		for _, k := range p.Kinds {
			if s.lib(k) != nil {
				kinds[k], pairs[sharePair{id, k}] = true, true
			}
		}
	}
	return kinds, pairs
}

// Reconfigured follows a live configuration change: kinds captured for the
// first time are scanned, kinds newly shared with a peer restart its
// backfill of them.
func (s *Service) Reconfigured(context.Context) {
	if !s.running() {
		return
	}
	kinds, pairs := s.shared.update(s.currentShares())
	if len(kinds) > 0 {
		s.spawn(func(ctx context.Context) { s.warnErr("reconcile added kinds", s.reconcileKinds(ctx, kinds)) })
	}
	for _, p := range pairs {
		if s.backfills(p.peer) {
			s.spawn(func(ctx context.Context) { s.warnErr("start backfill", s.StartExperiment(ctx, p.peer, p.kind)) })
		}
	}
}
