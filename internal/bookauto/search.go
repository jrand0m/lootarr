// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bookauto

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Summary is the result of one or more unit searches.
type Summary = automation.Searched

// scope is one unit with what deciding a release for it needs.
type scope struct {
	store.UnitView
	editions []domain.Edition
	profile  decide.QualityProfile
	cur      *decide.CurrentFile
}

func (s *Service) scopeOf(ctx context.Context, unitID int64) (scope, error) {
	v, ok, err := s.d.Books.UnitView(ctx, unitID)
	if err != nil || !ok {
		return scope{}, orNotFound(err)
	}
	eds, err := s.d.Books.Editions(ctx, v.Work.ID)
	sc := scope{UnitView: v, editions: eds, profile: books.QualityProfile(v.Author, v.Unit.Format)}
	sc.cur = music.Current(sc.profile, s.files(ctx, v.Unit))
	return sc, err
}

func (sc scope) item() domain.EventItem { return books.UnitItem(sc.Author, sc.Work, sc.Unit) }

// ref is the unit's search-state key (kind and id).
func (sc scope) ref() domain.ItemRef { return domain.ItemRef{Kind: domain.KindBook, ID: sc.Unit.ID} }

// context holds the lookups of the unit's decision.
func (s *Service) context(ctx context.Context, sc scope, rel domain.Release) decide.Context {
	cand, _ := decide.BookQualityOf(parse.ParseBook(rel.Title), rel.Categories, parse.BookFamily(sc.Unit.Format))
	return s.ops().Lookups(ctx, sc.Unit.Ref(), rel, sc.profile, cand.ID)
}

// decideOne decides a release for the unit of the scope.
func (s *Service) decideOne(ctx context.Context, sc scope, rel domain.Release) automation.Decided {
	t := books.Target{Author: sc.Author, Work: sc.Work, Unit: sc.Unit, Editions: sc.editions, Current: sc.cur,
		Context: s.context(ctx, sc, rel), Published: books.IsPublished(sc.Work, s.d.Now())}
	return automation.NewDecided(rel, books.Decide(t, sc.profile, rel))
}

func (s *Service) request(sc scope, origin domain.SearchOrigin) domain.SearchRequest {
	return books.UnitRequest(sc.Author, sc.Work, sc.Unit, sc.editions, origin)
}

// run performs one automatic unit search and grabs the best accepted release.
func (s *Service) run(ctx context.Context, sc scope, origin domain.SearchOrigin) automation.Summary {
	s.d.Log.Info("books: search", "unit", sc.Unit.ID, "item", sc.item().Title, "origin", origin)
	ds, sum := s.ops().Collect(ctx, sc, s.request(sc, origin), automation.NopEmitter)
	if top, n, ok := automation.Best(ds); ok {
		sum.Accepted = n
		switch _, err := s.grab(ctx, sc, top, origin, false, ""); {
		case err == nil:
			sum.Grabbed = top.Release.Title
		case errors.Is(err, automation.ErrShadowed):
			sum.Shadowed = top.Release.Title
		default:
			s.warn("grab", err, "release", top.Release.Title)
		}
	}
	res := domain.SearchEventData{Origin: origin, Indexers: sum.Indexers, Failed: sum.Failed, Releases: sum.Releases,
		Accepted: sum.Accepted, Grabbed: sum.Grabbed, Rejections: automation.Rejections(ds)}
	if s.d.Searches != nil {
		s.warn("save search state", automation.RecordSearch(ctx, s.d.Searches, sc.ref(), s.d.Now().UTC(), res), "unit", sc.Unit.ID)
	}
	s.publish(domain.EvSearchCompleted, "automation", []domain.EventItem{sc.item()}, res)
	return sum
}

// grabItems are the units a grab fills: the unit itself, and for a
// collection every wanted unit of the same format whose work it names.
func (s *Service) grabItems(ctx context.Context, sc scope, rel domain.Release) []domain.EventItem {
	items := []domain.EventItem{sc.item()}
	b := parse.ParseBook(rel.Title)
	if !b.Collection {
		return items
	}
	works, err1 := s.d.Books.Works(ctx, sc.Author.ID)
	units, err2 := s.d.Books.AuthorUnits(ctx, sc.Author.ID)
	s.warn("collection units", errors.Join(err1, err2), "author", sc.Author.ID)
	byID := map[int64]domain.Work{}
	for _, w := range works {
		byID[w.ID] = w
	}
	for _, u := range books.OmnibusUnits(sc.Author, works, units, sc.Unit.Format, b) {
		if u.ID != sc.Unit.ID {
			items = append(items, books.UnitItem(sc.Author, byID[u.WorkID], u))
		}
	}
	return items
}

// grab sends a decided release to the queue linked to its units; in shadow
// mode it records decision.shadowed instead.
func (s *Service) grab(ctx context.Context, sc scope, d automation.Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error) {
	items := s.grabItems(ctx, sc, d.Release)
	switch mode := s.d.Modes.Of(domain.KindBook); mode {
	case domain.ModeShadow:
		s.publish(domain.EvDecisionShadowed, automation.ActorOf(origin), items, domain.GrabEventData{Release: d.Release,
			Decision: d.Decision, Origin: origin, Override: override, Downloader: to})
		return domain.Grab{}, automation.ErrShadowed
	case domain.ModeDisabled:
		return domain.Grab{}, domain.ModeError{Kind: domain.KindBook, Mode: mode}
	}
	g, err := s.d.Queue.Grab(ctx, queue.GrabRequest{Kind: domain.KindBook, Items: items, Release: d.Release,
		Decision: d.Decision, Origin: origin, Override: override, Downloader: to})
	if err == nil {
		s.refreshAuthor(ctx, sc.Author.ID)
	}
	return g, err
}

// SearchUnit searches one unit and grabs the best release.
func (s *Service) SearchUnit(ctx context.Context, id int64, origin domain.SearchOrigin) (Summary, error) {
	return s.ops().Search(ctx, id, origin)
}

// SearchAuthor searches every wanted unit of an author, one by one.
func (s *Service) SearchAuthor(ctx context.Context, authorID int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	if _, ok, err := s.d.Books.Author(ctx, authorID); err != nil || !ok {
		return Summary{}, orNotFound(err)
	}
	var sum Summary
	for _, id := range s.index.OfAuthor(authorID) {
		one, err := s.SearchUnit(ctx, id, origin)
		s.warn("unit search", err, "unit", id)
		sum.Add(one.Summary)
	}
	return sum, nil
}

// Interactive streams every decision for one unit.
func (s *Service) Interactive(ctx context.Context, unitID int64, em automation.Emitter) (automation.Summary, error) {
	return s.ops().Interactive(ctx, unitID, em)
}

// GrabRelease grabs a release from a recent search by hand for a unit,
// sent to one download client (an empty key picks one): the release is
// decided again; accepted and "allowed" overrides go through, "confirm"
// needs confirm, "never" is refused.
func (s *Service) GrabRelease(ctx context.Context, unitID int64, releaseID string, confirm bool, to domain.ObjectKey) (domain.Grab, automation.Decided, error) {
	return s.ops().GrabRelease(ctx, unitID, releaseID, confirm, to)
}

// orNotFound is err, or books.ErrNotFound when the lookup found nothing.
func orNotFound(err error) error {
	if err == nil {
		return books.ErrNotFound
	}
	return err
}
