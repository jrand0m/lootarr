// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

func sug(id int64, label string, file bool) domain.Suggestion {
	return domain.Suggestion{Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: id}}}, Label: label,
		Confidence: domain.ConfidenceHigh, HasFile: file}
}

func TestBetterOrdersByConfidenceThenFileThenLabelThenID(t *testing.T) {
	if better(sug(1, "A", true), sug(2, "A", false)) <= 0 || better(sug(2, "A", false), sug(1, "A", true)) >= 0 {
		t.Error("an item without a file goes first")
	}
	if better(sug(1, "B", false), sug(2, "A", false)) <= 0 || better(sug(2, "A", false), sug(1, "B", false)) >= 0 {
		t.Error("then by label")
	}
	if better(sug(1, "A", false), sug(2, "A", false)) >= 0 || better(sug(2, "A", false), sug(1, "A", false)) <= 0 {
		t.Error("then by id")
	}
	if better(sug(1, "A", false), sug(1, "A", false)) != 0 {
		t.Error("equal")
	}
}

func TestFoldersOfAFileAtTheRootAreNone(t *testing.T) {
	if got := folders(File{Root: movieRoot, Path: movieRoot + "/a.mkv"}); got != nil {
		t.Fatalf("%q", got)
	}
}

func movieIndex(ms ...domain.Movie) *Index { return NewIndex(Catalog{Movies: ms}) }

func movieFile(rel string) File {
	return File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/" + rel}
}

func TestMovieGuessKeepsTheBestReasonPerMovie(t *testing.T) {
	ix := movieIndex(domain.Movie{ID: 1, Title: "Dockside", Year: 2026})
	for _, rel := range []string{"Dockside 2025/Dockside.2026.mkv", "Dockside (2026)/Dockside.2026.mkv"} {
		got := ix.Suggest(movieFile(rel))
		if len(got) != 1 || got[0].Confidence != domain.ConfidenceHigh || got[0].Reasons[0] != "title matches" {
			t.Errorf("%s: %+v", rel, got)
		}
	}
}

func TestMovieYearsAndLabels(t *testing.T) {
	ix := movieIndex(domain.Movie{ID: 1, Title: "Dockside", Year: 2026, FileID: 1}, domain.Movie{ID: 2, Title: "Nameless"},
		domain.Movie{ID: 3, Title: "Ancient", Year: 1, Path: movieRoot + "/Ancient"})
	for rel, want := range map[string]domain.Confidence{
		"Dockside.2027.mkv": domain.ConfidenceMedium, "Dockside.2025.mkv": domain.ConfidenceMedium, "Nameless.2026.mkv": domain.ConfidenceMedium,
	} {
		if got := ix.Suggest(movieFile(rel)); len(got) != 1 || got[0].Confidence != want {
			t.Errorf("%s: %+v", rel, got)
		}
	}
	if got := ix.Suggest(movieFile("Nameless.2026.mkv")); got[0].Label != "Nameless" || got[0].Reasons[1] != "year unknown" || got[0].HasFile {
		t.Errorf("no year: %+v", got)
	}
	if got := ix.Suggest(movieFile("Dockside.2026.mkv")); !got[0].HasFile {
		t.Errorf("has a file: %+v", got)
	}
	if got := ix.Suggest(movieFile("Ancient/x.mkv")); len(got) != 1 || got[0].Label != "Ancient (1)" {
		t.Errorf("year 1: %+v", got)
	}
}

func TestEpisodeAddress(t *testing.T) {
	at := func(rel string) (int, []int, bool) {
		f := File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/" + rel}
		return episodeAddress(f, parse.ParseRelease(stem(f.Path)))
	}
	cases := []struct {
		rel     string
		season  int
		numbers []int
		ok      bool
	}{
		{"Season 01/02 - Pilot.mkv", 1, []int{2}, true},
		{"Season 01/01 Harbour Lights S01.mkv", 1, []int{1}, true},
		{"02.mkv", 0, nil, false},
		{"Harbour Lights S01E01/02.mkv", 0, nil, false},
		{"Season 01/trailer.mkv", 0, nil, false},
	}
	for _, c := range cases {
		season, numbers, ok := at(c.rel)
		if season != c.season || !slices.Equal(numbers, c.numbers) || ok != c.ok {
			t.Errorf("%s: %d %v %v", c.rel, season, numbers, ok)
		}
	}
}

func tvIndex(year int, files map[int]int64) *Index {
	s := SeriesItem{Series: domain.Series{ID: 1, Title: "Harbour Lights", Year: year, Path: tvRoot + "/Harbour Lights"}}
	for n := 1; n <= 4; n++ {
		s.Episodes = append(s.Episodes, domain.Episode{ID: int64(10 + n), SeriesID: 1, Season: 1, Number: n, FileID: files[n]})
	}
	return NewIndex(Catalog{Series: []SeriesItem{s}})
}

func tvFile(rel string) File {
	return File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/" + rel}
}

func TestSeriesYearWithinOne(t *testing.T) {
	ix := tvIndex(2022, nil)
	for rel, n := range map[string]int{
		"Harbour.Lights.2021.S01E01.mkv": 1, "Harbour.Lights.2022.S01E01.mkv": 1, "Harbour.Lights.2023.S01E01.mkv": 1,
		"Harbour.Lights.2020.S01E01.mkv": 0, "Harbour.Lights.2024.S01E01.mkv": 0,
	} {
		if got := ix.Suggest(tvFile("x/" + rel)); len(got) != n {
			t.Errorf("%s: %+v", rel, got)
		}
	}
	if got := tvIndex(0, nil).Suggest(tvFile("x/Harbour.Lights.2024.S01E01.mkv")); len(got) != 1 {
		t.Errorf("series without a year: %+v", got)
	}
}

func TestSeriesFolderDeeperDown(t *testing.T) {
	got := tvIndex(2022, nil).Suggest(tvFile("Extra/Harbour Lights/Season 01/02.mkv"))
	if len(got) != 1 || got[0].Reasons[0] != "series folder" {
		t.Fatalf("%+v", got)
	}
}

func TestEpisodesHaveAFileWhenAnyDoes(t *testing.T) {
	name := "Harbour Lights/Harbour Lights - S01E02E03.mkv"
	for _, c := range []struct {
		files map[int]int64
		want  bool
	}{{nil, false}, {map[int]int64{2: 1}, true}, {map[int]int64{3: 1}, true}, {map[int]int64{2: 1, 3: 1}, true}} {
		if got := tvIndex(2022, c.files).Suggest(tvFile(name)); len(got) != 1 || got[0].HasFile != c.want {
			t.Errorf("%v: %+v", c.files, got)
		}
	}
}

func TestTrackAddressAndAlbumFolders(t *testing.T) {
	if d, n, title, ok := trackAddress("Undertow"); d != 0 || n != 0 || title != "Undertow" || ok {
		t.Errorf("unnumbered: %d %d %q %v", d, n, title, ok)
	}
	if d, n, title, ok := trackAddress("2-04 Song"); d != 2 || n != 4 || title != "Song" || !ok {
		t.Errorf("disc and number: %d %d %q %v", d, n, title, ok)
	}
	for _, c := range []struct {
		dirs          []string
		artist, album string
		disc          int
	}{
		{[]string{"CD 2"}, "", "CD 2", 0},
		{[]string{"Album", "CD 2"}, "", "Album", 2},
		{[]string{"Artist", "Album", "CD 2"}, "Artist", "Album", 2},
		{nil, "", "", 0},
	} {
		if ar, al, d := albumFolders(c.dirs); ar != c.artist || al != c.album || d != c.disc {
			t.Errorf("%v: %q %q %d", c.dirs, ar, al, d)
		}
	}
}

func album(id int64, artist, title string, tracks ...domain.Track) AlbumItem {
	return AlbumItem{Artist: domain.Artist{ID: id, Name: artist}, Album: domain.Album{ID: id, Title: title}, Tracks: tracks}
}

func track(id int64, medium, number int, file int64) domain.Track {
	return domain.Track{ID: id, Medium: medium, Number: number, Title: "Song", FileID: file}
}

func musicFile(rel string, alone bool) File {
	return File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/" + rel, Alone: alone}
}

func TestAlbumsByArtistFolder(t *testing.T) {
	ix := NewIndex(Catalog{Albums: []AlbumItem{
		album(1, "First Band", "Shared Title", track(11, 1, 1, 0)), album(2, "Second Band", "Shared Title", track(21, 1, 1, 0)),
		album(3, "Various Artists", "Mixtape", track(31, 1, 1, 0)),
	}})
	for rel, want := range map[string][]int64{
		"Second Band/Shared Title/01 - Song.flac": {21},
		"Shared Title/01 - Song.flac":             {11, 21},
		"Someone/Mixtape/01 - Song.flac":          {31},
		"Nobody/Shared Title/01 - Song.flac":      nil,
	} {
		var ids []int64
		for _, s := range ix.Suggest(musicFile(rel, false)) {
			ids = append(ids, refs(s)...)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, want) {
			t.Errorf("%s: %v", rel, ids)
		}
	}
}

func TestTracksByDiscAndFiles(t *testing.T) {
	ix := NewIndex(Catalog{Albums: []AlbumItem{album(1, "Band", "Record", track(11, 1, 1, 1), track(12, 2, 1, 1))}})
	for rel, want := range map[string]int64{"Band/Record/CD 2/01 - Song.flac": 12, "Band/Record/CD 1/01 - Song.flac": 11, "Band/Record/2-01 Song.flac": 12} {
		if got := ix.Suggest(musicFile(rel, false)); len(got) != 1 || refs(got[0])[0] != want || !got[0].HasFile {
			t.Errorf("%s: %+v", rel, got)
		}
	}
	if got := ix.Suggest(musicFile("Band/Record/Record.flac", true)); len(got) != 1 || len(got[0].Items) != 2 || !got[0].HasFile {
		t.Errorf("whole album with files: %+v", got)
	}
}

func TestWholeAlbumNeedsTracks(t *testing.T) {
	for n, want := range map[int]int{0: 0, 1: 1} {
		a := album(1, "Band", "Record")
		for i := range n {
			a.Tracks = append(a.Tracks, track(int64(10+i), 1, i+1, 0))
		}
		if got := NewIndex(Catalog{Albums: []AlbumItem{a}}).Suggest(musicFile("Band/Record/Band - Record.flac", true)); len(got) != want {
			t.Errorf("%d tracks: %+v", n, got)
		}
	}
}
