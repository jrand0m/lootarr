// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// countingSearches counts the reads of a kind's search states.
type countingSearches struct {
	Searches
	states int
}

func (c *countingSearches) States(ctx context.Context, k domain.MediaKind) (map[int64]domain.SearchState, error) {
	c.states++
	return c.Searches.States(ctx, k)
}

type cutoffPage struct {
	Items []struct {
		Movie   domain.Movie        `json:"movie"`
		Reason  Reason              `json:"reason"`
		Upgrade *UpgradeGap         `json:"upgrade"`
		Search  *domain.SearchState `json:"search"`
	} `json:"items"`
	NextCursor string `json:"nextCursor"`
}

func TestCutoffListPagesItemsBelowTheirCutoff(t *testing.T) {
	keepAndHD(t)
	e := newEnv(t)
	counting := &countingSearches{Searches: e.st.Searches()}
	e.svc.d.Searches = counting
	for _, id := range []int64{4, 2, 3} {
		f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: id}, Path: "/m/" + string(rune('a'+id)) + ".mkv", Quality: "webdl-720p"})
		m := film
		m.ID, m.ProfileKey, m.FileID = id, "hd", f.ID
		e.mv.m[id] = m
		e.svc.refresh(ctx, id)
	}
	at := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	_ = e.st.Searches().SaveState(ctx, domain.SearchState{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 3}, LastSearched: &at,
		LastResult: &domain.SearchEventData{Releases: 12}})
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })

	code, body := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff?limit=2", "")
	var p cutoffPage
	if err := json.Unmarshal([]byte(body), &p); code != 200 || err != nil {
		t.Fatal(code, body)
	}
	if len(p.Items) != 2 || p.Items[0].Movie.ID != 2 || p.Items[1].Movie.ID != 3 || p.NextCursor != "3" {
		t.Fatalf("the missing movie is left out, the rest by id: %s", body)
	}
	if u := p.Items[0].Upgrade; u == nil || u.CurrentQuality != "webdl-720p" || u.CutoffQuality != "webdl-1080p" || p.Items[0].Reason != ReasonCutoffUnmet {
		t.Fatalf("%s", body)
	}
	if p.Items[0].Search != nil || p.Items[1].Search == nil || p.Items[1].Search.LastResult.Releases != 12 {
		t.Fatalf("only the searched movie carries its search: %s", body)
	}
	if counting.states != 1 {
		t.Fatalf("one read of the search states per page: %d", counting.states)
	}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff?cursor=3", "")
	if p = (cutoffPage{}); json.Unmarshal([]byte(body), &p) != nil || len(p.Items) != 1 || p.Items[0].Movie.ID != 4 || p.NextCursor != "" {
		t.Fatalf("last page: %s", body)
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff?cursor=x", ""); code != 400 {
		t.Fatalf("bad cursor: %d", code)
	}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/wanted/missing", "")
	if p = (cutoffPage{}); json.Unmarshal([]byte(body), &p) != nil || len(p.Items) != 1 || p.Items[0].Movie.ID != film.ID || p.Items[0].Upgrade != nil {
		t.Fatalf("missing: %s", body)
	}
}

type failingStates struct{ Searches }

func (failingStates) States(context.Context, domain.MediaKind) (map[int64]domain.SearchState, error) {
	return nil, context.Canceled
}

func TestWantedPageWithoutStatesOrWhenTheyFail(t *testing.T) {
	p := WantedPage[int64]{Kind: domain.KindMovie, Page: func(Reason, int64, int) ([]int64, int64) { return []int64{1}, 0 },
		Fill: func(*int64, map[int64]domain.SearchState) {}}
	srv := testkit.Serve(t, func(m testkit.Mux) { m.Handle("GET /a", p.Handler(ReasonMissing)) })
	if code, body := testkit.Do(t, srv, "GET", "/a", ""); code != 200 || body != `{"items":[1]}`+"\n" {
		t.Fatalf("no store, no states: %d %q", code, body)
	}
	p.States = failingStates{}
	srv = testkit.Serve(t, func(m testkit.Mux) { m.Handle("GET /a", p.Handler(ReasonMissing)) })
	if code, _ := testkit.Do(t, srv, "GET", "/a", ""); code != 500 {
		t.Fatalf("a failed read: %d", code)
	}
}

func TestStateOfOnlyForItemsEverSearched(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	states := map[int64]domain.SearchState{1: {Misses: 2}, 2: {LastSearched: &at}}
	if StateOf(states, 1) != nil || StateOf(states, 3) != nil {
		t.Fatal("a state with no search, or none, is nil")
	}
	if st := StateOf(states, 2); st == nil || !st.LastSearched.Equal(at) {
		t.Fatalf("%+v", st)
	}
}
