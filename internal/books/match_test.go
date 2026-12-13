// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

var (
	ada    = domain.Author{ID: 1, Name: "Ada Quill", Monitored: true}
	rivers = domain.Work{ID: 2, OLID: "OL1W", Title: "The Glass Rivers", FirstYear: 2001, Series: "Water Cycle", SeriesPosition: "2"}
	eds    = []domain.Edition{{OLID: "OL1M", ISBN13: isbnGlass, ISBN10: "0306406152", Format: domain.FormatEbook},
		{OLID: "OL2M", ISBN13: "9781861972712", Format: domain.FormatAudiobook, DurationSec: 36000}}
	ebookUnit = domain.BookUnit{ID: 3, WorkID: 2, Format: domain.FormatEbook, Monitored: true, Wanted: true}
	audioUnit = domain.BookUnit{ID: 4, WorkID: 2, Format: domain.FormatAudiobook, Monitored: true, Wanted: true}
)

func TestUnitRequest(t *testing.T) {
	r := UnitRequest(ada, rivers, audioUnit, eds, domain.OriginAutomatic)
	if r.Kind != domain.KindBook || r.Mode != domain.SearchBook || r.Text != "Ada Quill Glass Rivers" || r.Year != 2001 ||
		r.IDs["author"] != "Ada Quill" || r.IDs["title"] != "Glass Rivers" || r.IDs["isbn"] != "9781861972712" || r.ItemRefs[0] != audioUnit.Ref() {
		t.Fatalf("%+v", r)
	}
	if !slices.Equal(r.Titles, []string{"The Glass Rivers", "Water Cycle 2 - The Glass Rivers"}) {
		t.Fatalf("%v", r.Titles)
	}
	if r := UnitRequest(ada, domain.Work{Title: "Notes"}, ebookUnit, nil, domain.OriginAutomatic); r.IDs["isbn"] != "" || len(r.Titles) != 1 {
		t.Fatalf("%+v", r)
	}
	if got := Titles(domain.Work{Title: "T", Series: "S"}); got[1] != "S - T" {
		t.Fatal(got)
	}
}

func TestMatches(t *testing.T) {
	yes := []string{"Ada Quill - The Glass Rivers (2001) [EPUB]", "Glass Rivers by Ada Quill [M4B]", "ada quill - glass rivers!", "Ada Quil - Glass Rivers",
		"Ada Quill - Water Cycle 2 - The Glass Rivers", "Unknown - Something ISBN 9780306406157"}
	for _, title := range yes {
		if !Matches(ada, rivers, eds, parse.ParseBook(title)) {
			t.Errorf("%q does not match", title)
		}
	}
	for _, title := range []string{"Bea Stone - The Glass Rivers", "Ada Quill - Salt Engines", "The Glass Rivers [EPUB]"} {
		if Matches(ada, rivers, eds, parse.ParseBook(title)) {
			t.Errorf("%q matches", title)
		}
	}
	keys := IndexKeys(ada, rivers, eds)
	if !slices.Equal(keys, []string{"adaquill|theglassrivers", "OL1W", isbnGlass, "0306406152", "OL1M", "9781861972712", "OL2M"}) {
		t.Fatal(keys)
	}
	if IndexKey("Ada Quill", "Glass Rivers") != "adaquill|glassrivers" {
		t.Fatal("key")
	}
}

func rule(d domain.Decision, id string) bool {
	return slices.ContainsFunc(d.Reasons, func(r domain.Reason) bool { return r.RuleID == id })
}

func TestDecideBookRules(t *testing.T) {
	ebook, _ := decide.Lookup(domain.KindBook, "ebook")
	audio, _ := decide.Lookup(domain.KindBook, "audiobook")
	et := Target{Author: ada, Work: rivers, Unit: ebookUnit, Editions: eds, Published: true}
	at := Target{Author: ada, Work: rivers, Unit: audioUnit, Editions: eds, Published: true}
	rel := func(title string, size int64, cats []int, files ...string) domain.Release {
		return domain.Release{ID: title, Title: title, Protocol: domain.ProtoTorrent, Size: size, Seeders: 5, Categories: cats, FileList: files}
	}
	if d := Decide(et, ebook, rel("Ada Quill - The Glass Rivers (2001) [EPUB]", 2e6, nil, "Glass Rivers.epub")); !d.Accepted {
		t.Fatalf("matching epub: %+v", d.Reasons)
	}
	if d := Decide(et, ebook, rel("Ada Quill - Salt Engines [EPUB]", 2e6, nil)); d.Accepted || !rule(d, "book.mismatch") {
		t.Fatalf("%+v", d.Reasons)
	}
	if d := Decide(et, ebook, rel("Ada Quill - The Glass Rivers", 2e6, []int{3030})); !rule(d, "book.format") {
		t.Fatalf("category says audiobook: %+v", d.Reasons)
	}
	if d := Decide(at, audio, rel("Ada Quill - The Glass Rivers [EPUB]", 2e6, nil)); !rule(d, "book.format") {
		t.Fatalf("title says ebook: %+v", d.Reasons)
	}
	if d := Decide(et, ebook, rel("Ada Quill - The Glass Rivers Box Set [EPUB]", 2e6, nil)); !rule(d, "book.collection") || d.Override != domain.OverrideConfirm {
		t.Fatalf("%+v", d)
	}
	if d := Decide(et, ebook, rel("Ada Quill - The Glass Rivers [EPUB]", 2e6, nil, "cover.jpg", "notes.txt")); !rule(d, "book.no-files") {
		t.Fatalf("%+v", d.Reasons)
	}
	if d := Decide(at, audio, rel("Ada Quill - The Glass Rivers [M4B]", 500e6, nil, "a.m4b")); !d.Accepted {
		t.Fatalf("600 minutes of audiobook at 2 MB/min allow 500 MB: %+v", d.Reasons)
	}
	if Minutes(at) != 600 || Minutes(et) != 0 {
		t.Fatal("minutes")
	}
}

func TestReleaseFormat(t *testing.T) {
	cases := []struct {
		title string
		cats  []int
		want  domain.BookFormat
		ok    bool
	}{
		{"A - B [M4B]", nil, domain.FormatAudiobook, true},
		{"A - B", []int{3030}, domain.FormatAudiobook, true},
		{"A - B", []int{7020}, domain.FormatEbook, true},
		{"A - B", []int{7000}, domain.FormatEbook, true},
		{"A - B", []int{8000, 2000}, "", false},
		{"A - B", nil, "", false},
	}
	for _, c := range cases {
		got, ok := ReleaseFormat(parse.ParseBook(c.title), c.cats)
		if got != c.want || ok != c.ok {
			t.Errorf("%q %v: %s %v", c.title, c.cats, got, ok)
		}
	}
	if !IsFormat("x.AZW3", domain.FormatEbook) || IsFormat("x.epub", domain.FormatAudiobook) || !IsFormat("x.m4b", domain.FormatAudiobook) {
		t.Fatal("exts")
	}
}

func TestOmnibusUnits(t *testing.T) {
	works := []domain.Work{{ID: 1, Title: "Glass Rivers"}, {ID: 2, Title: "Salt Engines"}, {ID: 3, Title: "Copper Tides"}, {ID: 4, Title: "Salt", AliasOf: 2}}
	units := []domain.BookUnit{{ID: 10, WorkID: 1, Format: domain.FormatEbook, Wanted: true}, {ID: 11, WorkID: 1, Format: domain.FormatAudiobook, Wanted: true},
		{ID: 12, WorkID: 2, Format: domain.FormatEbook, Wanted: true}, {ID: 13, WorkID: 3, Format: domain.FormatEbook},
		{ID: 14, WorkID: 4, Format: domain.FormatEbook, Wanted: true}}
	b := parse.ParseBook("Ada Quill - Glass Rivers and Salt Engines Omnibus [EPUB]")
	got := OmnibusUnits(ada, works, units, domain.FormatEbook, b)
	if len(got) != 2 || got[0].ID != 10 || got[1].ID != 12 {
		t.Fatalf("%+v", got)
	}
	if OmnibusUnits(ada, works, units, domain.FormatEbook, parse.ParseBook("Ada Quill - Glass Rivers [EPUB]")) != nil {
		t.Fatal("a single book is no omnibus")
	}
	if OmnibusUnits(ada, works, units, domain.FormatEbook, parse.ParseBook("Bea Stone - Glass Rivers and Salt Engines Omnibus")) != nil {
		t.Fatal("another author's omnibus")
	}
}

func TestMatchesByEitherISBNOfAnEdition(t *testing.T) {
	stranger := domain.Author{Name: "Nobody Else"}
	for isbn, want := range map[string]bool{isbnGlass: true, "0306406152": true, "9781861972712": true, "9780000000002": false} {
		b := parse.BookRelease{Author: "Someone", Title: "Something", ISBN: parse.Field[string]{Value: isbn, Known: true}}
		if got := Matches(stranger, rivers, eds, b); got != want {
			t.Errorf("%s: %v", isbn, got)
		}
	}
}

func TestMinutesReadsTheFirstKnownLengthOfTheUnitsFormat(t *testing.T) {
	at := Target{Unit: audioUnit, Editions: []domain.Edition{{Format: domain.FormatEbook, DurationSec: 600},
		{Format: domain.FormatAudiobook}, {Format: domain.FormatAudiobook, DurationSec: 1}, {Format: domain.FormatAudiobook, DurationSec: 3600}}}
	if m := Minutes(at); m != 1 {
		t.Fatalf("minutes %d", m)
	}
}

func TestDecideNeedsTheAuthorAndTheUnitMonitoredAndTheUnitWanted(t *testing.T) {
	ebook, _ := decide.Lookup(domain.KindBook, "ebook")
	rel := domain.Release{ID: "r", Title: "Ada Quill - The Glass Rivers (2001) [EPUB]", Protocol: domain.ProtoTorrent, Size: 2e6, Seeders: 5}
	quiet := ada
	quiet.Monitored = false
	off, unwanted := ebookUnit, ebookUnit
	off.Monitored, unwanted.Wanted = false, false
	for name, tg := range map[string]Target{"author": {Author: quiet, Work: rivers, Unit: ebookUnit, Published: true},
		"unit": {Author: ada, Work: rivers, Unit: off, Published: true}, "wanted": {Author: ada, Work: rivers, Unit: unwanted, Published: true}} {
		if d := Decide(tg, ebook, rel); d.Accepted || !rule(d, "item.unmonitored") {
			t.Errorf("%s: %+v", name, d.Reasons)
		}
	}
}
