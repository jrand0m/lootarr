// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// AddWorkRequest adds one book by ISBN or Open Library work id.
type AddWorkRequest struct {
	OLID             string   `json:"olId"`
	ISBN             string   `json:"isbn"`
	RootFolder       string   `json:"rootFolder"`
	EbookProfile     string   `json:"ebookProfile"`
	AudiobookProfile string   `json:"audiobookProfile"`
	MetadataProfile  string   `json:"metadataProfile"`
	Formats          []string `json:"formats"`
	Tags             []string `json:"tags"`
	SearchNow        bool     `json:"searchNow"`
}

// found work of an add-book request.
type bookHit struct {
	work    plugin.BookWorkRecord
	edition *plugin.BookEditionRecord
}

// AddWork adds one book: a missing author is added following no new works
// with only this work monitored; under a known author the work is added or
// wanted and monitored in the chosen formats, leaving its other works as
// they are. A work already wanted and monitored in those formats answers
// unchanged with created=false.
func (s *Service) AddWork(ctx context.Context, req AddWorkRequest) (WorkDetail, bool, error) {
	md, err := s.metadata()
	if err != nil {
		return WorkDetail{}, false, err
	}
	hit, err := resolveWork(ctx, md, req)
	if err != nil {
		return WorkDetail{}, false, err
	}
	formats, err := parseFormats(req.Formats)
	if err != nil {
		return WorkDetail{}, false, err
	}
	a, known, err := s.workAuthor(ctx, req, hit.work)
	if err != nil {
		return WorkDetail{}, false, err
	}
	w, changed, err := s.wantWork(ctx, a, hit.work, formats, known, req.SearchNow)
	if err == nil && hit.edition != nil {
		err = s.keepEdition(ctx, w.ID, *hit.edition)
	}
	if err != nil {
		return WorkDetail{}, false, err
	}
	d, err := s.Work(ctx, w.ID)
	return d, changed || !known, err
}

// workAuthor is the work's first author, added following no new works with
// only this work monitored when missing; known reports it was there.
func (s *Service) workAuthor(ctx context.Context, req AddWorkRequest, w plugin.BookWorkRecord) (domain.Author, bool, error) {
	if len(w.AuthorIDs) == 0 {
		return domain.Author{}, false, FieldError{Field: "olId", Msg: w.Title + " names no author"}
	}
	a, known, err := s.d.Repo.AuthorByOLID(ctx, w.AuthorIDs[0])
	if err != nil || known {
		return a, known, err
	}
	a, _, err = s.AddAuthor(ctx, AddAuthorRequest{OLID: w.AuthorIDs[0], RootFolder: req.RootFolder, EbookProfile: req.EbookProfile,
		AudiobookProfile: req.AudiobookProfile, MetadataProfile: req.MetadataProfile, Formats: req.Formats, Monitor: string(domain.BookMonitorSelected),
		Selected: []string{w.ID}, NewWorks: string(domain.NewWorksNone), Tags: req.Tags, SearchNow: req.SearchNow})
	return a, false, err
}

// resolveWork finds the work an ISBN or a work id names.
func resolveWork(ctx context.Context, md plugin.BookMetadata, req AddWorkRequest) (bookHit, error) {
	var hit bookHit
	var err error
	switch {
	case strings.TrimSpace(req.ISBN) != "":
		isbn, ok := parse.ValidISBN(req.ISBN)
		if !ok {
			return hit, FieldError{Field: "isbn", Msg: req.ISBN + " is not a valid ISBN-10 or ISBN-13"}
		}
		var ed plugin.BookEditionRecord
		ed, hit.work, err = md.EditionByISBN(ctx, isbn)
		hit.edition = &ed
	case olIDRe.MatchString(req.OLID) && strings.HasSuffix(req.OLID, "W"):
		hit.work, err = md.Work(ctx, req.OLID)
	default:
		return hit, FieldError{Field: "olId", Msg: "an ISBN or an Open Library work id such as OL123W is required"}
	}
	if errors.Is(err, plugin.ErrNotFound) {
		err = ErrNotFound
	}
	return hit, err
}

// wantWork stores the work under its author when missing, wants and
// monitors it in the chosen formats, and announces the units it changed.
func (s *Service) wantWork(ctx context.Context, a domain.Author, rec plugin.BookWorkRecord, formats []domain.BookFormat, announce, searchNow bool) (domain.Work, bool, error) {
	w, err := s.storeWork(ctx, a, rec, formats)
	if err != nil {
		return w, false, err
	}
	units, err := s.d.Repo.Units(ctx, w.ID)
	if err != nil || len(unitsToWant(units, formats)) == 0 {
		return w, false, err
	}
	want := map[domain.BookFormat]bool{}
	for _, f := range formats {
		want[f] = true
	}
	if err := s.d.Repo.SetWanted(ctx, w.ID, want); err != nil {
		return w, false, err
	}
	if units, err = s.d.Repo.Units(ctx, w.ID); err != nil {
		return w, false, err
	}
	ids := unitsToWant(units, formats)
	if _, err := s.d.Repo.SetUnitsMonitored(ctx, ids, true, domain.PinOwner); err != nil {
		return w, false, err
	}
	if announce {
		s.announceUnits(ctx, ids, searchNow)
	}
	return w, true, nil
}

// storeWork answers the stored work of rec, storing it under its author
// with units of the chosen formats when missing.
func (s *Service) storeWork(ctx context.Context, a domain.Author, rec plugin.BookWorkRecord, formats []domain.BookFormat) (domain.Work, error) {
	w, ok, err := s.d.Repo.WorkByOLID(ctx, rec.ID)
	if err != nil || ok {
		return w, err
	}
	if err := s.d.Repo.SyncWorks(ctx, a.ID, []store.NewWork{{Work: WorkOf(a.OLID, rec), Units: UnitsFor(formats, false)}}); err != nil {
		return w, err
	}
	return found(s.d.Repo.WorkByOLID(ctx, rec.ID))
}

// unitsToWant are the units of the chosen formats not yet wanted and
// monitored, or the chosen formats' ids still missing as -1.
func unitsToWant(units []domain.BookUnit, formats []domain.BookFormat) []int64 {
	var out []int64
	for _, f := range formats {
		i := slices.IndexFunc(units, func(u domain.BookUnit) bool { return u.Format == f })
		switch {
		case i < 0:
			out = append(out, -1)
		case !units[i].Wanted || !units[i].Monitored:
			out = append(out, units[i].ID)
		}
	}
	return out
}

// announceUnits publishes item.added for units the owner asked for.
func (s *Service) announceUnits(ctx context.Context, ids []int64, searchNow bool) {
	var items []domain.EventItem
	for _, id := range ids {
		if v, ok, err := s.d.Repo.UnitView(ctx, id); err == nil && ok {
			items = append(items, UnitItem(v.Author, v.Work, v.Unit))
		}
	}
	s.publish(ctx, domain.EvItemAdded, "user", items, domain.ItemEventData{Monitored: true, SearchNow: searchNow})
}

// keepEdition stores the edition an ISBN found unless it is known.
func (s *Service) keepEdition(ctx context.Context, workID int64, rec plugin.BookEditionRecord) error {
	e := EditionOf(workID, rec)
	if _, ok, err := s.d.Repo.EditionByISBN(ctx, e.ISBN13); err != nil || ok {
		return err
	}
	_, err := s.d.Repo.AddEdition(ctx, e)
	return err
}
