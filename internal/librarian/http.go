// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// Mount registers the unmapped files routes.
func (s *Service) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/library/unmapped":                 s.listHTTP,
		"GET /api/v1/library/unmapped/summary":         s.summaryHTTP,
		"GET /api/v1/library/unmapped/{id}/candidates": s.candidatesHTTP,
		"POST /api/v1/library/unmapped/adopt":          s.adoptHTTP,
		"POST /api/v1/library/unmapped/ignore":         s.ignoreHTTP,
	})
}

// LastScan is when the last scan finished, how long it took and how it ended.
type LastScan struct {
	At     time.Time        `json:"at"`
	TookMS int64            `json:"tookMs"`
	Result domain.JobResult `json:"result"`
}

// RootSummary is one scanned root folder in the summary.
type RootSummary struct {
	Path      string           `json:"path"`
	Kind      domain.MediaKind `json:"kind"`
	Available bool             `json:"available"`
	Count     int              `json:"count"`
}

// Summary is the unmapped list at a glance.
type Summary struct {
	store.UnmappedSummary
	LastScan *LastScan     `json:"lastScan"`
	Scanning bool          `json:"scanning"`
	Roots    []RootSummary `json:"roots"`
}

// List pages the entries; each one's availability is its root folder's
// reachability now.
func (s *Service) List(ctx context.Context, q store.UnmappedQuery) ([]domain.UnmappedEntry, int64, error) {
	list, next, err := s.d.Entries.Page(ctx, q)
	reach := map[string]bool{}
	for i, e := range list {
		ok, seen := reach[e.Root]
		if !seen {
			ok = s.d.Probe(e.Root) == nil
			reach[e.Root] = ok
		}
		list[i].Available = ok
	}
	return list, next, err
}

// Summary counts the list and tells when the root folders were last scanned.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	sum, err := s.d.Entries.Summary(ctx)
	out := Summary{UnmappedSummary: sum, Roots: []RootSummary{}}
	for _, r := range s.d.Roots() {
		if r.Kind != domain.KindBook {
			out.Roots = append(out.Roots, RootSummary{Path: r.Path, Kind: r.Kind, Available: s.d.Probe(r.Path) == nil, Count: sum.Roots[r.Path]})
		}
	}
	if s.d.Job == nil {
		return out, err
	}
	if j, ok := s.d.Job(); ok {
		out.Scanning = j.Running
		if j.LastFinish != nil && j.LastStart != nil {
			out.LastScan = &LastScan{At: *j.LastFinish, TookMS: j.LastFinish.Sub(*j.LastStart).Milliseconds(), Result: j.LastResult}
		}
	}
	return out, err
}

func (s *Service) listHTTP(w http.ResponseWriter, r *http.Request) {
	cursor, limit, ok := api.Page(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	q := store.UnmappedQuery{Root: v.Get("root"), Kind: domain.MediaKind(v.Get("kind")), Confidence: v.Get("confidence"),
		Ignored: v.Get("ignored") == "true", Folder: v.Get("folder"), HasFolder: v.Has("folder"), Q: v.Get("q"), Cursor: cursor, Limit: limit}
	list, next, err := s.List(r.Context(), q)
	if err != nil {
		internal(w, err)
		return
	}
	api.WritePage(w, list, next)
}

func (s *Service) summaryHTTP(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Summary(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, sum)
}

func (s *Service) candidatesHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", "the id is a number", "id")
		return
	}
	list, ok, err := s.Candidates(r.Context(), id, r.URL.Query().Get("q"))
	switch {
	case err != nil:
		internal(w, err)
	case !ok:
		api.WriteError(w, http.StatusNotFound, "not_found", "no unmapped file with that id", "id")
	default:
		api.WriteJSON(w, http.StatusOK, list)
	}
}

func (s *Service) adoptHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Entries []AdoptEntry `json:"entries"`
		Replace bool         `json:"replace"`
	}
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	for _, e := range body.Entries {
		for _, it := range e.Items {
			if _, err := domain.ParseMediaKind(string(it.Kind)); err != nil || it.ID <= 0 {
				api.WriteError(w, http.StatusBadRequest, "invalid", "an item is a kind and an id", "entries")
				return
			}
		}
	}
	res, err := s.Adopt(r.Context(), body.Entries, body.Replace, "user")
	writeResults(w, res, err, "entries")
}

func (s *Service) ignoreHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs     []int64 `json:"ids"`
		Ignored bool    `json:"ignored"`
	}
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	res, err := s.SetIgnored(r.Context(), body.IDs, body.Ignored, "user")
	writeResults(w, res, err, "ids")
}

func writeResults[T any](w http.ResponseWriter, res []T, err error, field string) {
	switch {
	case errors.Is(err, ErrBatch):
		api.WriteError(w, http.StatusBadRequest, "invalid", err.Error(), field)
	case err != nil:
		internal(w, err)
	default:
		api.WriteJSON(w, http.StatusOK, map[string]any{"results": res})
	}
}

func internal(w http.ResponseWriter, err error) {
	api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
}
