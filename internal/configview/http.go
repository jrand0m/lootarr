// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package configview

import (
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
)

// Mount registers the configuration views.
func (v *View) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{"GET /api/v1/config/status": v.status, "GET /api/v1/naming/examples": v.naming})
}

func (v *View) status(w http.ResponseWriter, r *http.Request) {
	st, err := v.Status(r.Context())
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", "internal error", "")
		return
	}
	api.WriteJSON(w, http.StatusOK, st)
}

func (v *View) naming(w http.ResponseWriter, _ *http.Request) {
	api.WriteJSON(w, http.StatusOK, v.Naming())
}
