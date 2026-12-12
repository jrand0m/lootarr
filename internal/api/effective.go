// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import "net/http"

// configEffective lists the effective settings of one config section with
// the source that sets each; secrets are never listed.
func (s *Server) configEffective(w http.ResponseWriter, r *http.Request) {
	leaves, ok := s.d.Config().Leaves(r.URL.Query().Get("section"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid", "section must name a config section", "section")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": leaves})
}
