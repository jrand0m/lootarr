// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// episodeIDs maps SxxEyy codes of the show to episode ids.
func (e *env) episodeIDs(t *testing.T, s domain.Series) map[string]int64 {
	t.Helper()
	eps, err := e.tv.Episodes(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, ep := range eps {
		out[ep.Code()] = ep.ID
	}
	return out
}

func TestAddWithoutSearchNowSearchesNothing(t *testing.T) {
	e := newEnv(t)
	e.add(t, false)
	if got := e.ix.texts(); len(got) != 0 {
		t.Fatalf("searched on a plain add: %q", got)
	}
}

func TestSearchWantedSearchesALoneEpisodeByItself(t *testing.T) {
	e := newEnv(t)
	ids := e.episodeIDs(t, e.add(t, false))
	e.svc.SearchWanted(ctx, []int64{ids["S02E01"]})
	if got := e.ix.texts(); !slices.Equal(got, []string{"Example Show S02E01"}) {
		t.Fatalf("searches %q", got)
	}
}

func TestSearchWantedSearchesASeasonOnce(t *testing.T) {
	e := newEnv(t)
	e.ix.bySeason[1] = []string{"Example.Show.S01.1080p.WEB-DL.x264-GRP"}
	ids := e.episodeIDs(t, e.add(t, false))
	e.svc.SearchWanted(ctx, []int64{ids["S01E01"], ids["S01E02"], ids["S01E03"], ids["S01E04"]})
	if got := e.ix.texts(); !slices.Equal(got, []string{"Example Show S01"}) {
		t.Fatalf("searches %q", got)
	}
}
