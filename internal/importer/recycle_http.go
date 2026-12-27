// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"net/http"
	"strconv"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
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
var restoreErrors = []api.ErrorAnswer{
	{Err: ErrRecycleNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrOccupied, Status: http.StatusConflict, Code: "occupied"},
	{Err: ErrStateChanged, Status: http.StatusConflict, Code: "state_changed"},
	{Err: rules.ErrNoUndo, Status: http.StatusConflict, Code: "state_changed"},
	{Err: ErrUnavailable, Status: http.StatusConflict, Code: "unavailable"},
	{Err: domain.ErrStorageAway, Status: http.StatusServiceUnavailable, Code: "storage_away"},
	{Err: ErrKindInactive, Status: http.StatusConflict, Code: "kind_inactive"},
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
		api.WriteKnownError(w, err, restoreErrors)
		return
	}
	api.WriteJSON(w, http.StatusOK, res)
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
