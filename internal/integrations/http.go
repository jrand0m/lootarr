// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Mount registers the integration settings API.
func (s *Service) Mount(m api.Mounter) {
	const one = "/api/v1/integrations/{section}/{key}"
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/integrations":                 s.list,
		"POST /api/v1/integrations/{section}":      s.create,
		"POST /api/v1/integrations/{section}/test": s.testDraft,
		"GET " + one:            s.get,
		"PUT " + one:            s.update,
		"DELETE " + one:         s.remove,
		"POST " + one + "/test": s.testSaved,
	})
}

func key(r *http.Request) domain.ObjectKey { return domain.ObjectKey(r.PathValue("key")) }

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	rows, err := s.List(r.Context(), r.URL.Query().Get("section"))
	api.Respond(w, http.StatusOK, map[string]any{"items": rows}, err, writeErr)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) {
	row, err := s.Get(r.Context(), r.PathValue("section"), key(r))
	api.Respond(w, http.StatusOK, row, err, writeErr)
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !api.DecodeJSON(w, r, &in) {
		return
	}
	row, err := s.Create(r.Context(), r.PathValue("section"), in)
	api.Respond(w, http.StatusCreated, row, err, writeErr)
}

func (s *Service) update(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !api.DecodeJSON(w, r, &in) {
		return
	}
	row, err := s.Update(r.Context(), r.PathValue("section"), key(r), in)
	api.Respond(w, http.StatusOK, row, err, writeErr)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request) {
	if err := s.Delete(r.Context(), r.PathValue("section"), key(r)); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) testDraft(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !api.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.TestDraft(r.Context(), r.PathValue("section"), in)
	api.Respond(w, http.StatusOK, res, err, writeErr)
}

func (s *Service) testSaved(w http.ResponseWriter, r *http.Request) {
	res, err := s.TestSaved(r.Context(), r.PathValue("section"), key(r))
	api.Respond(w, http.StatusOK, res, err, writeErr)
}

// answerer is a refusal that knows its own status and body.
type answerer interface {
	answer() (int, any)
}

func (e *refusal) answer() (int, any) {
	return e.status, api.ErrorBody{Error: api.ErrorDetail{Code: e.code, Message: e.msg, Field: e.field}}
}

func (e *InvalidError) answer() (int, any) {
	if e.Test != nil {
		return http.StatusUnprocessableEntity, map[string]any{"error": api.ErrorDetail{Code: "test_failed", Message: e.Error()}, "test": e.Test}
	}
	return http.StatusUnprocessableEntity, map[string]any{"error": api.ErrorDetail{Code: "invalid", Message: e.Error(), Field: e.Fields[0].Field}, "fields": e.Fields}
}

func (e *InUseError) answer() (int, any) {
	return http.StatusConflict, map[string]any{"error": api.ErrorDetail{Code: "in_use", Message: e.Error()}, "downloads": e.Downloads}
}

func writeErr(w http.ResponseWriter, err error) {
	var a answerer
	if !errors.As(err, &a) {
		api.WriteError(w, http.StatusInternalServerError, "internal", "internal error", "")
		return
	}
	status, body := a.answer()
	api.WriteJSON(w, status, body)
}
