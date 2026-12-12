// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/jrand0m/lootarr/internal/chat/marks"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func joined(m abi.ChatMessage) string { return strings.Join(texts(m), "\n") }

// pageButton finds the page button labelled label.
func pageButton(t *testing.T, m abi.ChatMessage, label string) string {
	t.Helper()
	for _, row := range m.Buttons {
		for _, b := range row {
			if b.Label == label && b.URL != "" && b.Data == "" {
				return b.URL
			}
		}
	}
	t.Fatalf("no page button %q in %v", label, m.Buttons)
	return ""
}

func series() *fakeTools {
	var seasons []map[string]any
	for n := 0; n <= 7; n++ {
		seasons = append(seasons, map[string]any{"number": n, "episodeCount": 10, "airDate": fmt.Sprintf("%d-01-05T00:00:00Z", 2010+n)})
	}
	return &fakeTools{results: map[string]any{
		"find_media": map[string]any{"candidates": []map[string]any{{"kind": "tv", "title": "Show <b>", "year": 2010,
			"ids": map[string]string{"tmdb": "77", "imdb": "tt7"}, "posterUrl": "https://img.example/show.jpg", "link": "https://www.imdb.com/title/tt7/"}}},
		"get_media_details": map[string]any{"title": "Show <b>", "year": 2010, "status": "ended", "network": "Net",
			"ratings": []map[string]any{{"source": "TMDB", "value": 8.1, "scale": 10, "votes": 12345}}, "posterUrl": "https://img.example/show.jpg",
			"link": "https://www.imdb.com/title/tt7/", "genres": []string{"Drama"}, "overview": "About a show.", "seasons": seasons},
		"list_profiles": map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}}},
		"request_show":  map[string]any{"title": "Show", "created": true},
	}}
}

func TestTheListLinksEachResultToItsPage(t *testing.T) {
	tools := series()
	c, _, _ := newConv(t, tools, 1)
	results := only(t)(c.handle(context.Background(), msgFrom(1, "/tv show")))
	line := results.msg.Lines[1]
	if len(line) != 4 || line[1].Text != "Show <b> (2010)" || line[3].Style != abi.StyleLink || line[3].Text != "IMDb" ||
		line[3].URL != "https://www.imdb.com/title/tt7/" || results.msg.Photo != nil {
		t.Fatalf("%+v", line)
	}
	if got := resultLine(3, candidate{Kind: "music", Title: "Band"}, marks.Emoji); len(got) != 2 || got[0].Text != "3. 🎵 " {
		t.Fatalf("no link without a page: %+v", got)
	}
}

func TestASeriesShowsItsPosterFactsAndPagedSeasons(t *testing.T) {
	ctx := context.Background()
	tools := series()
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/tv show", "1")
	want := "📺 Show <b>\n2010 · Series · 8 seasons · 80 episodes\n⭐ 8.1/10 TMDB (12,345 votes)\nDrama\nended · Net\nAbout a show."
	if got := joined(item.msg); got != want || item.editID != 77 {
		t.Fatal(got)
	}
	if p := item.msg.Photo; p == nil || p.Source != "https://img.example/show.jpg" || p.Keep {
		t.Fatalf("a list becomes a picture: %+v", p)
	}
	if l := strings.Join(labels(item.msg), "|"); l != "Specials · 10 episodes · 2010|Season 1 · 10 episodes · 2011|Season 2 · 10 episodes · 2012|"+
		"Season 3 · 10 episodes · 2013|Season 4 · 10 episodes · 2014|Season 5 · 10 episodes · 2015|Next »|⬇️ Download all|↗|‹ Back" {
		t.Fatal(l)
	}
	if u := pageButton(t, item.msg, "↗"); u != "https://www.imdb.com/title/tt7/" {
		t.Fatal(u)
	}
	if a := tools.args["get_media_details"][0]; a["kind"] != "tv" || a["tmdbId"] != 77.0 {
		t.Fatal(a)
	}
	next := only(t)(c.handle(ctx, press(t, item.msg, "Next »", 1)))
	if l := strings.Join(labels(next.msg), "|"); l != "Season 6 · 10 episodes · 2016|Season 7 · 10 episodes · 2017|« Previous|⬇️ Download all|↗|‹ Back" {
		t.Fatal(l)
	}
	if p := next.msg.Photo; p == nil || !p.Keep {
		t.Fatalf("paging keeps the picture: %+v", p)
	}
	all := only(t)(c.handle(ctx, press(t, next.msg, "⬇️ Download all", 1)))
	if texts(all.msg)[0] != "✅ Added Show <b> (2010)" {
		t.Fatal(texts(all.msg))
	}
	if a := tools.args["request_show"][0]; len(a) != 1 || a["tmdbId"] != 77.0 {
		t.Fatalf("a new series is wanted whole by the request's default: %v", a)
	}
	list := only(t)(c.handle(ctx, press(t, next.msg, "‹ Back", 1)))
	if texts(list.msg)[0] != "🔍 show · 1 found" || list.msg.Photo != nil || len(tools.args["find_media"]) != 1 {
		t.Fatal(texts(list.msg))
	}
}

func seasonTools() *fakeTools {
	tools := series()
	var eps []map[string]any
	for n := 1; n <= 22; n++ {
		eps = append(eps, map[string]any{"number": n, "title": fmt.Sprintf("Ep %d", n)})
	}
	tools.results["season"] = map[string]any{"season": map[string]any{"number": 2, "episodeCount": 22, "rating": 7.4,
		"airFrom": "2012-01-05T00:00:00Z", "airTo": "2012-06-01T00:00:00Z", "overview": "Second.", "episodes": eps}}
	return tools
}

// seasonFake answers get_media_details with the season when one is asked.
type seasonFake struct{ *fakeTools }

func (f seasonFake) Call(ctx context.Context, client, tool string, args, out any) error {
	if a, ok := args.(map[string]any); ok && tool == "get_media_details" && a["season"] != nil {
		f.args[tool] = append(f.args[tool], a)
		return decode(f.results["season"], out)
	}
	return f.fakeTools.Call(ctx, client, tool, args, out)
}

func openSeason(t *testing.T) (*conv, *fakeTools, reply) {
	t.Helper()
	tools := seasonTools()
	tools.args = map[string][]map[string]any{}
	c, _, _ := newConv(t, tools, 1)
	c.tools = seasonFake{tools}
	_, item := openFirst(t, c, "/tv show", "1")
	season := only(t)(c.handle(context.Background(), press(t, item.msg, "Season 2 · 10 episodes · 2012", 1)))
	return c, tools, season
}

func TestASeasonShowsWhenItAiredAndDownloadsAlone(t *testing.T) {
	c, tools, season := openSeason(t)
	want := "Show <b> (2010) — Season 2\n2012 · Season · 22 episodes\n⭐ 7.4/10 TMDB\nAired 5 Jan 2012 – 1 Jun 2012\nSecond."
	if got := joined(season.msg); got != want {
		t.Fatal(got)
	}
	if p := season.msg.Photo; p == nil || p.Source != "https://img.example/show.jpg" || !p.Keep {
		t.Fatalf("a season without its own poster keeps the series': %+v", p)
	}
	if a := tools.args["get_media_details"][1]; a["season"] != 2 {
		t.Fatal(a)
	}
	got := only(t)(c.handle(context.Background(), press(t, season.msg, "⬇️ Download season", 1)))
	if texts(got.msg)[0] != "✅ Added Show <b> (2010) · season 2" {
		t.Fatal(texts(got.msg))
	}
	if a := tools.args["request_show"][0]; fmt.Sprint(a["seasons"]) != "[2]" {
		t.Fatal(a)
	}
	back := only(t)(c.handle(context.Background(), press(t, season.msg, "‹ Back", 1)))
	if texts(back.msg)[0] != "📺 Show <b>" {
		t.Fatal(texts(back.msg))
	}
}

func TestTheEpisodePickerTogglesPagesAndDownloadsTheChosen(t *testing.T) {
	ctx := context.Background()
	c, tools, season := openSeason(t)
	picker := only(t)(c.handle(ctx, press(t, season.msg, "Episodes ›", 1)))
	if texts(picker.msg)[1] != "Choose episodes: 0 of 22 chosen." || picker.msg.Photo == nil || !picker.msg.Photo.Keep {
		t.Fatal(texts(picker.msg))
	}
	l := labels(picker.msg)
	if len(l) != 24 || l[0] != "☐ 1. Ep 1" || l[19] != "☐ 20. Ep 20" || l[20] != "All" || l[22] != "Next »" || l[23] != "Cancel" {
		t.Fatal(l)
	}
	one := only(t)(c.handle(ctx, press(t, picker.msg, "☐ 3. Ep 3", 1)))
	two := only(t)(c.handle(ctx, press(t, one.msg, "☐ 1. Ep 1", 1)))
	if texts(two.msg)[1] != "Choose episodes: 2 of 22 chosen." || labels(two.msg)[0] != "☑ 1. Ep 1" {
		t.Fatal(texts(two.msg), labels(two.msg))
	}
	off := only(t)(c.handle(ctx, press(t, two.msg, "☑ 1. Ep 1", 1)))
	page2 := only(t)(c.handle(ctx, press(t, off.msg, "Next »", 1)))
	if l := labels(page2.msg); l[0] != "☐ 21. Ep 21" || l[1] != "☐ 22. Ep 22" || l[4] != "« Previous" {
		t.Fatal(l)
	}
	more := only(t)(c.handle(ctx, press(t, page2.msg, "☐ 22. Ep 22", 1)))
	got := only(t)(c.handle(ctx, press(t, more.msg, "⬇️ Download 2", 1)))
	if texts(got.msg)[0] != "✅ Added Show <b> (2010) · 2 episodes of season 2" {
		t.Fatal(texts(got.msg))
	}
	if a := tools.args["request_show"][0]; fmt.Sprint(a["episodes"]) != "[map[episode:3 season:2] map[episode:22 season:2]]" {
		t.Fatal(a)
	}
	all := only(t)(c.handle(ctx, press(t, page2.msg, "All", 1)))
	none := only(t)(c.handle(ctx, press(t, all.msg, "None", 1)))
	if texts(all.msg)[1] != "Choose episodes: 22 of 22 chosen." || texts(none.msg)[1] != "Choose episodes: 0 of 22 chosen." {
		t.Fatal(texts(all.msg), texts(none.msg))
	}
	if strings.Contains(strings.Join(labels(none.msg), "|"), "Download") {
		t.Fatal("nothing chosen, nothing to download")
	}
	cancel := only(t)(c.handle(ctx, press(t, none.msg, "Cancel", 1)))
	if texts(cancel.msg)[0] != "Show <b> (2010) — Season 2" {
		t.Fatal(texts(cancel.msg))
	}
}

func artistTools() *fakeTools {
	return &fakeTools{results: map[string]any{
		"find_media": map[string]any{"candidates": []map[string]any{{"kind": "music", "level": "artist", "title": "Band",
			"ids": map[string]string{"mbid": "ar"}, "link": "https://musicbrainz.org/artist/ar"}}},
		"get_media_details": map[string]any{"title": "Band", "artistType": "Group", "country": "GB", "beginYear": 1990,
			"posterUrl": "https://img.example/cover.jpg", "link": "https://musicbrainz.org/artist/ar",
			"albums": []map[string]any{{"mbid": "g1", "title": "Record", "year": 2010, "type": "Album"}, {"mbid": "g2", "title": "Small", "year": 2001, "type": "EP"}},
			"album": map[string]any{"mbid": "g1", "title": "Record", "year": 2010, "type": "Album", "genres": []string{"rock", "art rock"},
				"ratings": []map[string]any{{"source": "MusicBrainz", "value": 4.3, "scale": 5, "votes": 12}}, "trackCount": 11,
				"coverUrl": "https://img.example/record.jpg", "link": "https://musicbrainz.org/release-group/g1"}},
		"list_profiles": map[string]any{"profiles": []map[string]string{{"key": "lossless", "name": "Lossless"}}},
		"request_music": map[string]any{"title": "Band", "created": true},
	}}
}

func TestAnArtistListsAlbumsAndAnAlbumDownloadsAlone(t *testing.T) {
	ctx := context.Background()
	tools := artistTools()
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/music band", "1")
	if got := joined(item.msg); !strings.HasPrefix(got, "🎵 Band\n1990 · Group · 2 albums · GB") {
		t.Fatal(got)
	}
	if l := strings.Join(labels(item.msg), "|"); l != "Record (2010)|EP · Small (2001)|⬇️ Download all|↗|‹ Back" {
		t.Fatal(l)
	}
	album := only(t)(c.handle(ctx, press(t, item.msg, "Record (2010)", 1)))
	want := "🎵 Band – Record\n2010 · Album · 11 tracks\n⭐ 4.3/5 MusicBrainz (12 votes)\nrock · art rock"
	if got := joined(album.msg); got != want {
		t.Fatal(got)
	}
	if p := album.msg.Photo; p == nil || p.Source != "https://img.example/record.jpg" || p.Keep {
		t.Fatalf("%+v", p)
	}
	if a := tools.args["get_media_details"][1]; a["artistMbid"] != "ar" || a["albumMbid"] != "g1" {
		t.Fatal(a)
	}
	if u := pageButton(t, album.msg, "↗"); u != "https://musicbrainz.org/release-group/g1" {
		t.Fatal(u)
	}
	got := only(t)(c.handle(ctx, press(t, album.msg, "⬇️ Download album", 1)))
	if texts(got.msg)[0] != "✅ Added Band · Record" {
		t.Fatal(texts(got.msg))
	}
	if a := tools.args["request_music"][0]; a["artistMbid"] != "ar" || a["albumMbid"] != "g1" {
		t.Fatal(a)
	}
	all := only(t)(c.handle(ctx, press(t, item.msg, "⬇️ Download all", 1)))
	if texts(all.msg)[0] != "✅ Added Band" || len(tools.args["request_music"][1]) != 1 {
		t.Fatal(texts(all.msg), tools.args["request_music"])
	}
}

func TestAMovieViewAndDetailsThatCannotBeRead(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{
		"find_media": map[string]any{"candidates": []map[string]any{{"kind": "movie", "title": "Dune", "year": 2021,
			"ids": map[string]string{"imdb": "tt1"}, "posterUrl": "https://img.example/dune.jpg"}}},
		"get_media_details": map[string]any{"title": "Dune", "year": 2021, "runtimeMin": 155, "genres": []string{"Sci-Fi"},
			"ratings": []map[string]any{{"source": "TMDB", "value": 7.8, "scale": 10, "votes": 900}}, "overview": strings.Repeat("o", 400)},
	}}
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/movie dune", "1")
	lines := texts(item.msg)
	if lines[0] != "🎬 Dune" || lines[1] != "2021 · Movie · 2h 35m" || lines[2] != "⭐ 7.8/10 TMDB (900 votes)" || lines[3] != "Sci-Fi" ||
		len([]rune(lines[4])) != maxOverview+1 {
		t.Fatal(lines)
	}
	if p := item.msg.Photo; p == nil || p.Source != "https://img.example/dune.jpg" {
		t.Fatalf("the result's poster stands in: %+v", p)
	}
	if l := strings.Join(labels(item.msg), "|"); l != "⬇️ Download|‹ Back" {
		t.Fatalf("no page without a link: %s", l)
	}
	if a := tools.args["get_media_details"][0]; a["imdbId"] != "tt1" {
		t.Fatal(a)
	}
	tools.errs = map[string]error{"get_media_details": errors.New("metadata provider unreachable")}
	down := only(t)(c.handle(ctx, press(t, item.msg, "‹ Back", 1)))
	again := only(t)(c.handle(ctx, press(t, down.msg, "1", 1)))
	if joined(again.msg) != "⚠️ Details are unavailable right now: metadata provider unreachable. Try again later." ||
		strings.Join(labels(again.msg), "|") != "‹ Back" || again.msg.Photo != nil {
		t.Fatal(joined(again.msg), labels(again.msg))
	}
}

func TestSeasonAndAlbumViewsWithoutDetails(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{results: map[string]any{"get_media_details": map[string]any{}}}, 1)
	pick := &candidate{Kind: "tv", Title: "S", IDs: map[string]string{"tmdb": "1"}}
	for _, m := range []func() (abi.ChatMessage, error){
		func() (abi.ChatMessage, error) {
			return c.seasonView(context.Background(), msgFrom(1, ""), action{Kind: actSeason, Pick: pick})
		},
		func() (abi.ChatMessage, error) {
			return c.albumView(context.Background(), msgFrom(1, ""), action{Kind: actAlbum, Pick: pick, Album: &albumRef{MBID: "g"}})
		},
	} {
		got, err := m()
		if err != nil || !strings.Contains(joined(got), "the provider did not describe it") {
			t.Errorf("%q %v", joined(got), err)
		}
	}
}

func TestBrowseHelpers(t *testing.T) {
	if got := thousands(1234567); got != "1,234,567" {
		t.Error(got)
	}
	if got := thousands(999); got != "999" {
		t.Error(got)
	}
	for in, want := range map[int]string{45: "45m", 60: "1h 00m", 155: "2h 35m", 0: "", -3: ""} {
		if got := durationOf(in); got != want {
			t.Errorf("%d: %q", in, got)
		}
	}
	if count(0, "x") != "" || count(1, "album") != "1 album" || count(3, "album") != "3 albums" {
		t.Error("count")
	}
	if yearOf(0) != "" || yearOf(1) != "1" || durationOf(1) != "1m" {
		t.Error("years")
	}
	jan := time.Date(2012, 1, 5, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2011, 12, 1, 0, 0, 0, 0, time.UTC)
	if seasonYear(&seasonDetails{}) != 0 || seasonYear(&seasonDetails{seasonInfo: seasonInfo{AirDate: &jan}}) != 2012 ||
		seasonYear(&seasonDetails{seasonInfo: seasonInfo{AirDate: &jan}, AirFrom: &dec}) != 2011 {
		t.Error("a season's year is when it started airing")
	}
	if episodeTotal(nil) != 0 || episodeTotal([]seasonInfo{{EpisodeCount: 2}, {EpisodeCount: 3}}) != 5 {
		t.Error("episodes")
	}
	if seasonRating(0, marks.Emoji) != "" || seasonRating(7.25, marks.Emoji) != "⭐ 7.25/10 TMDB" || seasonRating(1, marks.Emoji) != "⭐ 1/10 TMDB" {
		t.Error(seasonRating(7.25, marks.Emoji))
	}
	if titled("X", 1) != "X (1)" || titled("X", 0) != "X" {
		t.Error("titles")
	}
	if got := ratingText([]rating{{Source: "S", Value: 3, Scale: 5, Votes: 1}}, marks.Text); got != "★ 3/5 S (1 votes)" {
		t.Error(got)
	}
	if long("a\nb").Text != "a b" || link("a\nb", "https://x.org/").Text != "a b" {
		t.Error("newlines in overviews and links")
	}
	if albumLabel(albumRef{Title: "T"}) != "T" || albumLabel(albumRef{Title: "T", Type: "Single", Year: 2}) != "Single · T (2)" {
		t.Error("album labels")
	}
	d := func(day int) *time.Time { t := time.Date(2020, 1, day, 0, 0, 0, 0, time.UTC); return &t }
	for _, c := range []struct {
		s    seasonDetails
		want string
	}{
		{seasonDetails{AirFrom: d(1), AirTo: d(9)}, "Aired 1 Jan 2020 – 9 Jan 2020"},
		{seasonDetails{AirFrom: d(1), AirTo: d(1)}, "Aired 1 Jan 2020"},
		{seasonDetails{seasonInfo: seasonInfo{AirDate: d(4)}}, "Premiere 4 Jan 2020"},
		{seasonDetails{}, "Not aired yet"},
	} {
		if got := aired(&c.s); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	for link, want := range map[string]string{"https://www.imdb.com/title/x/": "IMDb", "https://www.themoviedb.org/tv/1": "TMDB",
		"https://musicbrainz.org/artist/a": "MusicBrainz", "https://example.org/": "", "http://www.imdb.com/": "", "": ""} {
		if got := siteOf(link); got != want {
			t.Errorf("%s: %q", link, got)
		}
	}
	for _, c := range []struct {
		r    candidate
		want string
	}{
		{candidate{Kind: "movie", IDs: map[string]string{"tmdb": "5", "imdb": "tt"}}, "map[kind:movie tmdbId:5]"},
		{candidate{Kind: "tv", IDs: map[string]string{"tvdb": "6"}}, "map[kind:tv tvdbId:6]"},
		{candidate{Kind: "tv", IDs: map[string]string{"tmdb": "x", "imdb": "tt"}}, "map[imdbId:tt kind:tv]"},
		{candidate{Kind: "music", IDs: map[string]string{"mbid": "g", "artistMbid": "a"}}, "map[artistMbid:a kind:music]"},
		{candidate{Kind: "music", IDs: map[string]string{"mbid": "a"}}, "map[artistMbid:a kind:music]"},
		{candidate{Kind: "movie", IDs: map[string]string{"tmdb": "0", "imdb": "tt"}}, "map[imdbId:tt kind:movie]"},
		{candidate{Kind: "movie", IDs: map[string]string{"tmdb": "1"}}, "map[kind:movie tmdbId:1]"},
	} {
		if got := fmt.Sprint(detailArgs(c.r)); got != c.want {
			t.Errorf("%+v: %s", c.r, got)
		}
	}
	if librarySeasons(details{Seasons: []seasonInfo{{Number: 1}}}) != nil {
		t.Error("a new series is wanted by the request's default")
	}
	one := map[string]any{}
	download{What: getAll, Seasons: []int{4}}.apply(one)
	if fmt.Sprint(one["seasons"]) != "[4]" {
		t.Errorf("one library season: %v", one)
	}
}

func TestBackGoesOneLevelUp(t *testing.T) {
	pick := &candidate{Title: "S"}
	a := action{Kind: actEpisodes, Pick: pick, Page: 1, Sub: 2, Season: 3, Chosen: []int{1}, Eps: []episodeRef{{Number: 1}}, EpPage: 1,
		Get: &download{What: getAll}, Profile: "hd", ProfileName: "HD"}
	season := a.back()
	if season.Kind != actSeason || season.Chosen == nil || season.Get != nil || season.Profile != "" || season.ProfileName != "" {
		t.Fatalf("%+v", season)
	}
	item := season.back()
	if item.Kind != actItem || item.Sub != 2 || item.Chosen != nil || item.Eps != nil || item.EpPage != 0 || item.Pick == nil {
		t.Fatalf("%+v", item)
	}
	album := action{Kind: actAlbum, Pick: pick, Album: &albumRef{}}
	if b := album.back(); b.Kind != actItem || b.Album != nil {
		t.Fatalf("%+v", b)
	}
	list := item.back()
	if list.Kind != actPage || list.Pick != nil || list.Page != 1 {
		t.Fatalf("%+v", list)
	}
	if b := (action{Kind: actProfile, Pick: pick}).back(); b.Kind != actItem {
		t.Fatalf("%+v", b)
	}
	if b := (action{Kind: actGet, Pick: pick}).back(); b.Kind != actItem {
		t.Fatalf("%+v", b)
	}
}

func TestBrowseViewsStayWithinThePlatformLimits(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{}, 1)
	var eps []episodeRef
	for n := 1; n <= 200; n++ {
		eps = append(eps, episodeRef{Number: n, Title: strings.Repeat("‮<x>", 80)})
	}
	all := numbers(eps)
	m, err := c.episodesView(context.Background(), msgFrom(1, ""), action{Kind: actEpisodes, Pick: &candidate{Title: "S"}, Eps: eps, Chosen: all, EpPage: 4})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, row := range m.Buttons {
		for _, b := range row {
			n++
			if len([]rune(b.Label)) > maxSpan+1 || strings.ContainsRune(b.Label, '‮') || len(b.Data) > 64 {
				t.Fatalf("%q %q", b.Label, b.Data)
			}
		}
	}
	if n > 100 || n != 26 {
		t.Fatalf("%d buttons", n)
	}
}

func TestPagesPastTheEndShowTheLastAndOddPagesFit(t *testing.T) {
	ctx := context.Background()
	tools := series()
	c, _, _ := newConv(t, tools, 1)
	results := only(t)(c.handle(ctx, msgFrom(1, "/tv show")))
	_ = results
	pick := &candidate{Kind: "tv", Title: "S", IDs: map[string]string{"tmdb": "77"}}
	m, err := c.itemView(ctx, msgFrom(1, ""), action{Kind: actItem, Pick: pick, Sub: 9})
	if err != nil || labels(m)[0] != "Season 6 · 10 episodes · 2016" {
		t.Fatalf("%v %v", labels(m), err)
	}
	eps := []episodeRef{{Number: 1}, {Number: 2}, {Number: 3}}
	for _, page := range []int{0, 7} {
		m, err = c.episodesView(ctx, msgFrom(1, ""), action{Kind: actEpisodes, Pick: pick, Eps: eps, EpPage: page})
		if err != nil || strings.Join(labels(m), "|") != "☐ 1. |☐ 2. |☐ 3. |All|None|Cancel" {
			t.Fatalf("%v %v", labels(m), err)
		}
	}
	m, err = c.episodesView(ctx, msgFrom(1, ""), action{Kind: actEpisodes, Pick: pick})
	if err != nil || texts(m)[1] != "Choose episodes: 0 of 0 chosen." {
		t.Fatalf("a season without episodes: %v %v", texts(m), err)
	}
}

func TestTheLastPageOfResultsKeepsItsNumbers(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": movies(17)}}}
	c, _, _ := newConv(t, tools, 1)
	first := only(t)(c.handle(ctx, msgFrom(1, "/movie dune")))
	second := only(t)(c.handle(ctx, press(t, first.msg, "Next »", 1)))
	third := only(t)(c.handle(ctx, press(t, second.msg, "Next »", 1)))
	if got := texts(third.msg); got[1] != "17. 🎬 Dune 17 (2037)" || strings.Join(labels(third.msg), " ") != "17 « Previous" {
		t.Fatal(got)
	}
}

// pageFlow opens the page of one kind of result and names its Download
// button and the item page Back leads to from the profile question.
type pageFlow struct {
	name     string
	open     func(t *testing.T) (*conv, *fakeTools, reply)
	download string
	itemHead string
}

func movieTools() *fakeTools {
	return &fakeTools{results: map[string]any{
		"find_media": map[string]any{"candidates": []map[string]any{{"kind": "movie", "title": "Dune", "year": 2021,
			"ids": map[string]string{"tmdb": "5"}, "posterUrl": "https://img.example/dune.jpg"}}},
		"get_media_details": map[string]any{"title": "Dune", "year": 2021, "runtimeMin": 155, "genres": []string{"Sci-Fi"}},
		"request_movie":     map[string]any{"title": "Dune", "created": true},
	}}
}

// opened runs cmd, presses each label in turn and returns the last view.
func opened(tools *fakeTools, wrap func(*fakeTools) Tools, cmd string, path ...string) func(t *testing.T) (*conv, *fakeTools, reply) {
	return func(t *testing.T) (*conv, *fakeTools, reply) {
		c, _, _ := newConv(t, tools, 1)
		if wrap != nil {
			c.tools = wrap(tools)
		}
		r := only(t)(c.handle(context.Background(), msgFrom(1, cmd)))
		for _, label := range path {
			r = only(t)(c.handle(context.Background(), press(t, r.msg, label, 1)))
		}
		return c, tools, r
	}
}

func withSeason(f *fakeTools) Tools { return seasonFake{f} }

func pageFlows() []pageFlow {
	return []pageFlow{
		{"movie", opened(movieTools(), nil, "/movie dune", "1"), "⬇️ Download", "🎬 Dune"},
		{"series", opened(series(), nil, "/tv show", "1"), "⬇️ Download all", "📺 Show <b>"},
		{"season", opened(seasonTools(), withSeason, "/tv show", "1", "Season 2 · 10 episodes · 2012"),
			"⬇️ Download season", "📺 Show <b>"},
		{"episodes", opened(seasonTools(), withSeason, "/tv show", "1", "Season 2 · 10 episodes · 2012", "Episodes ›", "☐ 1. Ep 1"),
			"⬇️ Download 1", "📺 Show <b>"},
		{"artist", opened(artistTools(), nil, "/music band", "1"), "⬇️ Download all", "🎵 Band"},
		{"album", opened(artistTools(), nil, "/music band", "1", "Record (2010)"), "⬇️ Download album", "🎵 Band"},
	}
}

func calledBefore(calls []string, tool string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasSuffix(c, " "+tool) })
}

func TestTheItemPageComesBeforeTheQualityQuestion(t *testing.T) {
	two := map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}, {"key": "uhd", "name": "UHD"}}}
	for _, f := range pageFlows() {
		t.Run(f.name, func(t *testing.T) {
			ctx := context.Background()
			c, tools, page := f.open(t)
			tools.results["list_profiles"] = two
			if page.msg.Photo == nil || len(page.msg.Lines) < 2 || calledBefore(tools.calls, "list_profiles") {
				t.Fatalf("the page with its picture and facts comes first, no profile asked: %v %v", texts(page.msg), tools.calls)
			}
			question := only(t)(c.handle(ctx, press(t, page.msg, f.download, 1)))
			if !strings.HasPrefix(texts(question.msg)[0], "Which quality profile for ") ||
				strings.Join(labels(question.msg), "|") != "HD|UHD|‹ Back" || !strings.HasSuffix(tools.calls[len(tools.calls)-1], " list_profiles") {
				t.Fatalf("Download asks the profile: %v %v %v", texts(question.msg), labels(question.msg), tools.calls)
			}
			back := only(t)(c.handle(ctx, press(t, question.msg, "‹ Back", 1)))
			if texts(back.msg)[0] != f.itemHead || back.msg.Photo == nil {
				t.Fatalf("Back returns to the page: %v", texts(back.msg))
			}
			added := only(t)(c.handle(ctx, press(t, question.msg, "UHD", 1)))
			if !strings.HasPrefix(texts(added.msg)[0], "✅ Added ") {
				t.Fatal(texts(added.msg))
			}
		})
	}
}

func TestOneProfileAddsRightAfterDownload(t *testing.T) {
	for _, f := range pageFlows() {
		t.Run(f.name, func(t *testing.T) {
			c, tools, page := f.open(t)
			tools.results["list_profiles"] = map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}}}
			added := only(t)(c.handle(context.Background(), press(t, page.msg, f.download, 1)))
			if !strings.HasPrefix(texts(added.msg)[0], "✅ Added ") || !calledBefore(tools.calls, "list_profiles") {
				t.Fatal(texts(added.msg), tools.calls)
			}
		})
	}
}
