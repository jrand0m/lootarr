// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
)

// DecideHinted decides a release for an album (see automation.Hints).
func (s *Service) DecideHinted(ctx context.Context, albumID int64, rel domain.Release, replaces int64) (automation.Decided, error) {
	return s.hints().DecideHinted(ctx, albumID, rel, replaces)
}

// GrabHinted grabs a release for an album (see automation.Hints).
func (s *Service) GrabHinted(ctx context.Context, albumID int64, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	return s.hints().GrabHinted(ctx, albumID, rel, h)
}

func (s *Service) hints() automation.Hints[int64, scope] {
	return automation.Hints[int64, scope]{Scope: s.scopeOf, Decide: s.decideOne, Grab: s.grabWith}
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
