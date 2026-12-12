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
	m.Handle("GET /api/v1/integrations", s.list)
	m.Handle("POST /api/v1/integrations/{section}", s.create)
	m.Handle("POST /api/v1/integrations/{section}/test", s.testDraft)
	m.Handle("GET /api/v1/integrations/{section}/{key}", s.get)
	m.Handle("PUT /api/v1/integrations/{section}/{key}", s.update)
	m.Handle("DELETE /api/v1/integrations/{section}/{key}", s.remove)
	m.Handle("POST /api/v1/integrations/{section}/{key}/test", s.testSaved)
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

func writeErr(w http.ResponseWriter, err error) {
	var inv *InvalidError
	var busy *InUseError
	switch {
	case errors.As(err, &inv) && inv.Test != nil:
		api.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": api.ErrorDetail{Code: "test_failed", Message: inv.Error()}, "test": inv.Test})
	case errors.As(err, &inv):
		api.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": api.ErrorDetail{Code: "invalid", Message: inv.Error(), Field: inv.Fields[0].Field}, "fields": inv.Fields})
	case errors.As(err, &busy):
		api.WriteJSON(w, http.StatusConflict, map[string]any{"error": api.ErrorDetail{Code: "in_use", Message: busy.Error()}, "downloads": busy.Downloads})
	case errors.Is(err, ErrNotFound):
		api.WriteError(w, http.StatusNotFound, "not_found", ErrNotFound.Error(), "")
	case errors.Is(err, ErrExists):
		api.WriteError(w, http.StatusConflict, "exists", ErrExists.Error(), "key")
	case errors.Is(err, ErrManaged):
		api.WriteError(w, http.StatusConflict, "managed", ErrManaged.Error(), "")
	case errors.Is(err, ErrNotEditable):
		api.WriteError(w, http.StatusMethodNotAllowed, "not_editable", ErrNotEditable.Error(), "")
	default:
		api.WriteError(w, http.StatusInternalServerError, "internal", "internal error", "")
	}
}
