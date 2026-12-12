// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// keepAndHD puts two movie profiles in force: "hd" upgrades to 1080p,
// "keep" has the same cutoff with upgrades off.
func keepAndHD(t *testing.T) {
	testkit.Profiles(t,
		testkit.Profile("hd", domain.KindMovie, "webdl-1080p", true, "webdl-720p", "webdl-1080p"),
		testkit.Profile("keep", domain.KindMovie, "webdl-1080p", false, "webdl-720p", "webdl-1080p"))
}

func TestUpgradesOffIsNeverBelowCutoff(t *testing.T) {
	keepAndHD(t)
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	low := &decide.CurrentFile{Quality: "webdl-720p"}
	top := &decide.CurrentFile{Quality: "webdl-1080p"}
	hd, keep := film, film
	hd.ProfileKey, keep.ProfileKey = "hd", "keep"
	cases := map[string]struct {
		m    domain.Movie
		cur  *decide.CurrentFile
		want Reason
	}{
		"upgrades on, below cutoff":  {hd, low, ReasonCutoffUnmet},
		"upgrades on, at cutoff":     {hd, top, ReasonNotWanted},
		"upgrades on, missing":       {hd, nil, ReasonMissing},
		"upgrades off, below cutoff": {keep, low, ReasonNotWanted},
		"upgrades off, missing":      {keep, nil, ReasonMissing},
	}
	for name, c := range cases {
		if got := WantedReason(c.m, c.cur, now); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestGapOfNamesWhatTheItemHasAndWorksTowards(t *testing.T) {
	p, _ := decide.Lookup(domain.KindMovie, "hd1080p")
	cur := &decide.CurrentFile{Quality: "webdl-720p", FormatScore: 15}
	if g := GapOf(p, cur, ReasonMissing); g != nil {
		t.Fatalf("a missing item has no gap: %+v", g)
	}
	if g := GapOf(p, nil, ReasonCutoffUnmet); g != nil {
		t.Fatalf("no file, no gap: %+v", g)
	}
	g := GapOf(p, cur, ReasonCutoffUnmet)
	want := UpgradeGap{CurrentQuality: "webdl-720p", CurrentScore: 15, CutoffQuality: p.Spec().Cutoff, CutoffScore: p.Spec().CutoffFormatScore}
	if g == nil || *g != want {
		t.Fatalf("%+v", g)
	}
	b, _ := json.Marshal(g)
	if string(b) != `{"currentQuality":"webdl-720p","currentScore":15,"cutoffQuality":"bluray-1080p","cutoffScore":0}` {
		t.Fatal(string(b))
	}
}

func TestIndexEntriesCarryTheirUpgradeGapAndCount(t *testing.T) {
	keepAndHD(t)
	e := newEnv(t)
	if n := e.svc.Index().Count(ReasonCutoffUnmet); n != 0 {
		t.Fatalf("nothing below cutoff yet: %d", n)
	}
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 2}, Path: "/m/a.mkv", Quality: "webdl-720p", FormatScore: 5})
	low := film
	low.ID, low.ProfileKey, low.FileID = 2, "hd", f.ID
	e.mv.m[2] = low
	e.svc.refresh(ctx, 2)
	got, ok := e.svc.Index().Get(2)
	if !ok || got.Upgrade == nil || got.Upgrade.CurrentQuality != "webdl-720p" || got.Upgrade.CurrentScore != 5 || got.Upgrade.CutoffQuality != "webdl-1080p" {
		t.Fatalf("%+v", got)
	}
	if missing, _ := e.svc.Index().Get(film.ID); missing.Upgrade != nil {
		t.Fatalf("a missing movie has no gap: %+v", missing.Upgrade)
	}
	if m, c := e.svc.Index().Count(ReasonMissing), e.svc.Index().Count(ReasonCutoffUnmet); m != 1 || c != 1 {
		t.Fatalf("missing %d cutoff %d", m, c)
	}
	e.svc.Index().Remove(2)
	if c := e.svc.Index().Count(ReasonCutoffUnmet); c != 0 {
		t.Fatalf("removed: %d", c)
	}
}

func TestBacklogSkipsItemsWhoseProfileStopsUpgrades(t *testing.T) {
	keepAndHD(t)
	e := newEnv(t)
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	e.svc.d.Now = func() time.Time { return now }
	for id, key := range map[int64]string{2: "keep", 3: "hd"} {
		f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: id}, Path: "/m/" + key + ".mkv", Quality: "webdl-720p"})
		m := film
		m.ID, m.ProfileKey, m.FileID = id, key, f.ID
		e.mv.m[id] = m
		e.svc.refresh(ctx, id)
	}
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	searched := func(id int64) bool {
		st, _ := e.st.Searches().State(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: id})
		return st.LastSearched != nil && st.LastResult != nil
	}
	if !searched(film.ID) || !searched(3) || searched(2) {
		t.Fatalf("missing %v, upgrades on %v, upgrades off %v", searched(film.ID), searched(3), searched(2))
	}
	if n := len(e.rec.Of(domain.EvSearchCompleted)); n != 2 {
		t.Fatalf("each search still records its result: %d", n)
	}
}
