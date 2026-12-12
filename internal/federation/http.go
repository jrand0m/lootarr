// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
)

// The owner's API under /api/v1/federation: the status read model, recent
// changes, transfers, offers and backfill experiments, and the "sync now",
// "forget peer", "get from peer" and "restart backfill" actions. Every route is authenticated by the API server.

// OfferAccepter starts the transfer an offer proposes; ErrNoOffer when
// there is no such offer.
type OfferAccepter func(ctx context.Context, itemKey, unit, peer string) error

// ErrNoOffer says an accepted offer does not exist (any more).
var ErrNoOffer = errors.New("no such offer")

// Change pages.
const (
	defaultChanges = 50
	maxChanges     = pageSize
)

// UI serves the owner's federation API.
type UI struct {
	Current func() *Service // the running service; nil while off
	Config  func() config.Federation
	Accept  OfferAccepter // nil: the running service takes the offer
}

// Mount registers the routes.
func (u UI) Mount(m api.Mounter) {
	m.Handle("GET /api/v1/federation", u.status)
	m.Handle("GET /api/v1/federation/changes", u.changes)
	m.Handle("GET /api/v1/federation/transfers", u.list(func(s *Service, ctx context.Context) (any, error) { return s.Transfers(ctx) }))
	m.Handle("GET /api/v1/federation/offers", u.list(func(s *Service, ctx context.Context) (any, error) { return s.Offers(ctx) }))
	m.Handle("POST /api/v1/federation/sync", u.running(u.sync))
	m.Handle("POST /api/v1/federation/peers/{id}/forget", u.running(u.forget))
	m.Handle("POST /api/v1/federation/offers/accept", u.running(u.accept))
	m.Handle("GET /api/v1/federation/experiments", u.list(func(s *Service, ctx context.Context) (any, error) { return s.Experiments(ctx) }))
	m.Handle("POST /api/v1/federation/experiments", u.running(u.experiment))
}

func (u UI) status(w http.ResponseWriter, r *http.Request) {
	s := u.Current()
	if s == nil {
		api.WriteJSON(w, http.StatusOK, OffStatus(u.Config()))
		return
	}
	st, err := s.Status(r.Context())
	answer(w, st, err)
}

func (u UI) changes(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimit(r.URL.Query().Get("limit"))
	if !ok {
		api.WriteError(w, http.StatusBadRequest, "invalid", "limit must be between 1 and 500", "limit")
		return
	}
	s := u.Current()
	if s == nil {
		api.WriteJSON(w, http.StatusOK, ChangePage{Items: []ChangeView{}})
		return
	}
	page, err := s.Changes(r.Context(), r.URL.Query().Get("cursor"), limit)
	if errors.Is(err, ErrBadCursor) {
		api.WriteError(w, http.StatusBadRequest, "invalid", err.Error(), "cursor")
		return
	}
	answer(w, page, err)
}

func parseLimit(v string) (int, bool) {
	if v == "" {
		return defaultChanges, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 1 && n <= maxChanges
}

// list answers what read returns, or an empty list while off.
func (u UI) list(read func(*Service, context.Context) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := u.Current()
		if s == nil {
			api.WriteJSON(w, http.StatusOK, []struct{}{})
			return
		}
		v, err := read(s, r.Context())
		answer(w, v, err)
	}
}

func answer(w http.ResponseWriter, v any, err error) {
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WriteJSON(w, http.StatusOK, v)
}

// running refuses an action while the federation is off.
func (u UI) running(fn func(http.ResponseWriter, *http.Request, *Service)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := u.Current()
		if s == nil {
			api.WriteError(w, http.StatusConflict, "federation_off", "federation is not enabled", "")
			return
		}
		fn(w, r, s)
	}
}

// knownPeer answers 404 for a peer that is not configured.
func (u UI) knownPeer(w http.ResponseWriter, peer string) bool {
	if _, ok := u.Config().Peers[peer]; ok {
		return true
	}
	api.WriteError(w, http.StatusNotFound, "not_found", "no peer "+strconv.Quote(peer), "peer")
	return false
}

// decodeOptional reads a JSON body that may be empty.
func decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		api.WriteError(w, http.StatusBadRequest, "bad_request", "invalid JSON body: "+err.Error(), "")
		return false
	}
	return true
}

func (u UI) sync(w http.ResponseWriter, r *http.Request, s *Service) {
	var in struct {
		Peer string `json:"peer"`
	}
	if !decodeOptional(w, r, &in) || in.Peer != "" && !u.knownPeer(w, in.Peer) {
		return
	}
	s.SyncNow(in.Peer)
	w.WriteHeader(http.StatusAccepted)
}

func (u UI) forget(w http.ResponseWriter, r *http.Request, s *Service) {
	peer := r.PathValue("id")
	if !u.knownPeer(w, peer) {
		return
	}
	if err := s.Forget(r.Context(), peer); err != nil {
		answer(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (u UI) accept(w http.ResponseWriter, r *http.Request, svc *Service) {
	var in struct {
		ItemKey string `json:"itemKey"`
		Unit    string `json:"unit"`
		Peer    string `json:"peer"`
	}
	if !decodeOptional(w, r, &in) {
		return
	}
	take := u.Accept
	if take == nil {
		take = svc.AcceptOffer
	}
	err := take(r.Context(), in.ItemKey, in.Unit, in.Peer)
	switch {
	case errors.Is(err, ErrNoOffer):
		api.WriteError(w, http.StatusNotFound, "not_found", err.Error(), "")
	case err != nil:
		answer(w, nil, err)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// experiment (re)starts a peer's backfill of a kind.
func (u UI) experiment(w http.ResponseWriter, r *http.Request, s *Service) {
	var in struct {
		Peer string           `json:"peer"`
		Kind domain.MediaKind `json:"kind"`
	}
	if !decodeOptional(w, r, &in) || !u.knownPeer(w, in.Peer) {
		return
	}
	err := s.StartExperiment(r.Context(), in.Peer, in.Kind)
	switch {
	case errors.Is(err, ErrNotBackfilling):
		api.WriteError(w, http.StatusConflict, "not_backfilling", err.Error(), "kind")
	case err != nil:
		answer(w, nil, err)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

// SyncNow runs an anti-entropy round now, in the background: with peer,
// or with every peer when peer is "".
func (s *Service) SyncNow(peer string) {
	s.spawn(func(ctx context.Context) {
		p, ok := s.d.Config().Peers[peer]
		if !ok {
			_ = s.SyncAll(ctx)
			return
		}
		s.syncPeer(ctx, p)
	})
}
