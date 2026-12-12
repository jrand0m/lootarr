// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// PendingImport is a blocked book import waiting for the owner.
type PendingImport struct {
	DownloadID int64           `json:"downloadId"`
	Unit       domain.BookUnit `json:"unit"`
	Work       domain.Work     `json:"work"`
	Author     domain.Author   `json:"author"`
	Reason     string          `json:"reason"`
	Candidates []Candidate     `json:"candidates"`
	Files      []PayloadFile   `json:"files"`
}

// AssignRequest is the owner's choice for a blocked import.
type AssignRequest struct {
	UnitID    int64    `json:"unitId"`
	EditionID int64    `json:"editionId"`
	Order     []string `json:"order"`
}

// Pending answers the blocked import of a download.
func (s *Service) Pending(ctx context.Context, downloadID int64) (PendingImport, error) {
	p, err := found(s.d.Repo.Pending(ctx, downloadID))
	if err != nil {
		return PendingImport{}, err
	}
	v, err := found(s.d.Repo.UnitView(ctx, p.UnitID))
	if err != nil {
		return PendingImport{}, err
	}
	out := PendingImport{DownloadID: downloadID, Unit: v.Unit, Work: v.Work, Author: v.Author, Reason: p.Reason,
		Candidates: []Candidate{}, Files: []PayloadFile{}}
	err = errors.Join(json.Unmarshal(p.Candidates, &out.Candidates), json.Unmarshal(p.Files, &out.Files))
	return out, err
}

// Assign imports a blocked download into the unit the owner picked (any
// unit of the same author), with an optional edition and the files in the
// owner's order.
func (s *Service) Assign(ctx context.Context, downloadID int64, req AssignRequest) (domain.ImportOutcome, error) {
	p, err := s.Pending(ctx, downloadID)
	var files []PayloadFile
	if err == nil {
		files, err = s.checkAssignment(ctx, p, req)
	}
	if err != nil {
		return domain.ImportOutcome{}, err
	}
	if s.d.Import == nil {
		return domain.ImportOutcome{}, ConflictError{Msg: "the importer is not running"}
	}
	cand, _ := json.Marshal([]Candidate{{EditionID: req.EditionID, Score: 1, Evidence: ReasonOwner}})
	order, _ := json.Marshal(files)
	if err := s.d.Repo.PutPending(ctx, store.PendingImport{DownloadID: downloadID, UnitID: req.UnitID, Reason: ReasonOwner,
		Candidates: cand, Files: order, CreatedAt: s.d.Now().UTC()}); err != nil {
		return domain.ImportOutcome{}, err
	}
	return s.d.Import(ctx, downloadID)
}

// checkAssignment refuses a unit of another author, an edition of another
// work and an order that is not the payload's files, and answers the files
// in the owner's order.
func (s *Service) checkAssignment(ctx context.Context, p PendingImport, req AssignRequest) ([]PayloadFile, error) {
	v, err := found(s.d.Repo.UnitView(ctx, req.UnitID))
	if errors.Is(err, ErrNotFound) || err == nil && v.Author.ID != p.Author.ID {
		return nil, FieldError{Field: "unitId", Msg: "pick a book of " + p.Author.Name}
	}
	if err != nil {
		return nil, err
	}
	if req.EditionID != 0 {
		eds, err := s.d.Repo.Editions(ctx, v.Work.ID)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(eds, func(e domain.Edition) bool { return e.ID == req.EditionID }) {
			return nil, FieldError{Field: "editionId", Msg: "pick an edition of " + v.Work.Title}
		}
	}
	return checkOrder(p.Files, v.Unit.Format, req.Order)
}

// checkOrder accepts the pending files of the unit's format, each once,
// and answers them in the owner's order.
func checkOrder(files []PayloadFile, f domain.BookFormat, order []string) ([]PayloadFile, error) {
	var out []PayloadFile
	for _, rel := range order {
		i := slices.IndexFunc(files, func(pf PayloadFile) bool { return pf.Rel == rel })
		if i < 0 || !IsFormat(rel, f) || slices.ContainsFunc(out, func(pf PayloadFile) bool { return pf.Rel == rel }) {
			break
		}
		out = append(out, files[i])
	}
	if len(order) == 0 || len(out) != len(order) || len(out) != len(files) {
		return nil, FieldError{Field: "order", Msg: "list the download's " + string(f) + " files, each once"}
	}
	return out, nil
}

// Rename is one file's planned move under the current naming.
type Rename struct {
	FileID int64  `json:"fileId"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// RenamePreview lists where an author's files would move under the
// current naming; nothing changes on disk.
func (s *Service) RenamePreview(ctx context.Context, authorID int64) ([]Rename, error) {
	a, err := found(s.d.Repo.Author(ctx, authorID))
	if err != nil {
		return nil, err
	}
	units, err := s.d.Repo.AuthorUnits(ctx, authorID)
	out := []Rename{}
	for _, u := range units {
		if err != nil {
			break
		}
		var more []Rename
		more, err = s.unitRenames(ctx, a, u)
		out = append(out, more...)
	}
	return out, err
}

func (s *Service) unitRenames(ctx context.Context, a domain.Author, u domain.BookUnit) ([]Rename, error) {
	links, err := s.d.Repo.UnitFiles(ctx, u.ID)
	if err != nil || len(links) == 0 {
		return nil, err
	}
	w, err := found(s.d.Repo.Work(ctx, u.WorkID))
	if err != nil {
		return nil, err
	}
	var out []Rename
	for _, l := range links {
		f, ok, err := s.d.Files.File(ctx, l.FileID)
		if err != nil {
			return nil, err
		}
		to := FilePath(a, w, u, l.Part, len(links), filepath.Ext(f.Path), f.Path, s.d.Naming())
		if ok && to != f.Path {
			out = append(out, Rename{FileID: f.ID, From: f.Path, To: to})
		}
	}
	return out, nil
}

func downloadID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return api.PathInt(w, r, "downloadId", false)
}

func (s *Service) pendingRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := downloadID(w, r); ok {
		p, err := s.Pending(r.Context(), id)
		answer(w, http.StatusOK, p, err)
	}
}

func (s *Service) assignRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := downloadID(w, r)
	var req AssignRequest
	if ok && api.DecodeJSON(w, r, &req) {
		o, err := s.Assign(r.Context(), id, req)
		answer(w, http.StatusOK, o, err)
	}
}

func (s *Service) renameRoute(w http.ResponseWriter, r *http.Request) {
	if id, ok := PathID(w, r); ok {
		out, err := s.RenamePreview(r.Context(), id)
		answer(w, http.StatusOK, out, err)
	}
}
