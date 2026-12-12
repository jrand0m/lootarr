// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/store"
)

// ReasonOwner marks a pending import the owner has assigned by hand.
const ReasonOwner = "owner"

// Candidate is an edition a blocked import may be, with how sure the match is.
type Candidate struct {
	EditionID int64   `json:"editionId"`
	Score     float64 `json:"score"`
	Evidence  string  `json:"evidence"`
}

// Assignment is the owner's choice for a blocked book import: the unit, an
// edition and the files in part order.
type Assignment struct {
	UnitID    int64
	EditionID int64
	Order     []string
}

// ImportTarget answers what matching a download to a unit needs; name is
// the download's name.
func (s *Service) ImportTarget(ctx context.Context, unitID int64, name string) (ImportTarget, error) {
	v, err := found(s.d.Repo.UnitView(ctx, unitID))
	if err != nil {
		return ImportTarget{}, err
	}
	eds, err := s.d.Repo.Editions(ctx, v.Work.ID)
	return ImportTarget{Author: v.Author, Work: v.Work, Unit: v.Unit, Editions: eds, Name: name, OtherWork: s.workOfISBN(ctx)}, err
}

// workOfISBN finds the library work an ISBN belongs to.
func (s *Service) workOfISBN(ctx context.Context) func(string) (int64, bool) {
	return func(isbn string) (int64, bool) {
		e, ok, err := s.d.Repo.EditionByISBN(ctx, isbn)
		return e.WorkID, ok && err == nil
	}
}

// Assignment answers the owner's choice for a download, when one was made.
func (s *Service) Assignment(ctx context.Context, downloadID int64) (Assignment, bool, error) {
	p, ok, err := s.d.Repo.Pending(ctx, downloadID)
	if err != nil || !ok || p.Reason != ReasonOwner {
		return Assignment{}, false, err
	}
	a := Assignment{UnitID: p.UnitID}
	var cs []Candidate
	var files []PayloadFile
	err = errors.Join(json.Unmarshal(p.Candidates, &cs), json.Unmarshal(p.Files, &files))
	if len(cs) > 0 {
		a.EditionID = cs[0].EditionID
	}
	for _, f := range files {
		a.Order = append(a.Order, f.Rel)
	}
	return a, err == nil, err
}

// Block keeps a blocked import of a unit for the owner, with the edition
// candidates and the files in their proposed order.
func (s *Service) Block(ctx context.Context, downloadID, unitID int64, m Match) error {
	cands := []Candidate{}
	if m.EditionID != 0 || m.Evidence != "" {
		cands = append(cands, Candidate{EditionID: m.EditionID, Score: m.Confidence, Evidence: m.Evidence})
	}
	files := m.Files
	if files == nil {
		files = []PayloadFile{}
	}
	cj, err1 := json.Marshal(cands)
	fj, err2 := json.Marshal(files)
	if err := cmp.Or(err1, err2); err != nil {
		return err
	}
	return s.d.Repo.PutPending(ctx, store.PendingImport{DownloadID: downloadID, UnitID: unitID, Reason: m.Reason, Candidates: cj, Files: fj,
		CreatedAt: s.d.Now().UTC()})
}

// FileUnit links imported files to a unit in place of its earlier ones and
// clears the download's blocked import.
func (s *Service) FileUnit(ctx context.Context, downloadID, unitID int64, files []domain.BookFile) error {
	if err := s.d.Repo.SetUnitFiles(ctx, unitID, files); err != nil {
		return err
	}
	return s.d.Repo.DropPending(ctx, downloadID)
}

// FilePath names a unit's file (part 0 = the only file) in the library
// with the book naming in effect.
func (s *Service) FilePath(t ImportTarget, part, parts int, ext, original string) string {
	return FilePath(t.Author, t.Work, t.Unit, part, parts, ext, original, s.d.Naming())
}

// FilePath names a unit's file in the author's book folder.
func FilePath(a domain.Author, w domain.Work, u domain.BookUnit, part, parts int, ext, original string, sch naming.Scheme) string {
	v := values(a, w, u)
	if part > 0 {
		v.Part = fmt.Sprintf("%0*d", PartWidth(parts), part)
	}
	return filepath.Join(BookFolder(a, w, sch), sch.FileName(v, naming.DefaultBookFile, ext, original))
}

// BookFolder is a work's folder in the library.
func BookFolder(a domain.Author, w domain.Work, sch naming.Scheme) string {
	return filepath.Join(a.Path, sch.SubName(values(a, w, domain.BookUnit{}), naming.DefaultBookFolder))
}

func values(a domain.Author, w domain.Work, u domain.BookUnit) naming.Values {
	return naming.Values{AuthorName: a.Name, BookTitle: w.Title, BookSeries: w.Series, SeriesPosition: w.SeriesPosition,
		BookFormat: string(u.Format), ReleaseYear: w.FirstYear}
}
