// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// originFederation is the change origin of everything applied from a peer.
const originFederation = "federation"

// baseline is what this node last saw or wrote for an item.
type baseline struct {
	localID    int64 // 0: not in the library
	fields     Fields
	dots       []crdt.Dot // the add tags the library reflects
	pending    Fields     // a peer's values the library cannot take yet
	suppressed bool       // grow-only: removed here, not to be re-added here
	applyErr   string
}

func baselineOf(o store.FedObserved, ok bool) baseline {
	b := baseline{fields: Fields{}, pending: Fields{}}
	if !ok {
		return b
	}
	b.localID, b.suppressed, b.applyErr = o.LocalID, o.Suppressed, o.ApplyError
	_ = json.Unmarshal([]byte(o.Projection), &b.fields)
	_ = json.Unmarshal([]byte(o.Dots), &b.dots)
	_ = json.Unmarshal([]byte(o.Pending), &b.pending)
	return b
}

func (b baseline) row(key crdt.ItemKey) store.FedObserved {
	enc := func(v any) string { j, _ := json.Marshal(v); return string(j) }
	dots := b.dots
	if dots == nil {
		dots = []crdt.Dot{}
	}
	return store.FedObserved{ItemKey: key.String(), LocalKind: string(key.Kind()), LocalID: b.localID, Projection: enc(b.fields),
		Dots: enc(dots), Pending: enc(b.pending), Suppressed: b.suppressed, ApplyError: b.applyErr}
}

// localOps is what a node's own library changes amount to (pure).
type localOps struct {
	add, remove bool
	sets        []Change
}

// opsOf compares the live projection with the baseline. A new local item
// is an add (unless the document already has it); a vanished one a removal
// of the observed adds; changed fields are sets, except fields a peer's
// value waits for (pending) and fields new to the baseline that a peer
// already set (a metadata refresh created them here: the peer's intent
// wins). Turning monitoring back on for an item the federation removed
// adds it again.
func opsOf(b baseline, cur Projection, doc crdt.Item) localOps {
	switch {
	case cur.Present && b.localID == 0:
		return localOps{add: !doc.Present(), sets: capturable(b, cur, doc)}
	case !cur.Present && b.localID != 0:
		return localOps{remove: true}
	case cur.Present:
		return localOps{add: rewanted(b, cur, doc), sets: capturable(b, cur, doc)}
	}
	return localOps{}
}

func capturable(b baseline, cur Projection, doc crdt.Item) []Change {
	var out []Change
	for _, c := range Diff(b.fields, cur.Fields) {
		_, pending := b.pending[c.Field]
		_, seen := b.fields[c.Field]
		_, remote := doc.Fields[c.Field]
		if !pending && (seen || !remote) {
			out = append(out, c)
		}
	}
	return out
}

func rewanted(b baseline, cur Projection, doc crdt.Item) bool {
	on := []byte("true")
	return !doc.Present() && bytes.Equal(cur.Fields[fMonitored], on) && !bytes.Equal(b.fields[fMonitored], on)
}

// OnEvent captures the local changes an item event announces, and runs a
// reconcile scan after a migration. Changes applied from peers and History
// copied by a migration are not captured.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	switch {
	case !s.running():
	case ev.Type == domain.EvMigrationComplete:
		s.reconcileSoon()
	case captured(ev):
		for _, it := range ev.Items {
			s.captureRef(ctx, it.Ref)
		}
	}
}

func captured(ev domain.Event) bool {
	if ev.Imported || !slices.Contains([]domain.EventType{domain.EvItemAdded, domain.EvItemUpdated, domain.EvItemDeleted}, ev.Type) {
		return false
	}
	d, _ := ev.Data.(domain.ItemEventData)
	return d.Origin != originFederation
}

// OnDropped runs a reconcile scan after item events were lost.
func (s *Service) OnDropped(context.Context) { s.reconcileSoon() }

func (s *Service) reconcileSoon() {
	s.spawn(func(ctx context.Context) {
		if err := s.Reconcile(ctx); err != nil && s.running() {
			s.d.Log.Warn("federation: reconcile", "err", err)
		}
	})
}

// captures reports whether kind is shared with some peer.
func (s *Service) captures(kind domain.MediaKind) bool {
	for _, p := range s.d.Config().Peers {
		if slices.Contains(p.Kinds, kind) {
			return s.lib(kind) != nil
		}
	}
	return false
}

func (s *Service) captureRef(ctx context.Context, ref domain.ItemRef) {
	if !s.captures(ref.Kind) {
		return
	}
	lib := s.lib(ref.Kind)
	err := s.do(ctx, CmdCaptureItem, func(ctx context.Context) error {
		id, ok := lib.owner(ctx, ref)
		if !ok {
			return nil
		}
		return s.captureLocal(ctx, lib, ref.Kind, id)
	})
	if err != nil && !errors.Is(err, ErrStopped) {
		s.d.Log.Warn("federation: capture", "item", ref.String(), "err", err)
	}
}

// captureLocal processes a library item by its local id (worker).
func (s *Service) captureLocal(ctx context.Context, lib library, kind domain.MediaKind, id int64) error {
	live, err := lib.read(ctx, id)
	if errors.Is(err, errGone) {
		obs, ok, err := s.d.Store.ObservedByLocal(ctx, string(kind), id)
		if err != nil || !ok {
			return err
		}
		k, err := crdt.ParseItemKey(obs.ItemKey)
		if err != nil {
			return err
		}
		return s.process(ctx, k, &Projection{Key: k})
	}
	if err != nil {
		return err
	}
	return s.process(ctx, live.Key, &live)
}

// Reconcile captures every library item of the shared kinds and notices
// items deleted while no event reached the federation.
func (s *Service) Reconcile(ctx context.Context) error {
	return s.reconcileKinds(ctx, replicatedKinds)
}

// replicatedKinds are the kinds with a library port.
var replicatedKinds = []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic}

// reconcileKinds is the reconcile scan limited to kinds.
func (s *Service) reconcileKinds(ctx context.Context, kinds []domain.MediaKind) error {
	scanned := func(k domain.MediaKind) bool { return slices.Contains(kinds, k) && s.captures(k) }
	seen := map[string]bool{}
	for _, kind := range kinds {
		if !scanned(kind) {
			continue
		}
		err := s.lib(kind).each(ctx, func(p Projection) error {
			seen[p.Key.String()] = true
			return s.do(ctx, CmdReconcile, func(ctx context.Context) error { return s.process(ctx, p.Key, &p) })
		})
		if err != nil {
			return err
		}
	}
	return s.reconcileGone(ctx, seen, scanned)
}

// reconcileGone processes the items of the scanned kinds the baseline holds
// in the library that the scan did not find.
func (s *Service) reconcileGone(ctx context.Context, seen map[string]bool, scanned func(domain.MediaKind) bool) error {
	rows, err := s.d.Store.ObservedAll(ctx)
	if err != nil {
		return err
	}
	for _, o := range rows {
		k, err := crdt.ParseItemKey(o.ItemKey)
		if err != nil || o.LocalID == 0 || seen[o.ItemKey] || !scanned(k.Kind()) {
			continue
		}
		if err := s.do(ctx, CmdReconcile, func(ctx context.Context) error { return s.process(ctx, k, nil) }); err != nil {
			return err
		}
	}
	return nil
}

// process brings one item up to date (worker): first the local changes
// against the baseline become changes of this node, then the replicated
// state is applied to the library, and the values written become the new
// baseline. live is the item's projection when the caller just read it. An
// item that fails is left pending and retried on the next sync.
func (s *Service) process(ctx context.Context, key crdt.ItemKey, live *Projection) error {
	err := s.processItem(ctx, key, live)
	if err != nil {
		s.markPending(ctx, key, err)
	}
	return err
}

// markPending keeps the item's baseline and records why it failed (worker).
func (s *Service) markPending(ctx context.Context, key crdt.ItemKey, cause error) {
	obs, ok, err := s.d.Store.Observed(ctx, key.String())
	if err == nil {
		b := baselineOf(obs, ok)
		b.applyErr = cause.Error()
		err = s.d.Store.PutObserved(ctx, b.row(key))
	}
	if err != nil {
		s.d.Log.Warn("federation: mark pending", "item", key.String(), "err", err)
	}
}

func (s *Service) processItem(ctx context.Context, key crdt.ItemKey, live *Projection) error {
	lib := s.lib(key.Kind())
	if lib == nil {
		return nil
	}
	obs, ok, err := s.d.Store.Observed(ctx, key.String())
	if err != nil {
		return err
	}
	b := baselineOf(obs, ok)
	cur, err := s.current(ctx, lib, key, b, live)
	if err != nil {
		return err
	}
	doc, err := s.captureOps(ctx, key, b, cur)
	if err != nil {
		return err
	}
	next := s.apply(ctx, lib, key, b, cur, doc)
	return s.d.Store.PutObserved(ctx, next.row(key))
}

// current is the item's live projection; an item not in the library is
// absent.
func (s *Service) current(ctx context.Context, lib library, key crdt.ItemKey, b baseline, live *Projection) (Projection, error) {
	if live != nil {
		return *live, nil
	}
	if b.localID == 0 {
		return Projection{Key: key}, nil
	}
	p, err := lib.read(ctx, b.localID)
	if errors.Is(err, errGone) {
		return Projection{Key: key}, nil
	}
	return p, err
}

// captureOps turns the local changes into this node's changes, merges them
// and returns the item's document.
func (s *Service) captureOps(ctx context.Context, key crdt.ItemKey, b baseline, cur Projection) (crdt.Item, error) {
	doc, err := loadItem(ctx, s.d.Store, key)
	if err != nil {
		return doc, err
	}
	deltas, err := s.issue(key, b, opsOf(b, cur, doc))
	if err != nil || len(deltas) == 0 {
		return doc, err
	}
	if _, err := s.mergeDeltas(ctx, deltas); err != nil {
		return doc, err
	}
	s.schedulePush()
	return loadItem(ctx, s.d.Store, key)
}

// issue writes local ops as changes of this node.
func (s *Service) issue(key crdt.ItemKey, b baseline, ops localOps) ([]crdt.Delta, error) {
	var out []crdt.Delta
	if ops.add {
		out = append(out, s.writer.Add(key))
		s.wantedArrived() // a peer may hold it already
	}
	if ops.remove {
		if d, ok := s.writer.Remove(key, b.dots); ok {
			out = append(out, d)
		}
	}
	for _, c := range ops.sets {
		d, err := s.writer.Set(key, c.Field, c.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// lib is the library of a replicated kind; nil when the kind has no port.
func (s *Service) lib(kind domain.MediaKind) library {
	switch {
	case kind == domain.KindMovie && s.d.Movies != nil:
		return movieLib{s.d.Movies}
	case kind == domain.KindTV && s.d.TV != nil:
		return tvLib{s.d.TV}
	case kind == domain.KindMusic && s.d.Music != nil:
		return musicLib{s.d.Music}
	}
	return nil
}
