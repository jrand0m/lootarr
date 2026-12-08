// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// ErrKindNotShared rejects changes of a kind this node does not share with
// the peer that sent them.
var ErrKindNotShared = errors.New("kind not shared with this peer")

// topLevel are the fields whose changes are a user's intent about the whole
// item; child fields (seasons, episodes, albums) are also created by
// metadata refreshes and never count.
var topLevel = []string{"monitored", "profile", "monitorNew", "minAvailability"}

// Merge joins changes received from peer (its own or relayed ones), applies
// the items they touched and returns this node's seen vector for the kinds
// it shares with that peer. A change of any other kind rejects the whole
// batch.
func (s *Service) Merge(ctx context.Context, peer string, deltas []crdt.Delta) (crdt.VersionVector, error) {
	kinds := s.sharedWith(peer)
	if err := checkKinds(deltas, kinds); err != nil {
		return nil, err
	}
	deltas = s.checkedHints(deltas)
	var ack crdt.VersionVector
	err := s.do(ctx, CmdMergeDeltas, func(ctx context.Context) error {
		touched, err := s.mergeDeltas(ctx, deltas)
		if err == nil {
			err = s.heldBy(ctx, peer, deltas)
		}
		if err != nil {
			return err
		}
		if len(touched) > 0 {
			s.schedulePush() // relay what is new here
		}
		writers := newestWriters(deltas)
		for _, k := range touched {
			// The changes are stored; an item the library cannot take now is
			// retried with the pending ones, never by the sender.
			s.warnErr("apply", s.process(withWriter(ctx, writers[k]), k, nil), "item", k.String())
		}
		s.warnErr("hint arrival", s.hintsArrived(ctx, deltas))
		ack, err = s.seen(ctx, kinds)
		return err
	})
	return ack, err
}

// newestWriters names, per item, the node that wrote the newest of the
// received changes: History credits it, also for a removal, which leaves no
// stamp of its own in the document.
func newestWriters(deltas []crdt.Delta) map[crdt.ItemKey]string {
	at := map[crdt.ItemKey]crdt.HLC{}
	writers := map[crdt.ItemKey]string{}
	for _, d := range deltas {
		k := d.Item.Key
		if prev, ok := at[k]; !ok || d.Stamp.Compare(prev) > 0 {
			at[k], writers[k] = d.Stamp, d.Dot.Stream.Node()
		}
	}
	return writers
}

type writerKey struct{}

// withWriter carries the node whose change is being applied; "" leaves the
// document's newest stamp to name it.
func withWriter(ctx context.Context, node string) context.Context {
	return context.WithValue(ctx, writerKey{}, node)
}

// sharedWith lists the kinds this node shares with peer.
func (s *Service) sharedWith(peer string) []domain.MediaKind {
	return s.d.Config().Peers[peer].Kinds
}

func checkKinds(deltas []crdt.Delta, kinds []domain.MediaKind) error {
	for _, d := range deltas {
		if !slices.Contains(kinds, d.Dot.Stream.Kind) {
			return fmt.Errorf("%w: %s", ErrKindNotShared, d.Dot.Stream.Kind)
		}
	}
	return nil
}

// seen is this node's seen vector restricted to kinds.
func (s *Service) seen(ctx context.Context, kinds []domain.MediaKind) (crdt.VersionVector, error) {
	v, err := s.d.Store.Vector(ctx, "")
	return vectorOf(v).Only(kinds...), err
}

// mergeDeltas joins changes (received or local) into their documents, logs
// them and advances the seen vector, all in one transaction. A change the
// vector covers or the log holds is skipped. It returns the items whose
// documents changed, in first-seen order.
func (s *Service) mergeDeltas(ctx context.Context, deltas []crdt.Delta) ([]crdt.ItemKey, error) {
	stored, err := s.d.Store.Vector(ctx, "")
	if err != nil {
		return nil, err
	}
	floor, err := s.d.Store.Floor(ctx)
	if err != nil {
		return nil, err
	}
	seen := vectorOf(stored)
	m := merger{s: s, seen: seen, causal: seen.Join(vectorOf(floor))}
	err = s.d.Store.MergeTx(ctx, func(tx store.FedTx) error {
		m.tx = tx
		for _, d := range deltas {
			if err := m.one(ctx, d); err != nil {
				return err
			}
		}
		return tx.SetVector(ctx, "", storedVector(m.seen))
	})
	return m.touched, err
}

// merger is one merge transaction.
type merger struct {
	s       *Service
	tx      store.FedTx
	seen    crdt.VersionVector
	causal  crdt.VersionVector // seen joined with the floors before the batch
	touched []crdt.ItemKey
}

func (m *merger) one(ctx context.Context, d crdt.Delta) error {
	if m.seen.Covers(d.Dot) {
		return nil
	}
	body, err := json.Marshal(d)
	if err != nil {
		return err
	}
	added, err := m.tx.AppendChange(ctx, store.FedChange{Origin: d.Dot.Stream.Origin, Kind: string(d.Dot.Stream.Kind),
		Counter: d.Dot.Counter, Stamp: d.Stamp.String(), ItemKey: d.Item.Key.String(), Delta: string(body),
		ReceivedAt: m.s.clock.Now()})
	if err != nil || !added {
		return err
	}
	if d.Dot.Stream.Origin != m.s.node.origin {
		m.s.node.clock.Observe(d.Stamp)
	}
	if err := m.join(ctx, d); err != nil {
		return err
	}
	m.seen.Advance(d.Dot.Stream, func(n uint64) bool {
		held, err := m.tx.HasChange(ctx, d.Dot.Stream.Origin, string(d.Dot.Stream.Kind), n)
		return err == nil && held
	})
	if !slices.Contains(m.touched, d.Item.Key) {
		m.touched = append(m.touched, d.Item.Key)
	}
	return nil
}

// join merges a change into its item's document.
func (m *merger) join(ctx context.Context, d crdt.Delta) error {
	it, err := loadItem(ctx, m.tx, d.Item.Key)
	if err != nil {
		return err
	}
	return putItem(ctx, m.tx, crdt.Join(it, m.causal, d.Item))
}

// itemReader reads documents (the store, or a merge transaction).
type itemReader interface {
	Item(ctx context.Context, key string) (store.FedItem, bool, error)
}

// loadItem reads a document; an unknown item is the empty, absent one.
func loadItem(ctx context.Context, r itemReader, key crdt.ItemKey) (crdt.Item, error) {
	row, ok, err := r.Item(ctx, key.String())
	if err != nil || !ok {
		return crdt.NewItem(key), err
	}
	var it crdt.Item
	if err := json.Unmarshal([]byte(row.Doc), &it); err != nil {
		return crdt.Item{}, fmt.Errorf("stored document %s: %w", key, err)
	}
	return it, nil
}

// itemWriter stores documents (the store, or a merge transaction).
type itemWriter interface {
	PutItem(ctx context.Context, it store.FedItem) error
}

func putItem(ctx context.Context, tx itemWriter, it crdt.Item) error {
	doc, err := json.Marshal(it)
	if err != nil {
		return err
	}
	return tx.PutItem(ctx, store.FedItem{Key: it.Key.String(), Kind: string(it.Key.Kind()), Present: it.Present(),
		Intent: intentOf(it), Doc: string(doc)})
}

// intentOf is the newest stamp of a user's intent about the item: its add
// tags and top-level fields ("" when there is none).
func intentOf(it crdt.Item) string {
	newest := intentStamp(it)
	if newest.IsZero() {
		return ""
	}
	return newest.String()
}

func later(a, b crdt.HLC) crdt.HLC {
	if b.Compare(a) > 0 {
		return b
	}
	return a
}
