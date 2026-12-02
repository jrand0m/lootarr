package musicauto

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
)

// DecideHinted decides a release for an album as a search would; replaces is
// a download whose queued quality is ignored (0 = none). Nothing is grabbed.
func (s *Service) DecideHinted(ctx context.Context, albumID int64, rel domain.Release, replaces int64) (automation.Decided, error) {
	sc, err := s.scopeOf(ctx, albumID)
	if err != nil {
		return automation.Decided{}, err
	}
	return s.decideOne(automation.WithReplaces(ctx, replaces), sc, rel), nil
}

// GrabHinted grabs a release for an album when the decision accepts it, with
// the payload and client the hint names. A rejection is
// automation.ErrHintRejected with its reasons; shadow mode records
// decision.shadowed and returns automation.ErrShadowed.
func (s *Service) GrabHinted(ctx context.Context, albumID int64, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	sc, err := s.scopeOf(ctx, albumID)
	if err != nil {
		return domain.Grab{}, automation.Decided{}, err
	}
	d := s.decideOne(automation.WithReplaces(ctx, h.Replaces), sc, rel)
	if !d.Decision.Accepted {
		return domain.Grab{}, d, automation.HintRejected(d.Decision)
	}
	g, err := s.grabWith(ctx, sc, d, domain.OriginAutomatic, false, h)
	return g, d, err
}

// SearchOne runs the album's search request against one indexer instance,
// honouring its query limit.
func (s *Service) SearchOne(ctx context.Context, albumID int64, indexer domain.ObjectKey) ([]domain.Release, error) {
	sc, err := s.scopeOf(ctx, albumID)
	if err != nil {
		return nil, err
	}
	g := automation.Gatherer{Log: s.d.Log, Allow: automation.QueryAllow(s.d.Searches, s.d.Now)}
	return automation.SearchIndexer(ctx, g, s.d.Indexers(), indexer, music.AlbumRequest(sc.artist, sc.album, domain.OriginAutomatic))
}
