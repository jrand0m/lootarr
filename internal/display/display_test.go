// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package display

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestFromReleaseNamesWhatADownloadIs(t *testing.T) {
	for _, c := range []struct {
		name string
		kind domain.MediaKind
		want string
	}{
		{"Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", domain.KindTV, "Family Guy S18E02"},
		{"Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", "", "Family Guy S18E02"},
		{"Family.Guy.S16.1080p.WEB.x264-TBS", "", "Family Guy S16"},
		{"Family Guy Season 16 Complete 1080p", "", "Family Guy S16"},
		{"Family.Guy.S01-S03.1080p.BluRay.x264-GRP", "", "Family Guy S01–S03"},
		{"Family.Guy.S01E01-E03.720p.HDTV.x264-GRP", "", "Family Guy S01E01–E03"},
		{"The.Daily.Show.2024.05.01.1080p.WEB.h264-GRP", "", "The Daily Show 2024-05-01"},
		{"Predestination.2014.1080p.BluRay.x264-GRP", domain.KindMovie, "Predestination (2014)"},
		{"Predestination.2014.1080p.BluRay.x264-GRP", "", "Predestination (2014)"},
		{"Joe Satriani - Black Swans and Wormhole Wizards (2010) [FLAC]", domain.KindMusic, "Joe Satriani – Black Swans and Wormhole Wizards"},
		{"Joe Satriani - Black Swans and Wormhole Wizards (2010) [FLAC]", "", "Joe Satriani – Black Swans and Wormhole Wizards"},
		{"Joe Satriani - Discography 1986-2020 [FLAC]", "", "Joe Satriani · discography"},
		{"Joe Satriani - Live", domain.KindMusic, "Joe Satriani – Live"},
		{"Satriani", domain.KindMusic, "Satriani"},
		{"debian-12.5.0-amd64-netinst.iso", "", "debian-12.5.0-amd64-netinst"},
		{"some_thing.[rarbg].{x}.final-GRP", "", "some thing final"},
		{"  ", "", ""},
	} {
		if got := FromRelease(c.name, c.kind).String(); got != c.want {
			t.Errorf("%q (%s) → %q, want %q", c.name, c.kind, got, c.want)
		}
	}
}

func TestStringFormsAndCutsTheName(t *testing.T) {
	for _, c := range []struct {
		d    Display
		want string
	}{
		{Display{Title: "Show", Seasons: []int{1}, Episodes: []int{2}}, "Show S01E02"},
		{Display{Title: "Show", Seasons: []int{10}, Episodes: []int{100, 101}}, "Show S10E100–E101"},
		{Display{Title: "Show", Seasons: []int{2}}, "Show S02"},
		{Display{Title: "Show", Seasons: []int{2, 3, 4}}, "Show S02–S04"},
		{Display{Title: "Show", AirDate: "2024-05-01", Year: 2024}, "Show 2024-05-01"},
		{Display{Title: "Film", Year: 2014}, "Film (2014)"},
		{Display{Title: "Film"}, "Film"},
		{Display{Artist: "Band", Albums: 3}, "Band · 3 albums"},
		{Display{Artist: "Band", Albums: 1, Album: "One"}, "Band – One"},
		{Display{Artist: "Band", Discography: true, Albums: 3}, "Band · discography"},
		{Display{Artist: "Band"}, "Band"},
		{Display{Cleaned: "some thing"}, "some thing"},
		{Display{}, ""},
		{Display{Title: strings.Repeat("é", 70)}, strings.Repeat("é", 59) + "…"},
		{Display{Title: strings.Repeat("a", 60)}, strings.Repeat("a", 60)},
	} {
		if got := c.d.String(); got != c.want {
			t.Errorf("%+v → %q, want %q", c.d, got, c.want)
		}
	}
}

func TestCleanedKeepsAtMostSixtyCharacters(t *testing.T) {
	d := FromRelease(strings.Repeat("word.", 30)+"x-GRP", "")
	if got := []rune(d.Cleaned); len(got) != 60 || got[59] != '…' || d.Title != "" {
		t.Fatalf("%q", d.Cleaned)
	}
}

func TestMergeTakesTheLibrarysNamesAndTheReleasesNumbers(t *testing.T) {
	ep := FromRelease("Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", domain.KindTV)
	if got := Merge(ep, Labels{Title: "Family Guy!", Seasons: []int{18}, Episodes: []int{5}}).String(); got != "Family Guy! S18E02" {
		t.Errorf("the release's numbers win: %q", got)
	}
	bare := FromRelease("fg-1080p-web", domain.KindTV)
	if got := Merge(bare, Labels{Title: "Family Guy", Seasons: []int{18}, Episodes: []int{2}}).String(); got != "Family Guy S18E02" {
		t.Errorf("the labels' numbers when the release states none: %q", got)
	}
	daily := FromRelease("The.Daily.Show.2024.05.01.1080p.WEB.h264-GRP", domain.KindTV)
	if got := Merge(daily, Labels{Title: "The Daily Show", Seasons: []int{29}, Episodes: []int{50}}).String(); got != "The Daily Show 2024-05-01" {
		t.Errorf("a date is the release's numbering: %q", got)
	}
	movie := FromRelease("Predestination.2014.1080p.BluRay.x264-GRP", domain.KindMovie)
	if got := Merge(movie, Labels{Title: "Predestination", Year: 2015}).String(); got != "Predestination (2015)" {
		t.Errorf("the library's year: %q", got)
	}
	if got := Merge(movie, Labels{}).String(); got != "Predestination (2014)" {
		t.Errorf("no labels keep the release: %q", got)
	}
	album := FromRelease("Joe Satriani - Black Swans (2010) [FLAC]", domain.KindMusic)
	if got := Merge(album, Labels{Artist: "Joe Satriani", Album: "Black Swans and Wormhole Wizards"}).String(); got != "Joe Satriani – Black Swans and Wormhole Wizards" {
		t.Errorf("%q", got)
	}
	if got := Merge(album, Labels{Artist: "Joe Satriani", Albums: 3}).String(); got != "Joe Satriani · 3 albums" {
		t.Errorf("several albums: %q", got)
	}
	disc := FromRelease("Joe Satriani - Discography 1986-2020 [FLAC]", domain.KindMusic)
	if got := Merge(disc, Labels{Artist: "Joe Satriani", Albums: 15}).String(); got != "Joe Satriani · discography" {
		t.Errorf("%q", got)
	}
	junk := FromRelease("xq_zz_00113", "")
	if got := Merge(junk, Labels{Title: "Dune", Year: 2021}).String(); got != "Dune (2021)" {
		t.Errorf("the library names an unreadable release: %q", got)
	}
}

func TestADotStaysOnlyBetweenTwoDigits(t *testing.T) {
	for in, want := range map[string]string{"Version.2.": "Version 2", "v.5": "v 5", "5.v": "5 v", "1.5": "1.5", ".5": "5"} {
		if got := cleaned(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := (Display{Title: "Year One", Year: 1}).String(); got != "Year One (1)" {
		t.Fatalf("%q", got)
	}
}

func TestFileNamesKeepTheirNumbersAndLoseTheirExtension(t *testing.T) {
	for in, want := range map[string]string{
		"ubuntu-24.04-desktop-amd64.iso":   "ubuntu-24.04-desktop-amd64",
		"Some_Archive.v1.2.ZIP":            "Some Archive v1.2",
		"[GRP] some random pack {v2}":      "some random pack",
		"some.random.pack-GRP":             "some random pack",
		"3.14.and.more.":                   "3.14 and more",
		".hidden":                          "hidden",
		"report.pdf.part":                  "report pdf part",
		"A.Name.With.a.Very.Long.Tail.mkv": "A Name With a Very Long Tail",
	} {
		if got := FromRelease(in, "").String(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The parser reads a title with an episode, a season or a year from at
// least nine in ten release names.
func TestMostReleaseNamesReadAsATitleWithItsNumbers(t *testing.T) {
	f, err := os.Open("../parse/testdata/corpus.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	total, read := 0, 0
	sc := bufio.NewScanner(f)
	for sc.Scan() && total < 200 {
		name, _, ok := strings.Cut(sc.Text(), "|")
		if !ok || strings.HasPrefix(name, "#") {
			continue
		}
		total++
		d := FromRelease(name, "")
		if d.Title != "" && (d.Year > 0 || len(d.Seasons) > 0 || d.AirDate != "") || d.Artist != "" {
			read++
		}
	}
	t.Logf("%d of %d read", read, total)
	if total != 200 || read*10 < total*9 {
		t.Fatalf("%d of %d", read, total)
	}
}
