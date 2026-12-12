// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jrand0m/lootarr/internal/api"
)

// Mount registers the rule list, mode changes, run now and the run reads.
func (a *Admin) Mount(m api.Mounter) {
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /api/v1/rules":              a.list,
		"PUT /api/v1/rules/{id}/mode":    a.setMode,
		"DELETE /api/v1/rules/{id}/mode": a.clearMode,
		"POST /api/v1/rules/{id}/run":    a.runNow,
		"GET /api/v1/rules/runs":         a.runs,
		"GET /api/v1/rules/runs/{id}":    a.run,
	} {
		m.Handle(pattern, h)
	}
}

func (a *Admin) list(w http.ResponseWriter, req *http.Request) {
	items, acted, err := a.List(req.Context())
	respond(w, http.StatusOK, map[string]any{"items": items, "acted24h": acted}, err)
}

func (a *Admin) setMode(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if !api.DecodeJSON(w, req, &body) {
		return
	}
	v, err := a.SetMode(req.Context(), req.PathValue("id"), body.Mode, "user")
	respond(w, http.StatusOK, v, err)
}

func (a *Admin) clearMode(w http.ResponseWriter, req *http.Request) {
	v, err := a.ClearMode(req.Context(), req.PathValue("id"), "user")
	respond(w, http.StatusOK, v, err)
}

func (a *Admin) runNow(w http.ResponseWriter, req *http.Request) {
	job, err := a.RunNow(req.PathValue("id"), "user")
	respond(w, http.StatusAccepted, map[string]string{"job": job}, err)
}

// respond writes v with status when err is nil, else the answer to err.
func respond(w http.ResponseWriter, status int, v any, err error) {
	if err == nil {
		api.WriteJSON(w, status, v)
		return
	}
	writeErr(w, err)
}

func (a *Admin) runs(w http.ResponseWriter, req *http.Request) {
	cursor, limit, ok := api.Page(w, req)
	if !ok {
		return
	}
	rule := req.URL.Query().Get("rule")
	if rule == "" {
		api.WriteError(w, http.StatusBadRequest, "invalid", "rule is required", "rule")
		return
	}
	items, next, err := a.Runs(req.Context(), rule, cursor, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WritePage(w, items, next)
}

func (a *Admin) run(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", "run id must be a number", "id")
		return
	}
	d, ok, err := a.Run(req.Context(), id)
	switch {
	case err != nil:
		writeErr(w, err)
	case !ok:
		api.WriteError(w, http.StatusNotFound, "not_found", "no such run", "id")
	default:
		api.WriteJSON(w, http.StatusOK, d)
	}
}

// writeErr answers a refusal with its status and code, anything else as 500.
func writeErr(w http.ResponseWriter, err error) {
	var r *Refusal
	if !errors.As(err, &r) {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	status, field := http.StatusConflict, ""
	switch r.Code {
	case ErrNotFound.Code:
		status, field = http.StatusNotFound, "id"
	case ErrInvalidMode.Code:
		status, field = http.StatusBadRequest, "mode"
	}
	api.WriteError(w, status, r.Code, r.Message, field)
}
