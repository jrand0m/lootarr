// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// Full state: a peer whose view of a kind is below this node's floor (the
// changes it lacks were pruned), or one joining, pages the documents of the
// kind instead. The receiver joins every page with the vector of the first
// one as the sender's context, and only after the last page raises its own
// floor and seen vector to that vector: a transfer broken midway promises
// nothing it does not hold, and is simply done again.

type stateResponse struct {
	Items  []crdt.Item        `json:"items"`
	Next   string             `json:"next"`
	Vector crdt.VersionVector `json:"vector"`
}

// stateQuery is a parsed state request.
type stateQuery struct {
	kind  domain.MediaKind
	after string
	limit int
}

func parseStateQuery(q url.Values, shared []domain.MediaKind) (stateQuery, error) {
	out := stateQuery{kind: domain.MediaKind(q.Get("kind")), after: q.Get("after"), limit: pageSize}
	if !slices.Contains(shared, out.kind) {
		return out, fmt.Errorf("%w: %q", ErrKindNotShared, out.kind)
	}
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 {
			return out, badRequest(errors.New("limit must be a positive number"))
		}
		out.limit = min(n, pageSize)
	}
	return out, nil
}

func (s *Service) serveState(w http.ResponseWriter, r *http.Request, peer string) {
	if s.refusedPaused(w, r, peer) {
		return
	}
	q, err := parseStateQuery(r.URL.Query(), s.sharedWith(peer))
	var out stateResponse
	if err == nil {
		out, err = s.statePage(r.Context(), q)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, r, out)
}

// statePage reads the vector before the documents: every change it covers
// is in them.
func (s *Service) statePage(ctx context.Context, q stateQuery) (stateResponse, error) {
	vector, err := s.seen(ctx, []domain.MediaKind{q.kind})
	if err != nil {
		return stateResponse{}, err
	}
	rows, err := s.d.Store.Items(ctx, string(q.kind), q.after, q.limit+1)
	if err != nil {
		return stateResponse{}, err
	}
	out := stateResponse{Items: []crdt.Item{}, Vector: vector}
	if len(rows) > q.limit {
		rows = rows[:q.limit]
		out.Next = rows[len(rows)-1].Key
	}
	for _, row := range rows {
		var it crdt.Item
		if err := json.Unmarshal([]byte(row.Doc), &it); err != nil {
			return stateResponse{}, err
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// fetchState pages a kind's full state from p, joins it and adopts it.
func (s *Service) fetchState(ctx context.Context, p config.FederationPeer, kind domain.MediaKind) error {
	var first crdt.VersionVector
	for after := ""; ; {
		var page stateResponse
		path := "/federation/v1/state?" + url.Values{"kind": {string(kind)}, "after": {after}, "limit": {strconv.Itoa(pageSize)}}.Encode()
		if err := s.request(ctx, p, path, nil, &page); err != nil {
			return err
		}
		if first == nil {
			first = page.Vector.Only(kind)
		}
		if err := s.mergeState(ctx, kind, page.Items, first); err != nil {
			return err
		}
		if page.Next <= after {
			break
		}
		after = page.Next
	}
	return s.do(ctx, CmdMergeState, func(ctx context.Context) error { return s.adopt(ctx, first) })
}

// mergeState joins a page of documents of kind sent with context theirs,
// and applies them (worker).
func (s *Service) mergeState(ctx context.Context, kind domain.MediaKind, items []crdt.Item, theirs crdt.VersionVector) error {
	for _, it := range items {
		if it.Key.Kind() != kind {
			return fmt.Errorf("%w: %s in a %s page", ErrKindNotShared, it.Key, kind)
		}
	}
	return s.do(ctx, CmdMergeState, func(ctx context.Context) error {
		mine, err := s.causal(ctx)
		if err != nil {
			return err
		}
		for _, in := range items {
			if err := s.joinDocument(ctx, mine, s.checkedItem(in), theirs); err != nil {
				return err
			}
		}
		return nil
	})
}

// causal is this node's causal context: its seen vector and its floors.
func (s *Service) causal(ctx context.Context) (crdt.VersionVector, error) {
	seen, err := s.d.Store.Vector(ctx, "")
	if err != nil {
		return nil, err
	}
	floor, err := s.d.Store.Floor(ctx)
	return vectorOf(seen).Join(vectorOf(floor)), err
}

func (s *Service) joinDocument(ctx context.Context, mine crdt.VersionVector, in crdt.Item, theirs crdt.VersionVector) error {
	local, err := loadItem(ctx, s.d.Store, in.Key)
	if err != nil {
		return err
	}
	s.node.clock.Observe(newestStamp(in))
	if err := putItem(ctx, s.d.Store, crdt.JoinState(local, mine, in, theirs)); err != nil {
		return err
	}
	s.warnErr("apply", s.process(ctx, in.Key, nil), "item", in.Key.String())
	return nil
}

// adopt raises the floors, then the seen vector, to the vector a full
// state transfer covered, and lets the seen vector run on over changes
// already held above it (worker).
func (s *Service) adopt(ctx context.Context, covered crdt.VersionVector) error {
	for st, n := range covered {
		if err := s.d.Store.SetFloor(ctx, streamOf(st), n); err != nil {
			return err
		}
	}
	return s.d.Store.MergeTx(ctx, func(tx store.FedTx) error {
		stored, err := s.d.Store.Vector(ctx, "")
		if err != nil {
			return err
		}
		seen := vectorOf(stored).Join(covered)
		for st := range covered {
			seen.Advance(st, func(n uint64) bool {
				held, err := tx.HasChange(ctx, st.Origin, string(st.Kind), n)
				return err == nil && held
			})
		}
		return tx.SetVector(ctx, "", storedVector(seen))
	})
}

// newestStamp is the newest stamp in a document: its adds and fields.
func newestStamp(it crdt.Item) crdt.HLC {
	var newest crdt.HLC
	for _, at := range it.Adds {
		newest = later(newest, at)
	}
	for _, r := range it.Fields {
		newest = later(newest, r.Stamp)
	}
	return newest
}

// union adds the kinds of more that kinds lacks, in order.
func union(kinds, more []domain.MediaKind) []domain.MediaKind {
	for _, k := range more {
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	return kinds
}
