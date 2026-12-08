// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"maps"
	"slices"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/tv"
)

// StartBundles lets monitoring bundles run with ctx.
func (s *Service) StartBundles(ctx context.Context) { s.bundles.Start(ctx, s.runBundle) }

// WaitBundles blocks until no bundle runs (shutdown and tests).
func (s *Service) WaitBundles() { s.bundles.Wait() }

// runBundle searches a series' bundled episodes and reports what it cost.
func (s *Service) runBundle(ctx context.Context, seriesID int64, ids []int64) {
	var wanted []int64
	seasons := map[int]struct{}{}
	for _, id := range ids {
		if e, ok := s.index.Wanted(id); ok {
			wanted = append(wanted, id)
			seasons[e.Episode.Season] = struct{}{}
		}
	}
	ser, err := s.d.TV.Series(ctx, seriesID)
	if err != nil || len(wanted) == 0 || s.searchable() != nil {
		return
	}
	ctx, rep := nice.WithReport(ctx)
	sum := s.searchWanted(ctx, wanted)
	data := nice.BundleData(len(wanted), slices.Sorted(maps.Keys(seasons)), sum.Searches, len(s.d.Indexers()), rep.Counts())
	s.d.Log.Info("bundled search", "series", ser.Title, "episodes", data.Items, "seasons", data.Seasons, "searches", data.Searches,
		"sent", data.Sent, "stored", data.Stored, "withoutStored", data.WithoutStored)
	s.publish(domain.EvSearchBundled, "automation", []domain.EventItem{ser.EventItem()}, data)
}

// prewarm sends one series-level search for every series with wanted
// episodes in two or more seasons to the indexers that can vouch for a
// complete answer; the answers are stored and stand in for the season and
// episode searches that follow.
func (s *Service) prewarm(ctx context.Context, ids []int64) {
	set := s.bundles.Settings()
	if !set.Enabled {
		return
	}
	broad := vouching(s.d.Indexers())
	if len(broad) == 0 {
		return
	}
	for _, id := range seriesSpanningSeasons(s.index, ids) {
		ser, err := s.d.TV.Series(ctx, id)
		if err != nil {
			continue
		}
		req := tv.SeasonRequest(ser, 0, nil, domain.OriginAutomatic)
		req.Text, req.Limit = ser.Title, set.SeriesResults
		g := automation.Gatherer{Log: s.d.Log}
		g.Gather(ctx, broad, req, automation.NopEmitter, func(automation.Indexer, []domain.Release) {})
	}
}

// vouching keeps the indexers that can say an answer is complete.
func vouching(ixs []automation.Indexer) []automation.Indexer {
	var out []automation.Indexer
	for _, ix := range ixs {
		if v, ok := ix.Impl.(interface{ Vouches() bool }); ok && v.Vouches() {
			out = append(out, ix)
		}
	}
	return out
}

// seriesSpanningSeasons lists, in order of first appearance, the series
// whose wanted episodes among ids fall in two or more seasons.
func seriesSpanningSeasons(x *Index, ids []int64) []int64 {
	seasons := map[int64]map[int]struct{}{}
	var order []int64
	for _, id := range ids {
		e, ok := x.Wanted(id)
		if !ok {
			continue
		}
		if seasons[e.Series.ID] == nil {
			seasons[e.Series.ID] = map[int]struct{}{}
			order = append(order, e.Series.ID)
		}
		seasons[e.Series.ID][e.Episode.Season] = struct{}{}
	}
	var out []int64
	for _, id := range order {
		if len(seasons[id]) > 1 {
			out = append(out, id)
		}
	}
	return out
}
