// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// Not-found offers: when the searches for a wanted unit keep finding
// nothing and a peer holds it with files this node's profile accepts, the
// peer's copy is offered ("get from <peer>", the default) or fetched
// (automatic). Accepting an offer starts the transfer.

// offerAfterSearch follows a search that grabbed nothing (background).
func (s *Service) offerAfterSearch(ev domain.Event) {
	d, ok := ev.Data.(domain.SearchEventData)
	if !ok || d.Grabbed != "" || len(ev.Items) == 0 || s.d.Searches == nil {
		return
	}
	refs := make([]domain.ItemRef, len(ev.Items))
	for i, it := range ev.Items {
		refs[i] = it.Ref
	}
	s.spawn(func(ctx context.Context) { s.warnErr("not-found offer", s.offerMissing(ctx, ev.Kind, refs)) })
}

func (s *Service) offerMissing(ctx context.Context, kind domain.MediaKind, refs []domain.ItemRef) error {
	state, err := s.d.Searches.State(ctx, refs[0])
	if err != nil {
		return err
	}
	w, ok, err := s.wantedUnit(ctx, kind, refs)
	if err != nil || !ok {
		return err
	}
	afterMisses := func(p config.PeerFallback) string {
		if state.Misses < max(p.AfterMisses, 1) {
			return "off"
		}
		return p.NotFound
	}
	s.fetchOrOffer(ctx, w, 0, afterMisses, offerNotFound)
	return nil
}

// AcceptOffer starts the transfer an offer proposes and drops the offer.
func (s *Service) AcceptOffer(ctx context.Context, key, unit, peer string) error {
	k, err := crdt.ParseItemKey(key)
	if err != nil {
		return err
	}
	offers, err := s.d.Store.Offers(ctx, key)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(offers, func(o store.FedOffer) bool { return o.Unit == unit && o.Peer == peer }) {
		return ErrNoOffer
	}
	w, ok, err := s.unitOfKey(ctx, k, unit)
	if err != nil || !ok {
		return errors.Join(ErrNoOffer, err)
	}
	hr, ok := s.holds(ctx, peer, w, 0)
	if !ok || !s.fetch(ctx, w, hr) {
		return fmt.Errorf("%w: %s no longer has files this node accepts", ErrNoOffer, peer)
	}
	return s.do(ctx, CmdRecordOffer, func(ctx context.Context) error { return s.d.Store.DeleteOffer(ctx, key, unit, peer) })
}

// unitOfKey is a unit of a replicated item in this library.
func (s *Service) unitOfKey(ctx context.Context, key crdt.ItemKey, unit string) (wantedUnit, bool, error) {
	obs, _, err := s.d.Store.Observed(ctx, key.String()) // none found has no local item
	if err != nil || obs.LocalID == 0 {
		return wantedUnit{}, false, err
	}
	t, ok := s.targetOf(ctx, libraryRef(key.Kind(), obs.LocalID), unit)
	return wantedUnit{key: key, unit: unit, target: t}, ok, nil
}
