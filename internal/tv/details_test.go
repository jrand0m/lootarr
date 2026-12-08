// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// seasonMeta adds the one-request series summary and season lookups.
type seasonMeta struct {
	*fakeMeta
	summaries, seasons int
}

func (m *seasonMeta) SeriesSummary(_ context.Context, ids map[string]string) (plugin.SeriesRecord, error) {
	m.summaries++
	r := m.rec
	r.Episodes = nil
	r.Seasons = []plugin.SeasonRecord{{Number: 1, EpisodeCount: 2, Rating: 8}}
	return r, nil
}

func (m *seasonMeta) Season(_ context.Context, ids map[string]string, n int) (plugin.SeasonRecord, error) {
	m.seasons++
	return plugin.SeasonRecord{Number: n, Name: "From the provider", EpisodeCount: 1}, nil
}

func TestSummaryDerivesSeasonsFromEpisodesWithoutTheShortcut(t *testing.T) {
	h := newHarness(t)
	got, err := h.svc.Summary(context.Background(), map[string]string{"tmdb": "77"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Episodes) != 0 || len(got.Seasons) != 3 || got.LibraryID != 0 {
		t.Fatalf("%+v", got)
	}
	s0, s2 := got.Seasons[0], got.Seasons[2]
	if s0.Number != 0 || s0.EpisodeCount != 1 || s2.Number != 2 || s2.EpisodeCount != 3 || !s2.AirDate.Equal(*at(-10)) {
		t.Errorf("%+v %+v", s0, s2)
	}
}

func TestSummaryMarksALibrarySeries(t *testing.T) {
	h := newHarness(t)
	s := h.add(t, "all")
	got, err := h.svc.Summary(context.Background(), map[string]string{"tvdb": "321"})
	if err != nil || got.LibraryID != s.ID {
		t.Fatalf("%+v %v", got.LibraryID, err)
	}
}

func TestSummaryAndSeasonUseTheShortcutWhenOffered(t *testing.T) {
	h := newHarness(t)
	m := &seasonMeta{fakeMeta: h.meta}
	h.svc.d.Metadata = func() (plugin.SeriesMetadata, bool) { return m, true }
	got, err := h.svc.Summary(context.Background(), map[string]string{"tmdb": "77"})
	if err != nil || len(got.Seasons) != 1 || got.Seasons[0].Rating != 8 || m.summaries != 1 || h.meta.gets != 0 {
		t.Fatalf("%+v %v %d %d", got, err, m.summaries, h.meta.gets)
	}
	season, err := h.svc.SeasonOf(context.Background(), map[string]string{"tmdb": "77"}, 4)
	if err != nil || season.Name != "From the provider" || m.seasons != 1 || h.meta.gets != 0 {
		t.Fatalf("%+v %v", season, err)
	}
}

func TestSeasonOfFallsBackToTheFullSeries(t *testing.T) {
	h := newHarness(t)
	season, err := h.svc.SeasonOf(context.Background(), map[string]string{"tmdb": "77"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if season.Number != 2 || season.EpisodeCount != 3 || len(season.Episodes) != 3 || season.Episodes[0].Title != "Return" ||
		!season.AirDate.Equal(*at(-10)) {
		t.Fatalf("%+v", season)
	}
	if _, err := h.svc.SeasonOf(context.Background(), map[string]string{"tmdb": "77"}, 9); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("missing season: %v", err)
	}
}

func TestDetailsNeedMetadata(t *testing.T) {
	h := newHarness(t)
	h.svc.d.Metadata = func() (plugin.SeriesMetadata, bool) { return nil, false }
	if _, err := h.svc.Summary(context.Background(), map[string]string{"tmdb": "77"}); !errors.Is(err, ErrNoMetadata) {
		t.Errorf("summary: %v", err)
	}
	if _, err := h.svc.SeasonOf(context.Background(), map[string]string{"tmdb": "77"}, 1); !errors.Is(err, ErrNoMetadata) {
		t.Errorf("season: %v", err)
	}
	h.meta.err = errors.New("down")
	h.svc.d.Metadata = func() (plugin.SeriesMetadata, bool) { return h.meta, true }
	if _, err := h.svc.Summary(context.Background(), map[string]string{"tmdb": "77"}); err == nil {
		t.Error("provider error swallowed")
	}
	if _, err := h.svc.SeasonOf(context.Background(), map[string]string{"tmdb": "77"}, 1); err == nil {
		t.Error("provider error swallowed")
	}
}

func TestSummaryKeepsTheProvidersSeasons(t *testing.T) {
	h := newHarness(t)
	h.meta.set(func(r *plugin.SeriesRecord) { r.Seasons = []plugin.SeasonRecord{{Number: 1, Rating: 9}} })
	got, err := h.svc.Summary(context.Background(), map[string]string{"tmdb": "77"})
	if err != nil || len(got.Seasons) != 1 || got.Seasons[0].Rating != 9 {
		t.Fatalf("%+v %v", got.Seasons, err)
	}
}
