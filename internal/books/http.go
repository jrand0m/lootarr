// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
)

// handler is a route of the running service.
type handler func(s *Service, w http.ResponseWriter, r *http.Request)

// Mount registers the book library routes once. get answers the running
// service, nil while books are disabled; every route then answers 409.
func Mount(m api.Mounter, get func() *Service) {
	route := func(h handler) http.HandlerFunc { return Enabled(get, h) }
	m.Handle("GET /api/v1/books/lookup", route((*Service).lookupRoute))
	m.Handle("GET /api/v1/books/authors", route((*Service).listRoute))
	m.Handle("POST /api/v1/books/authors", route((*Service).addRoute))
	m.Handle("PUT /api/v1/books/authors", route((*Service).massEditRoute))
	m.Handle("POST /api/v1/books/works", route((*Service).addWorkRoute))
	m.Handle("GET /api/v1/books/authors/{id}", route((*Service).detailRoute))
	m.Handle("PUT /api/v1/books/authors/{id}", route((*Service).editRoute))
	m.Handle("DELETE /api/v1/books/authors/{id}", route((*Service).deleteRoute))
	m.Handle("POST /api/v1/books/authors/{id}/refresh", route((*Service).refreshRoute))
	m.Handle("POST /api/v1/books/authors/{id}/works", route((*Service).localWorkRoute))
	m.Handle("GET /api/v1/books/works/{id}", route((*Service).workRoute))
	m.Handle("PUT /api/v1/books/works/{id}/formats", route((*Service).formatsRoute))
	m.Handle("POST /api/v1/books/works/{id}/merge", route((*Service).mergeRoute))
	m.Handle("POST /api/v1/books/works/{id}/editions", route((*Service).editionRoute))
	m.Handle("PUT /api/v1/books/units/monitor", route((*Service).monitorRoute))
	m.Handle("GET /api/v1/books/upcoming", route((*Service).upcomingRoute))
	m.Handle("GET /api/v1/books/authors/{id}/rename", route((*Service).renameRoute))
	m.Handle("GET /api/v1/books/imports/{downloadId}", route((*Service).pendingRoute))
	m.Handle("POST /api/v1/books/imports/{downloadId}", route((*Service).assignRoute))
	m.Handle("GET /api/v1/books/profiles", route((*Service).profilesRoute))
	m.Handle("GET /api/v1/books/metadata-profiles", route((*Service).metaListRoute))
	m.Handle("GET /api/v1/books/metadata-profiles/schema", route(metaSchemaRoute))
	m.Handle("POST /api/v1/books/metadata-profiles", route((*Service).metaPutRoute))
	m.Handle("PUT /api/v1/books/metadata-profiles/{key}", route((*Service).metaPutRoute))
	m.Handle("DELETE /api/v1/books/metadata-profiles/{key}", route((*Service).metaDeleteRoute))
}

// Enabled answers 409 while books are disabled (no running service, or the
// mode read per request says disabled) and runs h otherwise.
func Enabled(get func() *Service, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := get()
		if s == nil {
			WriteErr(w, domain.ModeError{Kind: domain.KindBook, Mode: domain.ModeDisabled})
			return
		}
		if err := s.d.Modes.Usable(domain.KindBook); err != nil {
			WriteErr(w, err)
			return
		}
		h(s, w, r)
	}
}

// WriteErr maps module errors onto the API error shape.
func WriteErr(w http.ResponseWriter, err error) {
	if ce := (ConflictError{}); errors.As(err, &ce) {
		api.WriteError(w, http.StatusConflict, "conflict", ce.Msg, "")
		return
	}
	api.WriteLibraryErr(w, err, ErrNotFound, ErrNoMetadata)
}

// PathID parses a positive id path value.
func PathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return api.PathInt(w, r, "id", false)
}

// createRoute decodes a T for the item of the path id, makes it with fn and
// answers 201 with the result.
func createRoute[T, R any](fn func(context.Context, int64, T) (R, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := PathID(w, r)
		var in T
		if !ok || !api.DecodeJSON(w, r, &in) {
			return
		}
		out, err := fn(r.Context(), id, in)
		answer(w, http.StatusCreated, out, err)
	}
}

// answer writes v, or the error.
func answer(w http.ResponseWriter, status int, v any, err error) {
	if err != nil {
		WriteErr(w, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	api.WriteJSON(w, status, v)
}

func (s *Service) lookupRoute(w http.ResponseWriter, r *http.Request) {
	term := r.URL.Query().Get("term")
	if term == "" {
		api.WriteError(w, http.StatusBadRequest, "invalid", "term is required", "term")
		return
	}
	res, err := s.Lookup(r.Context(), term)
	answer(w, http.StatusOK, res, err)
}

func (s *Service) listRoute(w http.ResponseWriter, r *http.Request) {
	cursor, limit, ok := api.Page(w, r)
	if !ok {
		return
	}
	items, next, err := s.List(r.Context(), cursor, limit)
	if err != nil {
		WriteErr(w, err)
		return
	}
	api.WritePage(w, items, next)
}

func (s *Service) addRoute(w http.ResponseWriter, r *http.Request) {
	var req AddAuthorRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	a, created, err := s.AddAuthor(r.Context(), req)
	answer(w, createdStatus[created], a, err)
}

func (s *Service) addWorkRoute(w http.ResponseWriter, r *http.Request) {
	var req AddWorkRequest
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	d, created, err := s.AddWork(r.Context(), req)
	answer(w, createdStatus[created], d, err)
}

// createdStatus is 201 for a new library entry, 200 for a known one.
var createdStatus = map[bool]int{true: http.StatusCreated, false: http.StatusOK}

// MassEdit is one patch for many authors.
type MassEdit struct {
	IDs []int64 `json:"ids"`
	Patch
}

func (s *Service) massEditRoute(w http.ResponseWriter, r *http.Request) {
	var req MassEdit
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	n, err := s.Edit(r.Context(), req.IDs, req.Patch)
	answer(w, http.StatusOK, map[string]int{"updated": n}, err)
}

func (s *Service) detailRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := PathID(w, r); ok {
		d, err := s.Detail(r.Context(), id)
		answer(w, http.StatusOK, d, err)
	}
}

func (s *Service) editRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	var p Patch
	if !ok || !api.DecodeJSON(w, r, &p) {
		return
	}
	if _, err := s.Edit(r.Context(), []int64{id}, p); err != nil {
		WriteErr(w, err)
		return
	}
	d, err := s.Detail(r.Context(), id)
	answer(w, http.StatusOK, d, err)
}

func (s *Service) deleteRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := PathID(w, r); ok {
		answer(w, http.StatusNoContent, nil, s.Delete(r.Context(), id, r.URL.Query().Get("deleteFiles") == "true"))
	}
}

func (s *Service) refreshRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	if !ok {
		return
	}
	if _, err := found(s.d.Repo.Author(r.Context(), id)); err != nil {
		WriteErr(w, err)
		return
	}
	s.background(func(ctx context.Context) {
		_, err := s.RefreshAuthor(ctx, id)
		s.logErr("refresh author", err, "author", id)
	})
	w.WriteHeader(http.StatusAccepted)
}

func (s *Service) localWorkRoute(w http.ResponseWriter, r *http.Request) {
	createRoute(s.AddLocalWork)(w, r)
}

func (s *Service) workRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := PathID(w, r); ok {
		d, err := s.Work(r.Context(), id)
		answer(w, http.StatusOK, d, err)
	}
}

func (s *Service) formatsRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	var formats map[domain.BookFormat]bool
	if !ok || !api.DecodeJSON(w, r, &formats) {
		return
	}
	d, err := s.SetFormats(r.Context(), id, formats)
	answer(w, http.StatusOK, d, err)
}

func (s *Service) mergeRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	var req struct {
		Into int64 `json:"into"`
	}
	if !ok || !api.DecodeJSON(w, r, &req) {
		return
	}
	d, err := s.Merge(r.Context(), id, req.Into)
	answer(w, http.StatusOK, d, err)
}

func (s *Service) editionRoute(w http.ResponseWriter, r *http.Request) {
	createRoute(s.AddEdition)(w, r)
}

func (s *Service) monitorRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs       []int64 `json:"ids"`
		Monitored bool    `json:"monitored"`
	}
	if !api.DecodeJSON(w, r, &req) {
		return
	}
	n, err := s.SetMonitored(r.Context(), req.IDs, req.Monitored)
	answer(w, http.StatusOK, map[string]int{"updated": n}, err)
}

func (s *Service) upcomingRoute(w http.ResponseWriter, r *http.Request) {
	from, err1 := timeParam(r, "from", s.d.Now())
	to, err2 := timeParam(r, "to", from.AddDate(0, 0, 30))
	if err := errors.Join(err1, err2); err != nil {
		WriteErr(w, err)
		return
	}
	items, err := s.Upcoming(r.Context(), from, to)
	answer(w, http.StatusOK, api.NonNil(items), err)
}

// timeParam reads an RFC 3339 query value (def when absent).
func timeParam(r *http.Request, name string, def time.Time) (time.Time, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return def, FieldError{Field: name, Msg: "use an RFC 3339 time such as 2026-01-31T00:00:00Z"}
	}
	return t, nil
}

func (s *Service) profilesRoute(w http.ResponseWriter, r *http.Request) {
	c, err := s.Profiles(r.Context())
	answer(w, http.StatusOK, c, err)
}

func (s *Service) metaListRoute(w http.ResponseWriter, r *http.Request) {
	ps, err := s.MetadataProfiles(r.Context())
	answer(w, http.StatusOK, ps, err)
}

func metaSchemaRoute(_ *Service, w http.ResponseWriter, _ *http.Request) {
	api.WriteJSON(w, http.StatusOK, map[string]any{"fields": MetadataProfileSchema()})
}

func (s *Service) metaPutRoute(w http.ResponseWriter, r *http.Request) {
	var p domain.BookMetadataProfile
	if !api.DecodeJSON(w, r, &p) {
		return
	}
	status := http.StatusCreated
	if key := r.PathValue("key"); key != "" {
		p.Key, status = key, http.StatusOK
	}
	out, err := s.PutMetadataProfile(r.Context(), p)
	answer(w, status, out, err)
}

func (s *Service) metaDeleteRoute(w http.ResponseWriter, r *http.Request) {
	answer(w, http.StatusNoContent, nil, s.DeleteMetadataProfile(r.Context(), r.PathValue("key")))
}
