// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"net/http"
	"strings"
	"sync/atomic"
)

// Gate is the HTTP handler while lootarr starts: it listens before the
// database is backed up and migrated, so health probes get an answer, and
// serves nothing else until Open hands over the full handler.
//
// While starting, GET /api/v1/health/live answers 200 (the process is alive)
// and GET /api/v1/health answers 503 (not ready), both with status
// "starting" and the current phase; every other request gets 503 with
// Retry-After.
type Gate struct {
	live, ready string
	version     string
	phase       atomic.Pointer[string]
	next        atomic.Pointer[http.Handler]
}

// NewGate builds the gate for a base path ("" or "/lootarr").
func NewGate(basePath, version string) *Gate {
	base := strings.TrimSuffix(basePath, "/")
	g := &Gate{live: base + "/api/v1/health/live", ready: base + "/api/v1/health", version: version}
	g.Phase("starting")
	return g
}

// Phase sets what startup is doing now.
func (g *Gate) Phase(p string) { g.phase.Store(&p) }

// Open hands every later request to h.
func (g *Gate) Open(h http.Handler) { g.next.Store(&h) }

func (g *Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h := g.next.Load(); h != nil {
		(*h).ServeHTTP(w, r)
		return
	}
	body := map[string]any{"status": "starting", "phase": *g.phase.Load(), "version": g.version}
	switch r.URL.Path {
	case g.live:
		WriteJSON(w, http.StatusOK, body)
	case g.ready:
		WriteJSON(w, http.StatusServiceUnavailable, body)
	default:
		w.Header().Set("Retry-After", "10")
		WriteError(w, http.StatusServiceUnavailable, "starting", "lootarr is starting: "+*g.phase.Load(), "")
	}
}
