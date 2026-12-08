// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
)

// Mount registers the queue-wide reorder routes:
//
//	GET  /api/v1/queue/order     client queue positions and downplay marks
//	POST /api/v1/queue/downplay  {dryRun?, thresholdKiB?}
func (s *Service) Mount(m api.Mounter) {
	m.Handle("GET /api/v1/queue/order", s.order)
	m.Handle("POST /api/v1/queue/downplay", s.downplay)
}

func (s *Service) order(w http.ResponseWriter, r *http.Request) {
	o, err := s.Order(r.Context())
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WriteJSON(w, http.StatusOK, o)
}

func (s *Service) downplay(w http.ResponseWriter, r *http.Request) {
	var req DownplayRequest
	if r.ContentLength != 0 && !api.DecodeJSON(w, r, &req) {
		return
	}
	res, err := s.Downplay(r.Context(), req)
	switch {
	case errors.Is(err, ErrThreshold):
		api.WriteError(w, http.StatusBadRequest, "invalid", err.Error(), "thresholdKiB")
	case err != nil:
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
	default:
		api.WriteJSON(w, http.StatusOK, res)
	}
}
