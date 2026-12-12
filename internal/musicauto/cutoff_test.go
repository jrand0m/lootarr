// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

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

func TestUpgradesOffAlbumIsNeverBelowCutoff(t *testing.T) {
	testkit.Profiles(t, testkit.Profile("keep", domain.KindMusic, "flac", false, "mp3-320", "flac"))
	ar := domain.Artist{Monitored: true, ProfileKey: "keep"}
	al := domain.Album{Monitored: true, TrackCount: 2, ReleaseDate: date(2020)}
	low := []domain.LibraryFile{{Quality: "mp3-320"}, {Quality: "mp3-320"}}
	if r := WantedReason(ar, al, low, now); r != automation.ReasonNotWanted {
		t.Fatalf("upgrades off: %q", r)
	}
	if r := WantedReason(ar, al, low[:1], now); r != automation.ReasonMissing {
		t.Fatalf("a missing track with low files is missing only: %q", r)
	}
}

type countingStates struct {
	automation.SearchStates
	reads int
}

func (c *countingStates) States(ctx context.Context, k domain.MediaKind) (map[int64]domain.SearchState, error) {
	c.reads++
	return c.SearchStates.States(ctx, k)
}

func TestCutoffAlbumsListsAlbumsBelowTheirCutoff(t *testing.T) {
	f := newFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	first := albums[0]
	tracks, _ := f.mus.Tracks(ctx, first.ID)
	for i, tr := range tracks {
		file, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: tr.Ref(), Path: "/m/" + string(rune('a'+i)) + ".mp3", Quality: "mp3-320", AddedAt: now})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.mus.SetTrackFile(ctx, tr.ID, file.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	if m, c := f.svc.Index().Count(automation.ReasonMissing), f.svc.Index().Count(automation.ReasonCutoffUnmet); m != 1 || c != 1 {
		t.Fatalf("missing %d cutoff %d", m, c)
	}
	when := now.Add(-time.Hour)
	_ = f.st.Searches().SaveState(ctx, domain.SearchState{Item: first.Ref(), LastSearched: &when})
	counting := &countingStates{SearchStates: f.st.Searches()}
	f.svc.d.Searches = counting
	srv := testkit.Serve(t, func(m testkit.Mux) { f.svc.Mount(m) })

	code, body := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff/albums", "")
	var p struct {
		Items []Entry `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &p); code != 200 || err != nil || len(p.Items) != 1 {
		t.Fatal(code, body)
	}
	got := p.Items[0]
	if got.Album.ID != first.ID || got.Files != 2 || got.Upgrade == nil || got.Upgrade.CurrentQuality != "mp3-320" || got.Upgrade.CutoffQuality != "flac" ||
		got.Search == nil || !got.Search.LastSearched.Equal(when) || counting.reads != 1 {
		t.Fatalf("%s (%d reads)", body, counting.reads)
	}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/wanted/missing/albums", "")
	if strings.Contains(body, `"upgrade"`) || strings.Contains(body, `"search"`) || !strings.Contains(body, "Second Album") {
		t.Fatalf("the missing album carries neither: %s", body)
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/wanted/cutoff/albums?limit=500", ""); code != 400 {
		t.Fatalf("bad limit: %d", code)
	}
}
