// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/profiles"
)

// Mount registers the profile-provider API.
func (s *Service) Mount(m api.Mounter) {
	m.Handle("GET /api/v1/profile-providers", s.httpList)
	m.Handle("GET /api/v1/profile-providers/{id}", s.httpDetail)
	m.Handle("GET /api/v1/profile-providers/{id}/describe", s.httpDescribe)
	m.Handle("POST /api/v1/profile-providers/{id}/preview", s.httpPreview)
	m.Handle("PUT /api/v1/profile-providers/{id}", s.httpSave)
	m.Handle("POST /api/v1/profile-providers/{id}/apply", s.httpApply)
	m.Handle("POST /api/v1/profile-providers/{id}/reattach", s.httpReattach)
	m.Handle("POST /api/v1/profile-providers/{id}/adopt", s.httpAdopt)
	m.Handle("POST /api/v1/customformats/{key}/detach", s.httpDetach(profiles.TypeFormat))
	m.Handle("POST /api/v1/qualityprofiles/{key}/detach", s.httpDetach(profiles.TypeProfile))
	m.Handle("GET /api/v1/onboarding/providers", s.httpOffer)
	m.Handle("POST /api/v1/onboarding/providers/dismiss", s.httpDismiss)
}

func (s *Service) httpOffer(w http.ResponseWriter, r *http.Request) {
	api.WriteJSON(w, http.StatusOK, s.Offer(r.Context()))
}

func (s *Service) httpDismiss(w http.ResponseWriter, r *http.Request) {
	if err := s.Dismiss(r.Context()); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeErr maps service errors onto the API error shape.
func writeErr(w http.ResponseWriter, err error) {
	var se SettingsError
	var ge GenerateError
	var pc PlanChangedError
	var ae profiles.ApplyError
	switch {
	case errors.As(err, &se):
		api.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  api.ErrorDetail{Code: "invalid", Message: se.Error(), Field: se.Problems[0].Path},
			"fields": se.Problems,
		})
	case errors.As(err, &pc):
		api.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":   api.ErrorDetail{Code: "planChanged", Message: pc.Error()},
			"preview": pc.Preview,
		})
	case errors.As(err, &ge):
		api.WriteJSON(w, http.StatusBadGateway, map[string]any{
			"error":    api.ErrorDetail{Code: "provider", Message: ge.Msg},
			"problems": ge.Paths,
		})
	case errors.As(err, &ae):
		api.WriteError(w, http.StatusConflict, "invalidPlan", ae.Error(), "")
	case errors.Is(err, ErrNotFound), errors.Is(err, profiles.ErrNotFound):
		api.WriteError(w, http.StatusNotFound, "not_found", err.Error(), "id")
	case errors.Is(err, ErrLocked):
		api.WriteError(w, http.StatusForbidden, "managed", err.Error(), "settings")
	case errors.Is(err, ErrNoPlan):
		api.WriteError(w, http.StatusConflict, "noPlan", err.Error(), "")
	default:
		api.WriteError(w, http.StatusInternalServerError, "internal", "internal error", "")
	}
}

func reply[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, v)
}

func (s *Service) httpList(w http.ResponseWriter, r *http.Request) {
	list, err := s.List(r.Context())
	reply(w, map[string]any{"items": list}, err)
}

func (s *Service) httpDetail(w http.ResponseWriter, r *http.Request) {
	d, err := s.Detail(r.Context(), r.PathValue("id"))
	reply(w, d, err)
}

func (s *Service) httpDescribe(w http.ResponseWriter, r *http.Request) {
	d, err := s.Describe(r.Context(), r.PathValue("id"))
	reply(w, d, err)
}

func (s *Service) httpPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings map[string]any `json:"settings"`
	}
	if r.ContentLength != 0 && !api.DecodeJSON(w, r, &body) {
		return
	}
	p, err := s.Preview(r.Context(), r.PathValue("id"), body.Settings)
	reply(w, p, err)
}

func (s *Service) httpSave(w http.ResponseWriter, r *http.Request) {
	var req SaveRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	res, err := s.Save(r.Context(), r.PathValue("id"), req)
	reply(w, res, err)
}

func (s *Service) httpApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlanID string `json:"planId"`
	}
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	res, err := s.Apply(r.Context(), r.PathValue("id"), body.PlanID)
	reply(w, res, err)
}

func (s *Service) httpReattach(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keys []string `json:"keys"`
	}
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	p, err := s.Reattach(r.Context(), r.PathValue("id"), body.Keys)
	reply(w, p, err)
}

func (s *Service) httpDetach(t profiles.ObjectType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		po, err := s.Detach(r.Context(), t, r.PathValue("key"))
		if errors.Is(err, profiles.ErrNotManaged) {
			api.WriteError(w, http.StatusConflict, "notManaged", err.Error(), "key")
			return
		}
		reply(w, po, err)
	}
}

func (s *Service) httpAdopt(w http.ResponseWriter, r *http.Request) {
	var req AdoptRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	res, err := s.Adopt(r.Context(), r.PathValue("id"), req)
	reply(w, res, err)
}
