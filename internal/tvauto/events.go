// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// OnEvent keeps the wanted index current and runs the searches on add (when
// asked) and when an episode airs.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	series, episodes := split(ev.Items)
	for _, id := range series {
		s.refreshSeries(ctx, id)
	}
	for _, id := range episodes {
		s.refreshEpisode(ctx, id)
	}
	if s.searchable() != nil {
		return
	}
	data, _ := ev.Data.(domain.ItemEventData)
	s.bundles.Monitor(ev, series, episodes, s.index.SeriesWanted, nice.GroupBy(s.index.Wanted, func(e Entry) int64 { return e.Series.ID }))
	switch {
	case ev.Type == domain.EvItemAdded && data.SearchNow:
		for _, id := range series {
			_, err := s.SearchSeries(ctx, id, domain.OriginAutomatic)
			s.warn("search on add", err, "series", id)
		}
	case ev.Type == domain.EvItemAvailable:
		s.SearchWanted(ctx, episodes)
	}
}

// OnFailure searches again for the episodes of a failed or removed
// download (the blocklist entry is added by the shared automation).
func (s *Service) OnFailure(ctx context.Context, ev domain.Event) {
	if !automation.Researches(ev) || s.searchable() != nil {
		return
	}
	_, episodes := split(ev.Items)
	for _, id := range episodes {
		s.refreshEpisode(ctx, id)
	}
	s.SearchWanted(nice.WithFresh(ctx, true), episodes) // the earlier pick went wrong: ask the indexers anew
}

// SearchWanted searches each still-wanted episode; several episodes of one
// season are searched as that season. A series with wanted episodes in two
// or more seasons is first searched as a whole on the indexers that can
// vouch for a complete answer, which then answers the season searches.
func (s *Service) SearchWanted(ctx context.Context, ids []int64) {
	s.searchWanted(ctx, ids)
}

func (s *Service) searchWanted(ctx context.Context, ids []int64) Summary {
	s.prewarm(ctx, ids)
	var sum Summary
	done := map[[2]int64]bool{}
	for _, id := range ids {
		e, ok := s.index.Wanted(id)
		if !ok {
			continue
		}
		key := [2]int64{e.Series.ID, int64(e.Episode.Season)}
		if done[key] {
			continue
		}
		if s.siblings(ids, e) > 1 {
			done[key] = true
			got, err := s.SearchSeason(ctx, e.Series.ID, e.Episode.Season, domain.OriginAutomatic)
			s.warn("season search", err, "series", e.Series.ID)
			sum.merge(got)
			continue
		}
		got, err := s.SearchEpisode(ctx, id, domain.OriginAutomatic)
		s.warn("episode search", err, "episode", id)
		sum.merge(got)
	}
	return sum
}

func (s *Service) siblings(ids []int64, e Entry) int {
	n := 0
	for _, id := range ids {
		if o, ok := s.index.Wanted(id); ok && o.Series.ID == e.Series.ID && o.Episode.Season == e.Episode.Season {
			n++
		}
	}
	return n
}

// split separates the TV series refs from the episode refs of an event.
func split(items []domain.EventItem) (series, episodes []int64) {
	for _, it := range items {
		switch {
		case it.Ref.Kind != domain.KindTV:
		case it.Ref.Variant == domain.VariantSeries:
			series = append(series, it.Ref.ID)
		default:
			episodes = append(episodes, it.Ref.ID)
		}
	}
	return series, episodes
}
