// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestUpgradesOffEpisodeIsNeverBelowCutoff(t *testing.T) {
	testkit.Profiles(t, testkit.Profile("keep", domain.KindTV, "webdl-1080p", false, "webdl-720p", "webdl-1080p"))
	ser := domain.Series{Monitored: true, ProfileKey: "keep"}
	ep := domain.Episode{Monitored: true, AirAt: at(-1)}
	if r := WantedReason(ser, ep, cur("webdl-720p"), day0); r != automation.ReasonNotWanted {
		t.Fatalf("upgrades off: %q", r)
	}
	if r := WantedReason(ser, ep, nil, day0); r != automation.ReasonMissing {
		t.Fatalf("still missing without a file: %q", r)
	}
}

// countingStates counts the reads of a kind's search states.
type countingStates struct {
	automation.SearchStates
	reads int
}

func (c *countingStates) States(ctx context.Context, k domain.MediaKind) (map[int64]domain.SearchState, error) {
	c.reads++
	return c.SearchStates.States(ctx, k)
}

func TestCutoffEpisodesListsEpisodesBelowTheirCutoff(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	eps, _ := e.tv.Episodes(ctx, s.ID)
	low := eps[1]
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: low.Ref(), Path: "/tv/low.mkv", Quality: "hdtv-720p", Revision: 1, AddedAt: day0})
	if err := e.tv.SetEpisodeFile(ctx, []int64{low.ID}, f.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	if m, c := e.svc.Index().Count(automation.ReasonMissing), e.svc.Index().Count(automation.ReasonCutoffUnmet); m != 4 || c != 1 {
		t.Fatalf("missing %d cutoff %d", m, c)
	}
	when := day0.Add(-time.Hour)
	_ = e.st.Searches().SaveState(ctx, domain.SearchState{Item: low.Ref(), LastSearched: &when})
	counting := &countingStates{SearchStates: e.st.Searches()}
	e.svc.d.Searches = counting
	e.svc.d.Art = func(_ domain.ArtRole, o string) string { return "cache:" + o }
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })

	code, body := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff/episodes", "")
	var p struct {
		Items []Entry `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &p); code != 200 || err != nil || len(p.Items) != 1 {
		t.Fatal(code, body)
	}
	got := p.Items[0]
	if got.Episode.ID != low.ID || got.Upgrade == nil || got.Upgrade.CurrentQuality != "hdtv-720p" || got.Search == nil || !got.Search.LastSearched.Equal(when) {
		t.Fatalf("%s", body)
	}
	if got.Series.PosterURL != "cache:https://img.example/p.jpg" || counting.reads != 1 {
		t.Fatalf("artwork through the cache, one states read: %s (%d reads)", body, counting.reads)
	}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/wanted/missing/episodes?limit=1", "")
	if strings.Contains(body, `"upgrade"`) || strings.Contains(body, `"search"`) || !strings.Contains(body, `"posterUrl":"cache:`) {
		t.Fatalf("a missing, unsearched episode carries neither: %s", body)
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff/episodes?cursor=-1", ""); code != 400 {
		t.Fatalf("bad cursor: %d", code)
	}
	if missing, _ := e.svc.Index().Wanted(eps[0].ID); missing.Upgrade != nil {
		t.Fatal("a missing episode has no gap")
	}
}
