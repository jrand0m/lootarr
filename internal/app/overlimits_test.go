// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/overlimits"
	"github.com/jrand0m/lootarr/internal/rules"
)

func TestOverLimitsRuleListsAndChoosesFilesAboveTheProfile(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	st := f.a.d.Store
	m, _, err := st.Movies().Add(ctx, domain.Movie{TMDBID: 1, Title: "Big", Monitored: true, MinAvailability: domain.AvailReleased,
		Path: "/m/Big", ProfileKey: "hd1080p"})
	if err != nil {
		t.Fatal(err)
	}
	air := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	s, _, err := st.TV().AddSeries(ctx, domain.Series{TMDBID: 7, Title: "Show", Year: 2024, Genres: []string{}, Tags: []string{}, RootFolder: "/tv",
		Path: "/tv/Show", ProfileKey: "hd1080p", Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll, Monitored: true, AddedAt: air},
		[]domain.Season{{Number: 1, Monitored: true}}, []domain.Episode{{Season: 1, Number: 1, Title: "Pilot", AirAt: &air, Monitored: true, InMetadata: true}})
	if err != nil {
		t.Fatal(err)
	}
	eps, _ := st.TV().Episodes(ctx, s.ID)
	mf, _ := st.Library().SaveFile(ctx, domain.LibraryFile{Item: m.Ref(), Path: "/m/Big/Big.mkv", Quality: "webdl-2160p", Size: 20e9})
	ef, _ := st.Library().SaveFile(ctx, domain.LibraryFile{Item: eps[0].Ref(), Path: "/tv/Show/e.mkv", Quality: "remux-1080p", Size: 9e9})
	_, _ = st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindTV, ID: 999}, Path: "/tv/gone.mkv", Quality: "webdl-2160p"})
	counts, err := f.a.Rules.Run(ctx, overlimits.RuleID)
	if err != nil || counts[rules.ClassWouldAct] != 2 {
		t.Fatalf("dry-run: %v %v", counts, err)
	}
	if it, ok := f.a.overLimitsItem(ctx, eps[0].Ref()); !ok || it.Title != "Show S01E01" {
		t.Fatalf("episode item %+v", it)
	}
	if _, ok := f.a.overLimitsItem(ctx, domain.ItemRef{Kind: domain.KindTV, ID: 999}); ok {
		t.Fatal("a missing episode is no item")
	}
	if _, ok := f.a.overLimitsItem(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: 999}); ok {
		t.Fatal("a missing movie is no item")
	}
	f.a.Rules.SetModes(map[string]rules.Mode{overlimits.RuleID: rules.ModeLive})
	for _, j := range f.a.overLimitsJobs() {
		if err := j.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{mf.ID, ef.ID} {
		if got, _, _ := st.Library().File(ctx, id); !got.Replace {
			t.Errorf("file %d not chosen", id)
		}
	}
}
