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

// DecideHinted decides a release for the unit's series as a search would;
// replaces is a download whose queued quality is ignored (0 = none).
// Nothing is grabbed.
func (s *Service) DecideHinted(ctx context.Context, u Unit, rel domain.Release, replaces int64) (automation.Decided, error) {
	sc, err := s.scopeOf(ctx, u.SeriesID)
	if err != nil {
		return automation.Decided{}, err
	}
	if _, err := request(sc, u); err != nil {
		return automation.Decided{}, err
	}
	return s.decideOne(automation.WithReplaces(ctx, replaces), sc, rel), nil
}

// GrabHinted grabs a release for the unit when the decision accepts it, with
// the payload and client the hint names. A rejection is
// automation.ErrHintRejected with its reasons; shadow mode records
// decision.shadowed and returns automation.ErrShadowed.
func (s *Service) GrabHinted(ctx context.Context, u Unit, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	sc, err := s.scopeOf(ctx, u.SeriesID)
	if err != nil {
		return domain.Grab{}, automation.Decided{}, err
	}
	if _, err := request(sc, u); err != nil {
		return domain.Grab{}, automation.Decided{}, err
	}
	d := s.decideOne(automation.WithReplaces(ctx, h.Replaces), sc, rel)
	if !d.Decision.Accepted {
		return domain.Grab{}, d, automation.HintRejected(d.Decision)
	}
	g, err := s.grabWith(ctx, sc, d, domain.OriginAutomatic, false, h)
	return g, d, err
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
