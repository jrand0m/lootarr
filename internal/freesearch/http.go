// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Mount registers the free search endpoints.
func (s *Service) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/search/releases":   s.releases,
		"POST /api/v1/search/decisions": s.decide,
		"GET /api/v1/search/items":      s.items,
	})
}

// releases streams a free search as NDJSON; a bad query is refused before
// the stream starts.
func (s *Service) releases(w http.ResponseWriter, r *http.Request) {
	rows, err := s.d.Configured(r.Context())
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	usable := s.d.Indexers()
	known := map[domain.ObjectKey]bool{}
	for _, row := range rows {
		known[row.Key] = true
	}
	for _, ix := range usable {
		known[ix.Key] = true
	}
	q, err := ParseQuery(r.URL.Query(), s.d.Modes, func(k domain.ObjectKey) bool { return known[k] })
	if writeInvalid(w, err) {
		return
	}
	nd := api.NewNDJSON(w)
	sum := s.Search(r.Context(), q, NewRoster(rows, usable, q.Indexers), nd)
	_ = nd.Done(sum.Fields())
}

// writeInvalid answers 400 for a refused parameter.
func writeInvalid(w http.ResponseWriter, err error) bool {
	var fe *FieldError
	if errors.As(err, &fe) {
		api.WriteError(w, http.StatusBadRequest, "invalid", fe.Message, fe.Field)
		return true
	}
	return false
}

type decisionBody struct {
	ReleaseID string `json:"releaseId"`
	Item      struct {
		Kind string `json:"kind"`
		ID   int64  `json:"id"`
	} `json:"item"`
}

// item reads the body's item, refusing a missing release or a bad item.
func (b decisionBody) item() (Item, error) {
	if b.ReleaseID == "" {
		return Item{}, &FieldError{"releaseId", "releaseId is required"}
	}
	k, err := domain.ParseMediaKind(b.Item.Kind)
	if err != nil {
		return Item{}, &FieldError{"item.kind", "item.kind must be movie, tv, music or book"}
	}
	if b.Item.ID <= 0 {
		return Item{}, &FieldError{"item.id", "item.id is required"}
	}
	return Item{Kind: k, ID: b.Item.ID}, nil
}

// decide answers a free-search release's decision for a library item.
func (s *Service) decide(w http.ResponseWriter, r *http.Request) {
	var b decisionBody
	if !api.DecodeJSON(w, r, &b) {
		return
	}
	it, err := b.item()
	if writeInvalid(w, err) {
		return
	}
	a, err := s.Decide(r.Context(), b.ReleaseID, it)
	if err != nil {
		writeDecideErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, a)
}

func writeDecideErr(w http.ResponseWriter, err error) {
	var me domain.ModeError
	switch {
	case errors.Is(err, ErrExpired):
		api.WriteError(w, http.StatusNotFound, "release_expired", err.Error(), "releaseId")
	case errors.Is(err, movies.ErrNotFound), errors.Is(err, tv.ErrNotFound), errors.Is(err, music.ErrNotFound):
		api.WriteError(w, http.StatusNotFound, "not_found", err.Error(), "item.id")
	case errors.As(err, &me):
		api.WriteError(w, http.StatusConflict, "kind_disabled", err.Error(), "item.kind")
	case errors.Is(err, ErrUnsupported):
		api.WriteError(w, http.StatusUnprocessableEntity, "unsupported", err.Error(), "item.kind")
	default:
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
	}
}

// items lists the library items a release can be grabbed for: the ones its
// title names, or with q the ones whose name holds the typed text.
func (s *Service) items(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	title, text := v.Get("title"), v.Get("q")
	if title == "" && text == "" {
		api.WriteError(w, http.StatusBadRequest, "invalid", "a title or q is required", "q")
		return
	}
	kinds := s.grabbable(domain.MediaKind(v.Get("kind")))
	var out []Suggestion
	var err error
	if text != "" {
		out, err = Find(r.Context(), s.d.Library, kinds, title, text)
	} else {
		out, err = Suggest(r.Context(), s.d.Library, kinds, title)
	}
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"items": append([]Suggestion{}, out...)})
}

// grabbable are the kinds a free-search release can be grabbed for: those
// with a decider that are not disabled, narrowed to one kind when given.
func (s *Service) grabbable(only domain.MediaKind) []domain.MediaKind {
	var out []domain.MediaKind
	for _, k := range []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic} {
		if _, ok := s.d.Deciders[k]; ok && s.d.Modes.Of(k) != domain.ModeDisabled && (only == "" || only == k) {
			out = append(out, k)
		}
	}
	return out
}
