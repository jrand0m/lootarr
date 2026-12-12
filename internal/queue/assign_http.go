// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
)

func (s *Service) assignOptions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	writeOptions(w, r, func(kind domain.MediaKind, q string) (AssignOptions, error) {
		return s.AssignOptions(r.Context(), id, kind, q)
	})
}

func (s *Service) adoptOptions(w http.ResponseWriter, r *http.Request) {
	writeOptions(w, r, func(kind domain.MediaKind, q string) (AssignOptions, error) {
		return s.AdoptOptions(r.Context(), domain.ObjectKey(r.PathValue("key")), r.PathValue("id"), kind, q)
	})
}

// writeOptions reads ?kind= and ?q= and writes the options read reads.
func writeOptions(w http.ResponseWriter, r *http.Request, read func(domain.MediaKind, string) (AssignOptions, error)) {
	var kind domain.MediaKind
	if k := r.URL.Query().Get("kind"); k != "" {
		parsed, err := domain.ParseMediaKind(k)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, "invalid", err.Error(), "kind")
			return
		}
		kind = parsed
	}
	opts, err := read(kind, r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, opts)
}

func (s *Service) listUntracked(w http.ResponseWriter, r *http.Request) {
	list, err := s.Untracked(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, list)
}

// noMatch is the 422 answer: the error and the result with its candidates.
type noMatch struct {
	api.ErrorBody
	Result AssignResult `json:"result"`
}

func (s *Service) adopt(w http.ResponseWriter, r *http.Request) {
	var req AdoptRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	res, err := s.Adopt(r.Context(), domain.ObjectKey(r.PathValue("key")), r.PathValue("id"), req)
	switch {
	case errors.Is(err, ErrNoMatch):
		api.WriteJSON(w, http.StatusUnprocessableEntity, noMatch{api.ErrorBody{Error: api.ErrorDetail{Code: "no_match", Message: res.Message}}, res})
	case err != nil:
		writeErr(w, err)
	default:
		api.WriteJSON(w, http.StatusOK, res)
	}
}

func (s *Service) assign(w http.ResponseWriter, r *http.Request) {
	var req AssignRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	res, err := s.Assign(r.Context(), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"results": res})
}
