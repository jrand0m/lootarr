// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// Summary is a series from the provider with its seasons and no episodes,
// marked when it is in the library. A provider that cannot answer a summary
// on its own is asked for the whole series and the seasons are counted from
// its episodes.
func (s *Service) Summary(ctx context.Context, ids map[string]string) (LookupItem, error) {
	md, ok := s.d.Metadata()
	if !ok {
		return LookupItem{}, ErrNoMetadata
	}
	rec, err := summaryOf(ctx, md, ids)
	if err != nil {
		return LookupItem{}, err
	}
	out := LookupItem{SeriesRecord: rec}
	id, _ := strconv.ParseInt(rec.IDs["tmdb"], 10, 64)
	have, ok, err := s.d.Repo.SeriesByTMDB(ctx, id)
	if ok {
		out.LibraryID = have.ID
	}
	return out, err
}

func summaryOf(ctx context.Context, md plugin.SeriesMetadata, ids map[string]string) (plugin.SeriesRecord, error) {
	if sm, ok := md.(plugin.SeasonMetadata); ok {
		return sm.SeriesSummary(ctx, ids)
	}
	rec, err := md.Series(ctx, ids)
	if len(rec.Seasons) == 0 {
		rec.Seasons = SeasonsOf(rec.Episodes)
	}
	rec.Episodes = nil
	return rec, err
}

// SeasonOf is one season of a series with its episodes.
func (s *Service) SeasonOf(ctx context.Context, ids map[string]string, number int) (plugin.SeasonRecord, error) {
	md, ok := s.d.Metadata()
	if !ok {
		return plugin.SeasonRecord{}, ErrNoMetadata
	}
	if sm, ok := md.(plugin.SeasonMetadata); ok {
		return sm.Season(ctx, ids, number)
	}
	rec, err := md.Series(ctx, ids)
	if err != nil {
		return plugin.SeasonRecord{}, err
	}
	for _, season := range seasonsWithEpisodes(rec.Episodes) {
		if season.Number == number {
			return season, nil
		}
	}
	return plugin.SeasonRecord{}, fmt.Errorf("no season %d: %w", number, plugin.ErrNotFound)
}

// SeasonsOf summarises episodes into seasons in order: count and the
// earliest air date (pure).
func SeasonsOf(eps []plugin.EpisodeRecord) []plugin.SeasonRecord {
	out := seasonsWithEpisodes(eps)
	for i := range out {
		out[i].Episodes = nil
	}
	return out
}

func seasonsWithEpisodes(eps []plugin.EpisodeRecord) []plugin.SeasonRecord {
	var out []plugin.SeasonRecord
	at := map[int]int{}
	for _, e := range eps {
		i, ok := at[e.Season]
		if !ok {
			i = len(out)
			at[e.Season] = i
			out = append(out, plugin.SeasonRecord{Number: e.Season})
		}
		s := &out[i]
		s.Episodes = append(s.Episodes, e)
		s.EpisodeCount++
		if e.AirAt != nil && (s.AirDate == nil || e.AirAt.Before(*s.AirDate)) {
			s.AirDate = e.AirAt
		}
	}
	return out
}
