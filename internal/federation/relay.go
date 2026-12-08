// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"math"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// Relaying: every change this node holds is offered to every peer sharing
// its kind that is not known to hold it, so a change reaches a node through
// any path. A peer holds its own changes and the changes it sent here.

// heldBy raises what peer is known to hold by the changes it sent: per
// stream, as far as they continue its acknowledged counter without a gap
// (worker).
func (s *Service) heldBy(ctx context.Context, peer string, deltas []crdt.Delta) error {
	stored, err := s.d.Store.Vector(ctx, peer)
	if err != nil {
		return err
	}
	acked := vectorOf(stored)
	raised := sentVector(acked, deltas)
	if len(raised) == 0 {
		return nil
	}
	return s.acknowledge(ctx, peer, raised)
}

// sentVector is acked advanced over the counters of deltas, holding only
// the streams that moved (pure).
func sentVector(acked crdt.VersionVector, deltas []crdt.Delta) crdt.VersionVector {
	sent := map[crdt.Dot]bool{}
	for _, d := range deltas {
		sent[d.Dot] = true
	}
	out := crdt.VersionVector{}
	for d := range sent {
		v := crdt.VersionVector{d.Stream: acked[d.Stream]}
		if v.Advance(d.Stream, func(n uint64) bool { return sent[crdt.Dot{Stream: d.Stream, Counter: n}] }) {
			out[d.Stream] = v[d.Stream]
		}
	}
	return out
}

// pushFloor is the vector above which peer lacks changes: what it
// acknowledged, and every stream of held that the peer wrote itself, in any
// incarnation of its store (pure).
func pushFloor(acked, held crdt.VersionVector, peer string) crdt.VersionVector {
	out := acked.Clone()
	for s := range held {
		if s.Node() == peer {
			out[s] = math.MaxInt64
		}
	}
	return out
}

// unsentFloor is the vector above which peer lacks changes of the kinds it
// shares, and what it acknowledged of them (worker).
func (s *Service) unsentFloor(ctx context.Context, peer string, kinds []domain.MediaKind) (floor, acked crdt.VersionVector, err error) {
	stored, err := s.d.Store.Vector(ctx, peer)
	if err != nil {
		return nil, nil, err
	}
	held, err := s.seen(ctx, kinds)
	acked = vectorOf(stored).Only(kinds...)
	return pushFloor(acked, held, peer), acked, err
}
