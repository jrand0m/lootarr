// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bookauto

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// refs are the book item references of an event: the authors touched and
// the units named.
type refs struct {
	authors, units []int64
}

// split maps an event's book references onto their authors; a unit also
// counts as itself.
func (s *Service) split(ctx context.Context, items []domain.EventItem) refs {
	var r refs
	for _, it := range items {
		switch {
		case it.Ref.Kind != domain.KindBook:
		case it.Ref.Variant == domain.VariantAuthor:
			r.authors = append(r.authors, it.Ref.ID)
		case it.Ref.Variant == domain.VariantWork:
			r.authors = append(r.authors, s.workAuthor(ctx, it.Ref.ID)...)
		default:
			r.units = append(r.units, it.Ref.ID)
			if v, ok, err := s.d.Books.UnitView(ctx, it.Ref.ID); err == nil && ok {
				r.authors = append(r.authors, v.Author.ID)
			}
		}
	}
	slices.Sort(r.authors)
	r.authors = slices.Compact(r.authors)
	return r
}

// workAuthor is a work's author.
func (s *Service) workAuthor(ctx context.Context, workID int64) []int64 {
	if w, ok, err := s.d.Books.Work(ctx, workID); err == nil && ok {
		return []int64{w.AuthorID}
	}
	return nil
}

// OnEvent keeps the wanted index current and runs the searches on add (when
// asked) and when a work comes out.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	r := s.split(ctx, ev.Items)
	for _, id := range r.authors {
		s.refreshAuthor(ctx, id)
	}
	if s.searchable() != nil {
		return
	}
	s.bundles.Monitor(ev, r.authors, r.units, s.index.OfAuthor, nice.GroupBy(s.index.Wanted, func(e Entry) int64 { return e.AuthorID }))
	data, _ := ev.Data.(domain.ItemEventData)
	switch {
	case ev.Type == domain.EvItemAdded && data.SearchNow:
		s.searchAdded(ctx, r)
	case ev.Type == domain.EvItemAvailable:
		s.SearchWanted(ctx, r.units)
	}
}

// searchAdded searches what was just added: a book added on its own only
// its units, an author all its wanted works.
func (s *Service) searchAdded(ctx context.Context, r refs) {
	if len(r.units) > 0 {
		s.SearchWanted(ctx, r.units)
		return
	}
	for _, id := range r.authors {
		_, err := s.SearchAuthor(ctx, id, domain.OriginAutomatic)
		s.warn("search on add", err, "author", id)
	}
}

// OnEvents handles one bus event: failures first, then the index and the
// searches it asks for.
func (s *Service) OnEvents(ctx context.Context, ev domain.Event) {
	s.OnFailure(ctx, ev)
	s.OnEvent(ctx, ev)
}

// OnFailure searches again for the units of a failed or removed download
// (the blocklist entry is added by the shared automation).
func (s *Service) OnFailure(ctx context.Context, ev domain.Event) {
	if !automation.Researches(ev) || s.searchable() != nil {
		return
	}
	r := s.split(ctx, ev.Items)
	for _, id := range r.authors {
		s.refreshAuthor(ctx, id)
	}
	s.SearchWanted(nice.WithFresh(ctx, true), r.units) // the earlier pick went wrong: ask the indexers anew
}

// SearchWanted searches each still-wanted unit (the backlog and release
// searches).
func (s *Service) SearchWanted(ctx context.Context, ids []int64) { s.searchWanted(ctx, ids) }

func (s *Service) searchWanted(ctx context.Context, ids []int64) Summary {
	var sum Summary
	for _, id := range ids {
		if _, ok := s.index.Wanted(id); ok {
			got, err := s.SearchUnit(ctx, id, domain.OriginAutomatic)
			s.warn("unit search", err, "unit", id)
			sum.Add(got.Summary)
		}
	}
	return sum
}

// StartBundles lets monitoring bundles run with ctx.
func (s *Service) StartBundles(ctx context.Context) { s.bundles.Start(ctx, s.runBundle) }

// WaitBundles blocks until no bundle runs (shutdown and tests).
func (s *Service) WaitBundles() { s.bundles.Wait() }

// runBundle searches an author's bundled units one by one and reports what
// it cost.
func (s *Service) runBundle(ctx context.Context, authorID int64, ids []int64) {
	if a, ok, err := s.d.Books.Author(ctx, authorID); err == nil && ok {
		s.ops().Bundle(ctx, a.EventItem(), s.index.Keep(ids), nil, "books: bundled search", "author", "units")
	}
}
