// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// Compaction: a removal (and the adds it cancels) is dropped from the
// documents, and logged changes from the log, once this node and every
// peer sharing the kind have seen them. A forgotten peer no longer holds
// compaction back; the floor left behind keeps it from bringing compacted
// adds back, and peers below the floor are sent full state.

// Compact drops what every peer sharing the kind has seen.
func (s *Service) Compact(ctx context.Context) error {
	return s.do(ctx, CmdCompact, s.compact)
}

// Forget stops peer from holding compaction back until it says hello
// again, and compacts.
func (s *Service) Forget(ctx context.Context, peer string) error {
	return s.do(ctx, CmdForgetPeer, func(ctx context.Context) error {
		row, err := s.peerRow(ctx, peer)
		if err != nil {
			return err
		}
		row.Forgotten = true
		if err := s.d.Store.PutPeer(ctx, row); err != nil {
			return err
		}
		return s.compact(ctx)
	})
}

// compact raises the floors to what everyone has seen, prunes the log
// below them and compacts the documents (worker).
func (s *Service) compact(ctx context.Context) error {
	seen, acked, err := s.acknowledged(ctx)
	if err != nil {
		return err
	}
	stored, err := s.d.Store.Floor(ctx)
	if err != nil {
		return err
	}
	var peers []crdt.VersionVector
	for _, a := range acked {
		peers = append(peers, a.vector)
	}
	raised := raisedFloors(vectorOf(stored), crdt.Meet(append([]crdt.VersionVector{seen}, peers...)...))
	if len(raised) == 0 {
		return nil
	}
	for _, st := range slices.SortedFunc(maps.Keys(raised), func(a, b crdt.Stream) int { return cmp.Compare(a.String(), b.String()) }) {
		if err := s.d.Store.SetFloor(ctx, streamOf(st), raised[st]); err != nil {
			return err
		}
	}
	if _, err := s.d.Store.Prune(ctx); err != nil {
		return err
	}
	return s.compactItems(ctx, seen, peers)
}

// raisedFloors lists the streams whose agreed counter is above the floor
// (pure).
func raisedFloors(floor, agreed crdt.VersionVector) crdt.VersionVector {
	out := crdt.VersionVector{}
	for st, n := range agreed {
		if n > floor[st] {
			out[st] = n
		}
	}
	return out
}

// ackedBy is what a peer acknowledged.
type ackedBy struct {
	peer   string
	vector crdt.VersionVector
}

// acknowledged is this node's seen vector and, per peer that holds
// compaction back, what it acknowledged, completed with this node's
// counters for the kinds it does not share (it never sees those).
func (s *Service) acknowledged(ctx context.Context) (crdt.VersionVector, []ackedBy, error) {
	stored, err := s.d.Store.Vector(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	seen := vectorOf(stored)
	holding, err := s.holding(ctx)
	if err != nil {
		return nil, nil, err
	}
	var acked []ackedBy
	for _, p := range holding {
		v, err := s.d.Store.Vector(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		acked = append(acked, ackedBy{p.ID, scoped(vectorOf(v), seen, p.Kinds)})
	}
	return seen, acked, nil
}

// holding lists, in id order, the configured peers that are not forgotten.
func (s *Service) holding(ctx context.Context) ([]config.FederationPeer, error) {
	rows, err := s.d.Store.Peers(ctx)
	if err != nil {
		return nil, err
	}
	forgotten := map[string]bool{}
	for _, r := range rows {
		forgotten[r.NodeID] = r.Forgotten
	}
	peers := s.d.Config().Peers
	var out []config.FederationPeer
	for _, id := range slices.Sorted(maps.Keys(peers)) {
		if !forgotten[id] {
			out = append(out, peers[id])
		}
	}
	return out, nil
}

// scoped is a peer's acknowledged vector with seen's counters for the
// streams of kinds it does not share (pure).
func scoped(acked, seen crdt.VersionVector, kinds []domain.MediaKind) crdt.VersionVector {
	out := acked.Only(kinds...)
	for st, n := range seen {
		if !slices.Contains(kinds, st.Kind) {
			out[st] = n
		}
	}
	return out
}

// compactItems compacts every document holding removals (worker).
func (s *Service) compactItems(ctx context.Context, seen crdt.VersionVector, acked []crdt.VersionVector) error {
	for after := ""; ; {
		rows, err := s.d.Store.Items(ctx, "", after, pageSize)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, r := range rows {
			if err := s.compactItem(ctx, r.Doc, seen, acked); err != nil {
				return err
			}
		}
		after = rows[len(rows)-1].Key
	}
}

func (s *Service) compactItem(ctx context.Context, doc string, seen crdt.VersionVector, acked []crdt.VersionVector) error {
	var it crdt.Item
	if err := json.Unmarshal([]byte(doc), &it); err != nil {
		return err
	}
	out := crdt.Compact(it, seen, acked)
	if len(out.Removed) == len(it.Removed) {
		return nil
	}
	return putItem(ctx, s.d.Store, out)
}
