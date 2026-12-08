// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Unit is what a hinted grab or search is for: one episode (EpisodeID set)
// or a season pack (EpisodeID 0) of a series.
type Unit struct {
	SeriesID  int64
	Season    int
	EpisodeID int64
}

// request is the search request of the unit: the episode's, or the season's.
func request(sc scope, u Unit) (domain.SearchRequest, error) {
	if u.EpisodeID == 0 {
		return tv.SeasonRequest(sc.series, u.Season, inSeason(sc.episodes, u.Season), domain.OriginAutomatic), nil
	}
	e, ok := sc.byID(u.EpisodeID)
	if !ok {
		return domain.SearchRequest{}, tv.ErrNotFound
	}
	return tv.EpisodeRequest(sc.series, e, domain.OriginAutomatic), nil
}

// DecideHinted decides a release for the unit's series (see
// automation.Hints).
func (s *Service) DecideHinted(ctx context.Context, u Unit, rel domain.Release, replaces int64) (automation.Decided, error) {
	return s.hints().DecideHinted(ctx, u, rel, replaces)
}

// GrabHinted grabs a release for the unit (see automation.Hints).
func (s *Service) GrabHinted(ctx context.Context, u Unit, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	return s.hints().GrabHinted(ctx, u, rel, h)
}

func (s *Service) hints() automation.Hints[Unit, scope] {
	return automation.Hints[Unit, scope]{Scope: s.unitScope, Decide: s.decideOne, Grab: s.grabWith}
}

// unitScope is the scope of the unit's series once the unit is in it.
func (s *Service) unitScope(ctx context.Context, u Unit) (scope, error) {
	sc, err := s.scopeOf(ctx, u.SeriesID)
	if err != nil {
		return sc, err
	}
	_, err = request(sc, u)
	return sc, err
}

// SearchOne runs the unit's search request against one indexer instance,
// honouring its query limit.
func (s *Service) SearchOne(ctx context.Context, u Unit, indexer domain.ObjectKey) ([]domain.Release, error) {
	sc, err := s.scopeOf(ctx, u.SeriesID)
	if err != nil {
		return nil, err
	}
	req, err := request(sc, u)
	if err != nil {
		return nil, err
	}
	g := automation.Gatherer{Log: s.d.Log, Allow: automation.QueryAllow(s.d.Searches, s.d.Now)}
	return automation.SearchIndexer(ctx, g, s.d.Indexers(), indexer, req)
}
