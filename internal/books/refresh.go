// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// RefreshResult counts what one author refresh changed.
type RefreshResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
}

// RefreshDue refreshes up to a batch of authors whose refresh is due; an
// author whose refresh fails stays due and the error is logged.
func (s *Service) RefreshDue(ctx context.Context) error {
	due, err := s.d.Repo.DueForRefresh(ctx, s.d.Now(), refreshBatch)
	if err != nil {
		return err
	}
	for _, a := range due {
		_, err := s.RefreshAuthor(ctx, a.ID)
		s.logErr("refresh author", err, "author", a.Name)
	}
	return nil
}

// RefreshAuthor reads the author's works from the provider again: new works
// are added and monitored by the author's new-works mode and metadata
// profile, changed works are updated, works gone upstream stay. It
// publishes item.updated for the author and item.added for each newly
// monitored unit.
func (s *Service) RefreshAuthor(ctx context.Context, id int64) (RefreshResult, error) {
	a, err := found(s.d.Repo.Author(ctx, id))
	if err != nil {
		return RefreshResult{}, err
	}
	md, err := s.metadata()
	if err != nil {
		return RefreshResult{}, err
	}
	b, err := fetchBundle(ctx, md, a.OLID)
	if err != nil {
		return RefreshResult{}, err
	}
	s.remember(ctx, "author:"+a.OLID, b.Author.Name, b)
	works, fresh, res, err := s.refreshPlan(ctx, a, b.Works)
	if err != nil {
		return res, err
	}
	if err := s.d.Repo.SyncWorks(ctx, a.ID, works); err != nil {
		return res, err
	}
	now := s.d.Now()
	if err := s.d.Repo.MarkRefreshed(ctx, a.ID, now, s.nextRefresh(a.ID, now)); err != nil {
		return res, err
	}
	s.d.Log.Info("books: refreshed author", "author", a.Name, "added", res.Added, "updated", res.Updated)
	s.publish(ctx, domain.EvItemUpdated, "system", []domain.EventItem{a.EventItem()}, domain.ItemEventData{Reason: "refresh",
		Monitored: a.Monitored})
	s.announceNew(ctx, a, fresh)
	return res, nil
}

// refreshPlan turns the provider's works into the rows to write; fresh are
// the Open Library ids of new works that get monitored.
func (s *Service) refreshPlan(ctx context.Context, a domain.Author, recs []plugin.BookWorkRecord) ([]store.NewWork, []string, RefreshResult, error) {
	var res RefreshResult
	existing, err := s.d.Repo.Works(ctx, a.ID)
	if err != nil {
		return nil, nil, res, err
	}
	units, err := s.d.Repo.AuthorUnits(ctx, a.ID)
	if err != nil {
		return nil, nil, res, err
	}
	p, err := s.metadataProfile(ctx, a.MetadataProfile)
	if err != nil {
		return nil, nil, res, err
	}
	formats := AuthorFormats(units)
	var out []store.NewWork
	var fresh []string
	for _, m := range MergeWorks(a.OLID, existing, recs) {
		nw := store.NewWork{Work: m.Work}
		if m.New {
			on := a.Monitored && NewWorkMonitored(a.NewWorks, p, m.Work, a.AddedAt)
			nw.Units = UnitsFor(formats, on)
			res.Added++
			if on {
				fresh = append(fresh, m.Work.OLID)
			}
		} else if changed(existing, m.Work) {
			res.Updated++
		}
		out = append(out, nw)
	}
	return out, fresh, res, nil
}

// changed reports whether a provider work differs from the stored row.
func changed(existing []domain.Work, w domain.Work) bool {
	i := slices.IndexFunc(existing, func(e domain.Work) bool { return e.OLID == w.OLID })
	if i < 0 {
		return false
	}
	e := existing[i]
	return e.Title != w.Title || e.FirstYear != w.FirstYear || e.Series != w.Series || e.SeriesPosition != w.SeriesPosition ||
		e.Pages != w.Pages || e.CoverID != w.CoverID || !samePtrTime(e, w)
}

func samePtrTime(a, b domain.Work) bool {
	if a.PublishDate == nil || b.PublishDate == nil {
		return a.PublishDate == b.PublishDate
	}
	return a.PublishDate.Equal(*b.PublishDate)
}

// AuthorFormats are the formats the author wants any work in (ebook when
// none is wanted), so a new work gets units in the same formats.
func AuthorFormats(units []domain.BookUnit) []domain.BookFormat {
	var out []domain.BookFormat
	for _, f := range domain.BookFormats {
		if slices.ContainsFunc(units, func(u domain.BookUnit) bool { return u.Format == f && u.Wanted }) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		out = []domain.BookFormat{domain.FormatEbook}
	}
	return out
}

// metadataProfile is the profile by key; a profile deleted since falls back
// to the standard one.
func (s *Service) metadataProfile(ctx context.Context, key string) (domain.BookMetadataProfile, error) {
	p, ok, err := s.d.Repo.MetadataProfile(ctx, key)
	if err != nil || ok {
		return p, err
	}
	return found(s.d.Repo.MetadataProfile(ctx, "standard"))
}

// announceNew publishes item.added for the units of newly monitored works;
// those already out are searched at once and marked available.
func (s *Service) announceNew(ctx context.Context, a domain.Author, olids []string) {
	if len(olids) == 0 {
		return
	}
	works, err := s.d.Repo.Works(ctx, a.ID)
	if err != nil {
		s.logErr("read new works", err, "author", a.Name)
		return
	}
	now := s.d.Now()
	var out []int64
	for _, w := range works {
		if !slices.Contains(olids, w.OLID) {
			continue
		}
		units, err := s.d.Repo.Units(ctx, w.ID)
		s.logErr("read new units", err, "work", w.Title)
		out = append(out, s.publishUnits(ctx, a, w, units, now)...)
	}
	s.logErr("mark new units available", s.d.Repo.MarkAvailable(ctx, out))
}

// publishUnits publishes item.added for a work's monitored units and
// answers the ones already out.
func (s *Service) publishUnits(ctx context.Context, a domain.Author, w domain.Work, units []domain.BookUnit, now time.Time) []int64 {
	var out []int64
	published := IsPublished(w, now)
	for _, u := range units {
		if !u.Monitored {
			continue
		}
		s.publish(ctx, domain.EvItemAdded, "system", []domain.EventItem{UnitItem(a, w, u)}, domain.ItemEventData{Reason: "new work",
			Monitored: true, SearchNow: published})
		if published {
			out = append(out, u.ID)
		}
	}
	return out
}

// UnitItem snapshots a unit for an event envelope, named
// "Author - Title (format)".
func UnitItem(a domain.Author, w domain.Work, u domain.BookUnit) domain.EventItem {
	it := w.EventItem(a.Name)
	it.Ref, it.Tags, it.Title = u.Ref(), a.Tags, it.Title+" ("+string(u.Format)+")"
	return it
}
