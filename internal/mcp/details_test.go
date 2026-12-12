// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/tv"
)

func details(t *testing.T, h *harness, args map[string]any) MediaDetails {
	t.Helper()
	out := h.ok(t, "get_media_details", args)
	var d MediaDetails
	if err := decodeInto(out.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDetailsOfAMovie(t *testing.T) {
	h := newHarness(t)
	h.mv.recs[0].RuntimeMin, h.mv.recs[0].Rating, h.mv.recs[0].Votes, h.mv.recs[0].PosterURL = 155, 7.84, 900, "https://img.example/a.jpg"
	h.mv.recs[0].Directors = []string{"Ann Lee"}
	d := details(t, h, map[string]any{"kind": "movie", "tmdbId": 10})
	if d.Title != "Alpha" || d.Year != 2020 || d.RuntimeMin != 155 || !d.InLibrary || d.LibraryID != 1 ||
		d.PosterURL != "https://img.example/a.jpg" || d.Link != "https://www.imdb.com/title/tt1/" || len(d.Directors) != 1 || d.Directors[0] != "Ann Lee" {
		t.Fatalf("%+v", d)
	}
	if len(d.Ratings) != 1 || d.Ratings[0] != (Rating{Source: "TMDB", Value: 7.8, Scale: 10, Votes: 900}) {
		t.Errorf("ratings %+v", d.Ratings)
	}
	if !h.c.has("movies.lookup tmdb:10") {
		t.Error(h.c.list)
	}
	details(t, h, map[string]any{"kind": "movie", "imdbId": "tt1"})
	if !h.c.has("movies.lookup imdb:tt1") {
		t.Error(h.c.list)
	}
	h.mv.recs = nil
	h.fails(t, "get_media_details", map[string]any{"kind": "movie", "tmdbId": 10}, "no movie")
	h.fails(t, "get_media_details", map[string]any{"kind": "movie"}, "tmdbId")
}

func TestDetailsOfASeriesWithSeasons(t *testing.T) {
	h := newHarness(t)
	premiere := time.Date(2019, 4, 2, 0, 0, 0, 0, time.UTC)
	h.tvs.summary = tv.LookupItem{SeriesRecord: plugin.SeriesRecord{IDs: map[string]string{"tmdb": "77"}, Title: "Show", Year: 2019,
		Status: "ended", Network: "Net", Rating: 8.06, Votes: 0, Creators: []string{"Bo Day"}, Seasons: []plugin.SeasonRecord{
			{Number: 0, Name: "Specials", EpisodeCount: 1}, {Number: 1, Name: "Season 1", EpisodeCount: 8, AirDate: &premiere, Rating: 8.5,
				PosterURL: "https://img.example/s1.jpg"}}}}
	d := details(t, h, map[string]any{"kind": "tv", "tvdbId": 7})
	if d.Title != "Show" || d.InLibrary || d.Status != "ended" || d.Network != "Net" || len(d.Ratings) != 0 ||
		d.Link != "https://www.themoviedb.org/tv/77" || len(d.Seasons) != 2 || len(d.Creators) != 1 || d.Creators[0] != "Bo Day" {
		t.Fatalf("%+v", d)
	}
	if s := d.Seasons[1]; s.Number != 1 || s.EpisodeCount != 8 || !s.AirDate.Equal(premiere) || s.Rating != 8.5 || s.PosterURL == "" {
		t.Errorf("%+v", s)
	}
	if !h.c.has("tv.summary 7") {
		t.Error(h.c.list)
	}
	h.tvs.summary.LibraryID, h.tvs.summary.Votes = 1, 4
	if d := details(t, h, map[string]any{"kind": "tv", "tmdbId": 77}); !d.InLibrary || d.Ratings[0].Value != 8.1 {
		t.Errorf("%+v", d)
	}
	h.fails(t, "get_media_details", map[string]any{"kind": "tv"}, "tmdbId")
}

func TestDetailsOfOneSeason(t *testing.T) {
	h := newHarness(t)
	day := func(d int) *time.Time { t := time.Date(2020, 1, d, 0, 0, 0, 0, time.UTC); return &t }
	h.tvs.season = plugin.SeasonRecord{Number: 2, Name: "Season 2", Overview: "o", EpisodeCount: 3, Rating: 7.25, AirDate: day(5),
		Episodes: []plugin.EpisodeRecord{{Season: 2, Number: 1, Title: "One", AirAt: day(5)}, {Season: 2, Number: 2, Title: "Two", AirAt: day(12)},
			{Season: 2, Number: 3, Title: "Three"}}}
	d := details(t, h, map[string]any{"kind": "tv", "tmdbId": 77, "season": 2})
	s := d.Season
	if s == nil || s.Number != 2 || s.Name != "Season 2" || s.Overview != "o" || s.EpisodeCount != 3 || s.Rating != 7.3 ||
		!s.AirFrom.Equal(*day(5)) || !s.AirTo.Equal(*day(12)) || len(s.Episodes) != 3 || s.Episodes[2].Title != "Three" || s.Episodes[2].AirDate != nil {
		t.Fatalf("%+v", s)
	}
	if !h.c.has("tv.season 77 2") || h.c.has("tv.summary 77") {
		t.Error(h.c.list)
	}
}

func TestDetailsOfAnArtistWithAlbumsStudioFirst(t *testing.T) {
	h := newHarness(t)
	y := func(n int) *time.Time { t := time.Date(n, 1, 1, 0, 0, 0, 0, time.UTC); return &t }
	h.mu.disco = plugin.ArtistRecord{MBID: "artist-1", Name: "Band", Type: "Group", Country: "GB", BeginYear: 1990, Albums: []plugin.AlbumRecord{
		{MBID: "single", Title: "Hit", PrimaryType: "Single", FirstRelease: y(2015)},
		{MBID: "old", Title: "Old", PrimaryType: "Album", FirstRelease: y(1995)},
		{MBID: "live", Title: "Live", PrimaryType: "Album", SecondaryTypes: []string{"Live"}, FirstRelease: y(2020)},
		{MBID: "ep", Title: "EP", PrimaryType: "EP", FirstRelease: y(2001)},
		{MBID: "new", Title: "New", PrimaryType: "Album", FirstRelease: y(2010)},
		{MBID: "undated", Title: "Someday", PrimaryType: "Album"}}}
	d := details(t, h, map[string]any{"kind": "music", "artistMbid": "artist-1"})
	var order []string
	for _, a := range d.Albums {
		order = append(order, a.MBID)
	}
	if strings.Join(order, ",") != "new,old,undated,ep,single,live" {
		t.Errorf("order %v", order)
	}
	if d.Title != "Band" || !d.InLibrary || d.LibraryID != 1 || d.ArtistType != "Group" || d.Country != "GB" || d.BeginYear != 1990 ||
		d.PosterURL != music.CoverURL("new") || d.Link != "https://musicbrainz.org/artist/artist-1" || d.Albums[0].Year != 2010 ||
		d.Albums[0].Type != "Album" || d.Albums[5].Type != "Album · Live" {
		t.Fatalf("%+v", d)
	}
	h.mu.disco = plugin.ArtistRecord{MBID: "x", Name: "Solo", Albums: []plugin.AlbumRecord{{MBID: "s", PrimaryType: "Single"}}}
	if d := details(t, h, map[string]any{"kind": "music", "artistMbid": "x"}); d.PosterURL != "" || d.InLibrary {
		t.Errorf("no studio album, no picture: %+v", d)
	}
	h.fails(t, "get_media_details", map[string]any{"kind": "music"}, "artistMbid")
}

func TestDetailsOfAnAlbum(t *testing.T) {
	h := newHarness(t)
	h.mu.album = music.AlbumInfo{AlbumRecord: plugin.AlbumRecord{MBID: "album-1", Title: "Record", PrimaryType: "Album",
		FirstRelease: &day, Genres: []string{"rock", "art rock"}, Rating: 4.25, Votes: 12}, TrackCount: 11}
	d := details(t, h, map[string]any{"kind": "music", "artistMbid": "artist-1", "albumMbid": "album-1"})
	a := d.Album
	if a == nil || a.Title != "Record" || a.Year != day.Year() || a.TrackCount != 11 || strings.Join(a.Genres, ",") != "rock,art rock" ||
		a.CoverURL != music.CoverURL("album-1") || a.Link != "https://musicbrainz.org/release-group/album-1" ||
		len(a.Ratings) != 1 || a.Ratings[0] != (Rating{Source: "MusicBrainz", Value: 4.3, Scale: 5, Votes: 12}) {
		t.Fatalf("%+v", a)
	}
	if !h.c.has("music.album artist-1 album-1") {
		t.Error(h.c.list)
	}
}

func TestDetailsRefuseOtherKindsAndDisabledOnes(t *testing.T) {
	h := newHarness(t)
	h.fails(t, "get_media_details", map[string]any{"kind": "book"}, "kind")
	h.modes[domain.KindMovie] = domain.ModeDisabled
	h.fails(t, "get_media_details", map[string]any{"kind": "movie", "tmdbId": 10}, "disabled")
}

func TestVerifyLinks(t *testing.T) {
	for _, c := range []struct {
		kind, level string
		ids         map[string]string
		want        string
	}{
		{"movie", "", map[string]string{"tmdb": "10", "imdb": "tt1"}, "https://www.imdb.com/title/tt1/"},
		{"movie", "", map[string]string{"tmdb": "10"}, "https://www.themoviedb.org/movie/10"},
		{"tv", "", map[string]string{"tmdb": "7", "tvdb": "3"}, "https://www.themoviedb.org/tv/7"},
		{"tv", "", map[string]string{"tvdb": "3"}, ""},
		{"music", "artist", map[string]string{"mbid": "a b"}, "https://musicbrainz.org/artist/a%20b"},
		{"music", "album", map[string]string{"mbid": "g"}, "https://musicbrainz.org/release-group/g"},
		{"music", "track", map[string]string{"mbid": "g"}, "https://musicbrainz.org/release-group/g"},
		{"movie", "", map[string]string{"imdb": "../x"}, "https://www.imdb.com/title/..%2Fx/"},
		{"book", "", map[string]string{"tmdb": "1"}, ""},
	} {
		if got := verifyLink(domain.MediaKind(c.kind), c.level, c.ids); got != c.want {
			t.Errorf("%s %s %v: %q, want %q", c.kind, c.level, c.ids, got, c.want)
		}
	}
}

func TestFindMediaCarriesTheVerifyLink(t *testing.T) {
	h := newHarness(t)
	out := h.ok(t, "find_media", map[string]any{"query": "alpha", "kind": "movie"})
	var f FindOut
	if err := decodeInto(out.Data, &f); err != nil || f.Candidates[0].Link != "https://www.imdb.com/title/tt1/" {
		t.Fatalf("%+v %v", f, err)
	}
}

func decodeInto(data map[string]any, out any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func TestDetailsAtTheirEdges(t *testing.T) {
	h := newHarness(t)
	h.mv.recs = h.mv.recs[1:] // Gamma: not in the library
	h.mv.recs[0].Votes, h.mv.recs[0].Rating = 1, 5
	d := details(t, h, map[string]any{"kind": "movie", "tmdbId": 1})
	if d.InLibrary || d.LibraryID != 0 || len(d.Ratings) != 1 || d.Ratings[0].Votes != 1 || !h.c.has("movies.lookup tmdb:1") {
		t.Fatalf("%+v %v", d, h.c.list)
	}
	details(t, h, map[string]any{"kind": "tv", "tmdbId": 1})
	details(t, h, map[string]any{"kind": "tv", "tvdbId": 1})
	details(t, h, map[string]any{"kind": "tv", "imdbId": "tt1"})
	if !h.c.has("tv.summary 1") || !h.c.has("tv.summary tt1") || len(h.c.list) < 4 {
		t.Fatal(h.c.list)
	}
	h.mu.disco = plugin.ArtistRecord{MBID: "x", Name: "Solo"}
	if d := details(t, h, map[string]any{"kind": "music", "artistMbid": "x"}); d.PosterURL != "" || len(d.Albums) != 0 {
		t.Errorf("no albums: %+v", d)
	}
	h.mu.disco.Albums = []plugin.AlbumRecord{{MBID: "only", PrimaryType: "Album"}}
	if d := details(t, h, map[string]any{"kind": "music", "artistMbid": "x"}); d.PosterURL != music.CoverURL("only") {
		t.Errorf("one studio album: %+v", d)
	}
	for votes, want := range map[int]int{0: 0, 1: 1} {
		h.mu.album = music.AlbumInfo{AlbumRecord: plugin.AlbumRecord{MBID: "g", Rating: 3, Votes: votes}}
		if d := details(t, h, map[string]any{"kind": "music", "artistMbid": "x", "albumMbid": "g"}); len(d.Album.Ratings) != want {
			t.Errorf("%d votes: %+v", votes, d.Album.Ratings)
		}
	}
}

func TestOtherTypesComeBeforeLiveAlbums(t *testing.T) {
	y := func(n int) *time.Time { t := time.Date(n, 1, 1, 0, 0, 0, 0, time.UTC); return &t }
	got := albumOrder([]plugin.AlbumRecord{{MBID: "live", PrimaryType: "Album", SecondaryTypes: []string{"Live"}, FirstRelease: y(2020)},
		{MBID: "radio", PrimaryType: "Broadcast", FirstRelease: y(2001)}})
	if got[0].MBID != "radio" {
		t.Fatalf("%+v", got)
	}
}
