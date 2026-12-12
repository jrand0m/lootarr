// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// EnsureEditions answers a work's editions, fetching up to 200 from the
// provider first when they were never fetched or are older than the refresh
// cadence. Editions added by hand stay. When the provider is down the
// stored editions answer with stale=true.
func (s *Service) EnsureEditions(ctx context.Context, workID int64) ([]domain.Edition, bool, error) {
	w, err := found(s.d.Repo.Work(ctx, workID))
	if err != nil {
		return nil, false, err
	}
	stale := false
	if w.OLID != "" && s.d.Now().Sub(w.EditionsFetchedAt) >= s.cadence() {
		stale = s.fetchEditions(ctx, w) != nil
	}
	eds, err := s.d.Repo.Editions(ctx, workID)
	return eds, stale, err
}

func (s *Service) fetchEditions(ctx context.Context, w domain.Work) error {
	md, err := s.metadata()
	if err != nil {
		return err
	}
	recs, err := md.Editions(ctx, w.OLID, maxEditions)
	if err != nil {
		s.logErr("fetch editions", err, "work", w.Title)
		return err
	}
	eds := make([]domain.Edition, len(recs))
	for i, r := range recs {
		eds[i] = EditionOf(w.ID, r)
	}
	if err := s.d.Repo.SetEditions(ctx, w.ID, eds, s.d.Now()); err != nil {
		return err
	}
	s.d.Log.Info("books: editions fetched", "work", w.Title, "editions", len(eds))
	return nil
}

// EditionOf turns a provider edition into a library edition; the ISBN-13
// is derived from an ISBN-10 when the provider lists only that.
func EditionOf(workID int64, r plugin.BookEditionRecord) domain.Edition {
	e := domain.Edition{WorkID: workID, OLID: r.ID, ASIN: r.ASIN, PublishDate: r.Published, Pages: r.Pages, DurationSec: r.DurationSec,
		ISBN10: first(r.ISBN10), ISBN13: first(r.ISBN13), Language: first(r.Languages), Publisher: first(r.Publishers),
		Narrator: first(r.Narrators)}
	if f, err := domain.ParseBookFormat(r.Format); err == nil {
		e.Format = f
	}
	if e.ISBN13 == "" {
		e.ISBN13 = parse.ISBN13(e.ISBN10)
	}
	return e
}

// first is the first value of s, or "" when s is empty.
func first(s []string) string { return strings.Join(s[:min(len(s), 1)], "") }
