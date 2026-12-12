// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// wantedApp is an app over a fresh store; once it runs, the profiles "hd" (upgrades on)
// and "keep" (upgrades off) both stop at 1080p, for movies, TV and music.
func wantedApp(t *testing.T) (*App, *store.Store) {
	t.Helper()
	st := testkit.Store(t)
	bus := events.New()
	t.Cleanup(bus.Close)
	cfg := testConfig(t.TempDir())
	a, err := New(context.Background(), Deps{Config: func() *config.Config { return cfg }, Store: st, Bus: bus, Health: health.New(bus, nil, nil),
		Jobs: scheduler.New(scheduler.Options{}), HTTP: httpFor{}, Plugins: registry(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	hd := testkit.Profile("hd", domain.KindMovie, "webdl-1080p", true, "webdl-720p", "webdl-1080p")
	keep := testkit.Profile("keep", domain.KindMovie, "webdl-1080p", false, "webdl-720p", "webdl-1080p")
	hd.Kinds = append(hd.Kinds, domain.KindTV)
	keep.Kinds = append(keep.Kinds, domain.KindTV)
	testkit.Profiles(t, hd, keep, testkit.Profile("hdmusic", domain.KindMusic, "flac", true, "mp3-320", "flac"),
		testkit.Profile("keepmusic", domain.KindMusic, "flac", false, "mp3-320", "flac"))
	return a, st
}

func fileOf(t *testing.T, st *store.Store, item domain.ItemRef, quality string) int64 {
	t.Helper()
	f, err := st.Library().SaveFile(context.Background(), domain.LibraryFile{Item: item, Path: "/x/" + string(item.Kind) + "-" + quality + "-" + time.Now().Format("150405.000000000"),
		Quality: quality, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	return f.ID
}

func seedMovies(t *testing.T, st *store.Store) []int64 {
	ctx := context.Background()
	released := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	var ids []int64
	for i, c := range []struct{ profile, quality string }{{"hd", "webdl-720p"}, {"hd", "webdl-1080p"}, {"keep", "webdl-720p"}} {
		m, _, err := st.Movies().Add(ctx, domain.Movie{TMDBID: int64(100 + i), Title: "Movie " + c.profile, Monitored: true, MinAvailability: domain.AvailReleased,
			Digital: &released, ProfileKey: c.profile, RootFolder: "/m", Path: "/m/" + c.profile + c.quality})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Movies().SetFile(ctx, m.ID, fileOf(t, st, m.Ref(), c.quality)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	return ids
}

func seedEpisodes(t *testing.T, st *store.Store) []int64 {
	ctx := context.Background()
	aired := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	var ids []int64
	for i, profile := range []string{"hd", "keep"} {
		s, _, err := st.TV().AddSeries(ctx, domain.Series{TMDBID: int64(200 + i), Title: "Show " + profile, Monitored: true, ProfileKey: profile, Path: "/tv/" + profile,
			Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll},
			[]domain.Season{{Number: 1, Monitored: true}}, []domain.Episode{{Season: 1, Number: 1, AirAt: &aired, Monitored: true, InMetadata: true}})
		if err != nil {
			t.Fatal(err)
		}
		eps, _ := st.TV().Episodes(ctx, s.ID)
		if err := st.TV().SetFile(ctx, []int64{eps[0].ID}, fileOf(t, st, eps[0].Ref(), "webdl-720p")); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, eps[0].ID)
	}
	return ids
}

func seedAlbums(t *testing.T, st *store.Store) []int64 {
	ctx := context.Background()
	out := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	var ids []int64
	for _, profile := range []string{"hdmusic", "keepmusic"} {
		ar, _, err := st.Music().AddArtist(ctx, domain.Artist{MBID: "a" + profile, Name: "Artist " + profile, Monitored: true, ProfileKey: profile, Path: "/music/" + profile,
			MonitorNew: "all"},
			[]domain.Album{{MBID: "g" + profile, Title: "Album", ReleaseDate: &out, Monitored: true}})
		if err != nil {
			t.Fatal(err)
		}
		albums, _ := st.Music().Albums(ctx, ar.ID)
		al := albums[0]
		al.TrackCount = 1
		if err := st.Music().SetEdition(ctx, al, []domain.Track{{Medium: 1, Number: 1, Title: "One"}}); err != nil {
			t.Fatal(err)
		}
		tracks, _ := st.Music().Tracks(ctx, al.ID)
		if err := st.Music().SetTrackFile(ctx, tracks[0].ID, fileOf(t, st, domain.ItemRef{Kind: domain.KindMusic, ID: tracks[0].ID}, "mp3-320")); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, al.ID)
	}
	return ids
}

// idsOf reads the ids at path inside each item of a page.
func idsOf(t *testing.T, body []byte, key string) []int64 {
	t.Helper()
	var p struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	out := []int64{}
	for _, it := range p.Items {
		var ref struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(it[key], &ref)
		out = append(out, ref.ID)
	}
	return out
}

func TestCutoffScreensAndTheAssistantListTheSameItems(t *testing.T) {
	a, st := wantedApp(t)
	ctx := context.Background()
	movies, episodes, albums := seedMovies(t, st), seedEpisodes(t, st), seedAlbums(t, st)
	for _, rebuild := range []func(context.Context) error{a.Automation.Rebuild, a.TVAuto.Rebuild, a.MusicAuto.Rebuild} {
		if err := rebuild(ctx); err != nil {
			t.Fatal(err)
		}
	}
	srv := testkit.Serve(t, func(m testkit.Mux) {
		for _, mount := range a.Mounts() {
			mount(m)
		}
	})
	for _, c := range []struct {
		path, kind, key string
		want            int64
	}{
		{"/api/v1/wanted/cutoff", "movie", "movie", movies[0]},
		{"/api/v1/wanted/cutoff/episodes", "tv", "episode", episodes[0]},
		{"/api/v1/wanted/cutoff/albums", "music", "album", albums[0]},
	} {
		code, body := testkit.Do(t, srv, "GET", c.path, "")
		screen := idsOf(t, []byte(body), c.key)
		res, err := a.MCP.Invoke(ctx, "test", "list_wanted", json.RawMessage(`{"kind":"`+c.kind+`","reason":"cutoff_unmet"}`))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(res.Data)
		assistant := idsOf(t, data, c.key)
		if code != 200 || !slices.Equal(screen, []int64{c.want}) || !slices.Equal(screen, assistant) {
			t.Errorf("%s: screen %v assistant %v (%d %s)", c.kind, screen, assistant, code, body)
		}
	}
	code, body := testkit.Do(t, srv, "GET", "/api/v1/wanted/summary", "")
	if code != 200 || !strings.Contains(body, `{"kind":"movie","mode":"active","missing":0,"cutoffUnmet":1}`) {
		t.Fatal(code, body)
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/calendar?from=2019-12-31&to=2020-01-02", ""); code != 200 ||
		!strings.Contains(body, `"id":"movie-`) || !strings.Contains(body, `"status":"has_file"`) {
		t.Fatal(code, body)
	}
}
