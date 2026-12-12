// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

const (
	movieRoot = "/media/movies"
	tvRoot    = "/media/tv"
	musicRoot = "/media/music"
)

func date(y int) *time.Time {
	d := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
	return &d
}

// catalog is a small library: Dockside twice (2026 without a file, 1990 with
// one), two movies named Twins, a series with episodes, and an album.
func catalog() Catalog {
	c := Catalog{Movies: []domain.Movie{
		{ID: 1, Title: "Dockside", Year: 2026, Path: movieRoot + "/Dockside (2026)"},
		{ID: 2, Title: "Dockside", Year: 1990, FileID: 9, Path: movieRoot + "/Dockside (1990)"},
		{ID: 3, Title: "Twins", Year: 2010, Path: movieRoot + "/Twins A"},
		{ID: 4, Title: "Twins", Year: 2010, FileID: 8, Path: movieRoot + "/Twins B"},
	}}
	s := SeriesItem{Series: domain.Series{ID: 1, Title: "Harbour Lights", Year: 2022, Path: tvRoot + "/Harbour Lights"}}
	for n := 1; n <= 4; n++ {
		s.Episodes = append(s.Episodes, domain.Episode{ID: int64(10 + n), SeriesID: 1, Season: 1, Number: n})
	}
	c.Series = append(c.Series, s)
	a := AlbumItem{Artist: domain.Artist{ID: 1, Name: "Example Artist"}, Album: domain.Album{ID: 1, Title: "First Album", ReleaseDate: date(2020)},
		Path: musicRoot + "/Example Artist/First Album (2020)"}
	for n, title := range []string{"Opening", "Middle", "Closing", "Undertow"} {
		a.Tracks = append(a.Tracks, domain.Track{ID: int64(100 + n), Medium: 1, Number: n + 1, Title: title})
	}
	c.Albums = append(c.Albums, a)
	return c
}

func refs(s domain.Suggestion) []int64 {
	var out []int64
	for _, it := range s.Items {
		out = append(out, it.Ref.ID)
	}
	return out
}

func TestSuggestions(t *testing.T) {
	ix := NewIndex(catalog())
	cases := []struct {
		name    string
		f       File
		ids     []int64
		conf    domain.Confidence
		reasons []string
		more    int // further suggestions after the first
	}{
		{"movie by file name with year", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/x/Dockside.2026.1080p.WEB-DL.mkv"},
			[]int64{1}, domain.ConfidenceHigh, []string{"title matches", "year 2026"}, 0},
		{"movie by folder", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Dockside (2026)/Dockside.mkv"},
			[]int64{1}, domain.ConfidenceHigh, []string{"folder matches", "year 2026"}, 1},
		{"year off by one", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Dockside.2025.mkv"},
			[]int64{1}, domain.ConfidenceMedium, []string{"title matches", "year off by one"}, 0},
		{"two movies with one title", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Twins.2010.mkv"},
			[]int64{3}, domain.ConfidenceMedium, []string{"title matches", "year 2010", "several movies match"}, 1},
		{"file in a movie folder", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Dockside (1990)/cd1/zzz.mkv"},
			[]int64{2}, domain.ConfidenceLow, []string{"in the item's folder"}, 0},
		{"unparsed in a movie folder", File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Twins A/x/zzz.mkv"},
			[]int64{3}, domain.ConfidenceLow, []string{"in the item's folder"}, 0},
		{"episodes by name", File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/Harbour Lights/Season 01/Harbour Lights - S01E02E03.mkv"},
			[]int64{12, 13}, domain.ConfidenceHigh, []string{"title matches", "S01E02–E03"}, 0},
		{"episode by folders", File{Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/Harbour Lights/Season 01/02.mkv"},
			[]int64{12}, domain.ConfidenceMedium, []string{"series folder", "S01E02"}, 0},
		{"track by number and title", File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/04 - Undertow.flac"},
			[]int64{103}, domain.ConfidenceHigh, []string{"album folder", "track 4", "title matches"}, 0},
		{"track title differs", File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/04 - Something Else.flac"},
			[]int64{103}, domain.ConfidenceMedium, []string{"album folder", "track 4"}, 0},
		{"whole-album file", File{Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/Example Artist - First Album.flac", Alone: true},
			[]int64{100, 101, 102, 103}, domain.ConfidenceMedium, []string{"album folder", "one file for the whole album"}, 0},
	}
	for _, c := range cases {
		got := ix.Suggest(c.f)
		if len(got) != 1+c.more {
			t.Errorf("%s: %d suggestions %+v", c.name, len(got), got)
			continue
		}
		if !slices.Equal(refs(got[0]), c.ids) || got[0].Confidence != c.conf || (c.reasons != nil && !slices.Equal(got[0].Reasons, c.reasons)) {
			t.Errorf("%s: %+v", c.name, got[0])
		}
	}
}

func TestNoSuggestion(t *testing.T) {
	ix := NewIndex(catalog())
	for name, f := range map[string]File{
		"no such episode":      {Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/Harbour Lights/Season 01/Harbour Lights - S01E09.mkv"},
		"no episode number":    {Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/Harbour Lights/trailer.mkv"},
		"unknown series":       {Root: tvRoot, Kind: domain.KindTV, Path: tvRoot + "/Other/Other - S01E01.mkv"},
		"unknown movie":        {Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Nothing.2001.mkv"},
		"year far off":         {Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Dockside.2010.mkv"},
		"loose track":          {Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/04 - Undertow.flac"},
		"no such track":        {Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/09 - Bonus.flac"},
		"unnumbered track":     {Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/Undertow.flac"},
		"album file not alone": {Root: musicRoot, Kind: domain.KindMusic, Path: musicRoot + "/Example Artist/First Album (2020)/First Album.flac"},
		"book":                 {Root: "/media/books", Kind: domain.KindBook, Path: "/media/books/a.epub"},
	} {
		if got := ix.Suggest(f); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestSuggestionsPreferItemsWithoutAFileAndStopAtThree(t *testing.T) {
	c := catalog()
	for i := 0; i < 5; i++ {
		c.Movies = append(c.Movies, domain.Movie{ID: int64(20 + i), Title: "Crowd", Year: 2000, FileID: int64(i / 2)})
	}
	got := NewIndex(c).Suggest(File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Crowd.2000.mkv"})
	if len(got) != MaxSuggestions || got[0].HasFile || got[1].HasFile || !got[2].HasFile {
		t.Fatalf("%+v", got)
	}
	again := NewIndex(c).Suggest(File{Root: movieRoot, Kind: domain.KindMovie, Path: movieRoot + "/Crowd.2000.mkv"})
	for i := range got {
		if !slices.Equal(refs(got[i]), refs(again[i])) {
			t.Fatalf("order changes between runs: %v %v", got, again)
		}
	}
	if got[0].Label != "Crowd (2000)" || !got[2].HasFile {
		t.Errorf("labels %+v", got)
	}
}

// fixtureRow is one line of testdata/names.tsv.
type fixtureRow struct {
	kind  domain.MediaKind
	path  string
	label string
}

func readFixture(t *testing.T) []fixtureRow {
	t.Helper()
	f, err := os.Open("testdata/names.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []fixtureRow
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "#") {
			continue
		}
		p := strings.Split(sc.Text(), "\t")
		out = append(out, fixtureRow{kind: domain.MediaKind(p[0]), path: filepath.FromSlash(p[1]), label: p[2]})
	}
	return out
}

var (
	movieLabel = regexp.MustCompile(`^(.+) \((\d{4})\)$`)
	tvLabel    = regexp.MustCompile(`^(.+) · S(\d\d)E(\d\d)(?:–E(\d\d))?$`)
	trackLabel = regexp.MustCompile(`^(.+) · (.+) · (\d\d) (.+)$`)
)

// fixtureCatalog builds the library the fixture's labels name, with a
// remake beside every movie, ten episodes in two seasons per series and
// eight tracks per album.
func fixtureCatalog(rows []fixtureRow) Catalog {
	var c Catalog
	seen := map[string]bool{}
	id := int64(1)
	next := func() int64 { id++; return id }
	for _, r := range rows {
		if seen[string(r.kind)+r.label] {
			continue
		}
		switch r.kind {
		case domain.KindMovie:
			m := movieLabel.FindStringSubmatch(r.label)
			y, _ := strconv.Atoi(m[2])
			c.Movies = append(c.Movies, domain.Movie{ID: next(), Title: m[1], Year: y}, domain.Movie{ID: next(), Title: m[1], Year: y - 7, FileID: 1})
		case domain.KindTV:
			m := tvLabel.FindStringSubmatch(r.label)
			if seen["series"+m[1]] {
				break
			}
			seen["series"+m[1]] = true
			s := SeriesItem{Series: domain.Series{ID: next(), Title: m[1]}}
			for season := 1; season <= 2; season++ {
				for n := 1; n <= 10; n++ {
					s.Episodes = append(s.Episodes, domain.Episode{ID: next(), SeriesID: s.Series.ID, Season: season, Number: n})
				}
			}
			c.Series = append(c.Series, s)
		case domain.KindMusic:
			m := trackLabel.FindStringSubmatch(r.label)
			if seen["album"+m[1]+m[2]] {
				break
			}
			seen["album"+m[1]+m[2]] = true
			a := AlbumItem{Artist: domain.Artist{ID: next(), Name: m[1]}, Album: domain.Album{ID: next(), Title: m[2]}}
			for n, title := range []string{"Opening", "Middle", "Closing", "Undertow", "Morning", "Static", "Lanterns", "Driftwood"} {
				a.Tracks = append(a.Tracks, domain.Track{ID: next(), Medium: 1, Number: n + 1, Title: title})
			}
			c.Albums = append(c.Albums, a)
		}
		seen[string(r.kind)+r.label] = true
	}
	return c
}

// For files named in the common release and library patterns, the top
// suggestion is the right item for at least 90 % of the fixture.
func TestTopSuggestionRateOnTheFixture(t *testing.T) {
	rows := readFixture(t)
	if len(rows) != 200 {
		t.Fatalf("fixture rows: %d", len(rows))
	}
	ix := NewIndex(fixtureCatalog(rows))
	roots := map[domain.MediaKind]string{domain.KindMovie: movieRoot, domain.KindTV: tvRoot, domain.KindMusic: musicRoot}
	right := 0
	for _, r := range rows {
		root := roots[r.kind]
		got := ix.Suggest(File{Root: root, Kind: r.kind, Path: filepath.Join(root, r.path)})
		if len(got) > 0 && got[0].Label == r.label {
			right++
			continue
		}
		t.Logf("miss %s: %s → %+v", r.kind, r.path, got)
	}
	rate := float64(right) / float64(len(rows))
	t.Logf("top suggestion right for %d of %d (%.1f %%)", right, len(rows), rate*100)
	if rate < 0.9 {
		t.Errorf("rate %.3f below 0.9", rate)
	}
}
