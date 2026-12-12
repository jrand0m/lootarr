// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Mount registers the recycle area's routes under /api/v1/library/recycle.
func (s *Service) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/library/recycle":               s.listRecycled,
		"GET /api/v1/library/recycle/summary":       s.recycleSummary,
		"POST /api/v1/library/recycle/{id}/restore": s.restoreHTTP,
		"POST /api/v1/library/recycle/purge":        s.purgeHTTP,
	})
}

func (s *Service) listRecycled(w http.ResponseWriter, r *http.Request) {
	cursor, limit, ok := api.Page(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	list, next, err := s.Recycled(r.Context(), RecycleQuery{Availability: q.Get("availability"), RecycleQuery: store.RecycleQuery{
		Reason: q.Get("reason"), Kind: q.Get("kind"), Q: q.Get("q"), Cursor: cursor, Limit: limit}})
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WritePage(w, list, next)
}

func (s *Service) recycleSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.RecycleSummary(r.Context())
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WriteJSON(w, http.StatusOK, sum)
}

// restoreErrors map a restore's refusals to their answers.
var restoreErrors = []struct {
	err    error
	status int
	code   string
}{
	{ErrRecycleNotFound, http.StatusNotFound, "not_found"},
	{ErrOccupied, http.StatusConflict, "occupied"},
	{ErrStateChanged, http.StatusConflict, "state_changed"},
	{rules.ErrNoUndo, http.StatusConflict, "state_changed"},
	{ErrUnavailable, http.StatusConflict, "unavailable"},
	{ErrKindInactive, http.StatusConflict, "kind_inactive"},
}

func (s *Service) restoreHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", "the id must be a number", "id")
		return
	}
	var body struct {
		Replace bool `json:"replace"`
	}
	if r.ContentLength != 0 && !api.DecodeJSON(w, r, &body) {
		return
	}
	res, err := s.Restore(r.Context(), id, body.Replace, "user")
	if err != nil {
		writeRestoreError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, res)
}

func writeRestoreError(w http.ResponseWriter, err error) {
	for _, e := range restoreErrors {
		if errors.Is(err, e.err) {
			api.WriteError(w, e.status, e.code, err.Error(), "")
			return
		}
	}
	api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
}

func (s *Service) purgeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	res, err := s.Purge(r.Context(), body.IDs, "user")
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", err.Error(), "ids")
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"results": res})
}
