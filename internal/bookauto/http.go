// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bookauto

import (
	"errors"
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

type handler func(s *Service, w http.ResponseWriter, r *http.Request, id int64)

// Mount registers the book search and grab routes once. get answers the
// running service, nil while books are disabled; every route then answers
// 409.
func Mount(m api.Mounter, get func() *Service) {
	route := func(h handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s := get()
			if s == nil {
				books.WriteErr(w, domain.ModeError{Kind: domain.KindBook, Mode: domain.ModeDisabled})
				return
			}
			if id, ok := books.PathID(w, r); ok {
				h(s, w, r, id)
			}
		}
	}
	m.Handle("POST /api/v1/books/authors/{id}/search", route((*Service).searchAuthorRoute))
	m.Handle("POST /api/v1/books/units/{id}/search", route((*Service).searchUnitRoute))
	m.Handle("GET /api/v1/books/units/{id}/releases", route((*Service).releasesRoute))
	m.Handle("POST /api/v1/books/units/{id}/grabs", route((*Service).grabRoute))
}

func writeSummary(w http.ResponseWriter, sum Summary, err error) {
	if err != nil {
		books.WriteErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, sum)
}

func (s *Service) searchAuthorRoute(w http.ResponseWriter, r *http.Request, id int64) {
	sum, err := s.SearchAuthor(r.Context(), id, domain.OriginAutomatic)
	writeSummary(w, sum, err)
}

func (s *Service) searchUnitRoute(w http.ResponseWriter, r *http.Request, id int64) {
	sum, err := s.SearchUnit(r.Context(), id, domain.OriginAutomatic)
	writeSummary(w, sum, err)
}

// releasesRoute streams interactive search results as NDJSON; the unit and
// the mode are checked before the 200 header.
func (s *Service) releasesRoute(w http.ResponseWriter, r *http.Request, id int64) {
	err := s.searchable()
	if err == nil {
		_, err = s.scopeOf(r.Context(), id)
	}
	if err != nil {
		books.WriteErr(w, err)
		return
	}
	nd := api.NewNDJSON(w)
	sum, _ := s.Interactive(nice.FromRequest(r), id, nd)
	_ = nd.Done(automation.DoneFields(sum))
}

type grabBody struct {
	ReleaseID string `json:"releaseId"`
	Confirm   bool   `json:"confirm"`
	// Downloader is the client to send it to; empty picks one.
	Downloader domain.ObjectKey `json:"downloader"`
}

// refusals are the manual grab refusals with their statuses.
var refusals = []struct {
	err    error
	status int
	code   string
}{{automation.ErrRefused, http.StatusForbidden, "refused"}, {automation.ErrNeedsConfirm, http.StatusConflict, "confirm_required"},
	{automation.ErrShadowed, http.StatusConflict, "shadowed"}}

func (s *Service) grabRoute(w http.ResponseWriter, r *http.Request, id int64) {
	var b grabBody
	if !api.DecodeJSON(w, r, &b) {
		return
	}
	g, d, err := s.GrabRelease(r.Context(), id, b.ReleaseID, b.Confirm, b.Downloader)
	for _, out := range refusals {
		if errors.Is(err, out.err) {
			api.WriteJSON(w, out.status, map[string]any{"error": api.ErrorDetail{Code: out.code, Message: err.Error()}, "decision": d.Decision})
			return
		}
	}
	switch {
	case errors.Is(err, automation.ErrUnknownRelease):
		api.WriteError(w, http.StatusNotFound, "not_found", err.Error(), "releaseId")
	case err != nil:
		books.WriteErr(w, err)
	default:
		api.WriteJSON(w, http.StatusCreated, map[string]any{"grab": g, "decision": d.Decision})
	}
}
