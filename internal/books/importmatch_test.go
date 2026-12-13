// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/booktag"
	"github.com/jrand0m/lootarr/internal/domain"
)

func importTarget(f domain.BookFormat, name string) ImportTarget {
	return ImportTarget{Author: domain.Author{Name: "Ada Quill"}, Work: domain.Work{ID: 1, Title: "Glass Rivers"},
		Unit: domain.BookUnit{ID: 5, WorkID: 1, Format: f}, Name: name,
		Editions:  []domain.Edition{{ID: 9, WorkID: 1, ISBN13: isbnGlass, Format: domain.FormatEbook}},
		OtherWork: func(isbn string) (int64, bool) { return 2, isbn == "9780000000002" }}
}

func ebookFile(rel string, ev booktag.Evidence) PayloadFile {
	return PayloadFile{Rel: rel, Size: 1, Evidence: ev}
}

func TestMatchPayloadOrderOfEvidence(t *testing.T) {
	isbn := booktag.Evidence{Source: booktag.SourceEPUB, ISBNs: []string{isbnGlass}, Title: "Wrong", Author: "Someone"}
	tags := booktag.Evidence{Source: booktag.SourceEPUB, Title: "The Glass Rivers", Author: "Ada Quill"}
	other := booktag.Evidence{Source: booktag.SourceEPUB, ISBNs: []string{"9780000000002"}, Title: "Glass Rivers", Author: "Ada Quill"}
	cases := []struct {
		name   string
		target ImportTarget
		files  []PayloadFile
		conf   float64
		reason string
		ev     string
	}{
		{"isbn of this work", importTarget(domain.FormatEbook, "x"), []PayloadFile{ebookFile("a.epub", isbn)}, 1, "", EvidenceISBN},
		{"isbn of another work", importTarget(domain.FormatEbook, "Ada Quill - Glass Rivers"), []PayloadFile{ebookFile("a.epub", other)}, 0, ReasonDifferentBook, EvidenceISBN},
		{"tags", importTarget(domain.FormatEbook, "x"), []PayloadFile{ebookFile("a.epub", tags)}, 0.9, "", EvidenceTags},
		{"names", importTarget(domain.FormatEbook, "Ada Quill - Glass Rivers (2001) [EPUB]"), []PayloadFile{ebookFile("a.epub", booktag.Evidence{})}, 0.8, "", EvidenceNames},
		{"file names", importTarget(domain.FormatEbook, "misc"), []PayloadFile{ebookFile("Ada Quill/Glass Rivers.pdf", booktag.Evidence{})}, 0.8, "", EvidenceNames},
		{"nothing", importTarget(domain.FormatEbook, "Bea Stone - Iron Hills"), []PayloadFile{ebookFile("a.epub", booktag.Evidence{})}, 0.3, ReasonLowConfidence, ""},
		{"no files", importTarget(domain.FormatAudiobook, "Ada Quill - Glass Rivers"), []PayloadFile{ebookFile("a.epub", isbn)}, 0, ReasonNoFiles, ""},
	}
	for _, c := range cases {
		m := MatchPayload(c.target, c.files)
		if m.Confidence != c.conf || m.Reason != c.reason || m.Evidence != c.ev {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
	if m := MatchPayload(importTarget(domain.FormatEbook, "x"), []PayloadFile{ebookFile("a.epub", isbn)}); m.EditionID != 9 || !m.Accepted() {
		t.Errorf("the ISBN's edition is chosen: %+v", m)
	}
	if MatchPayload(importTarget(domain.FormatEbook, "Bea Stone - Iron Hills"), []PayloadFile{ebookFile("a.epub", booktag.Evidence{})}).Accepted() {
		t.Error("low confidence is not imported")
	}
}

func TestMatchPayloadKeepsTheUnitsFilesOnly(t *testing.T) {
	files := []PayloadFile{ebookFile("book.pdf", booktag.Evidence{}), ebookFile("book.epub", booktag.Evidence{}), ebookFile("cover.jpg", booktag.Evidence{}),
		ebookFile("book.mobi", booktag.Evidence{}), ebookFile("talk.mp3", booktag.Evidence{})}
	m := MatchPayload(importTarget(domain.FormatEbook, "Ada Quill - Glass Rivers"), files)
	if len(m.Files) != 1 || m.Files[0].Rel != "book.epub" || m.Files[0].Part != 0 {
		t.Fatalf("an ebook is one file, the best kind: %+v", m.Files)
	}
	m = MatchPayload(importTarget(domain.FormatAudiobook, "Ada Quill - Glass Rivers"), files)
	if len(m.Files) != 1 || m.Files[0].Rel != "talk.mp3" || m.Files[0].Part != 0 {
		t.Fatalf("one audio file is part 0: %+v", m.Files)
	}
	audio := booktag.Evidence{Source: booktag.SourceAudio, Album: "Glass Rivers", Author: "Ada Quill", Title: "Chapter"}
	m = MatchPayload(importTarget(domain.FormatAudiobook, "x"), []PayloadFile{ebookFile("2.mp3", audio), ebookFile("1.mp3", audio)})
	if m.Evidence != EvidenceTags || len(m.Files) != 2 || m.Files[0].Part != 1 {
		t.Fatalf("audio tags name the book by album: %+v", m)
	}
}

func rels(fs []PayloadFile) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Rel
	}
	return out
}

func TestOrderParts(t *testing.T) {
	tagged := func(rel string, disc, track int) PayloadFile {
		return PayloadFile{Rel: rel, Evidence: booktag.Evidence{Source: booktag.SourceAudio, Disc: disc, Track: track}}
	}
	got := OrderParts([]PayloadFile{tagged("z.mp3", 2, 1), tagged("y.mp3", 1, 2), tagged("x.mp3", 1, 1)})
	if !slices.Equal(rels(got), []string{"x.mp3", "y.mp3", "z.mp3"}) || got[0].Part != 1 || got[2].Part != 3 {
		t.Fatalf("disc and track tags order: %+v", got)
	}
	plain := func(rels ...string) []PayloadFile {
		out := make([]PayloadFile, len(rels))
		for i, r := range rels {
			out[i] = PayloadFile{Rel: r}
		}
		return out
	}
	cases := map[string][]string{
		"numbers, not text": {"Book/2.mp3", "Book/10.mp3", "Book/1.mp3"},
		"folder first":      {"CD2/01 Start.mp3", "CD1/02 Two.mp3", "CD1/01 One.mp3"},
		"ties by name":      {"2 b.mp3", "2 a.mp3", "1 z.mp3"},
	}
	want := map[string][]string{
		"numbers, not text": {"Book/1.mp3", "Book/2.mp3", "Book/10.mp3"},
		"folder first":      {"CD1/01 One.mp3", "CD1/02 Two.mp3", "CD2/01 Start.mp3"},
		"ties by name":      {"1 z.mp3", "2 a.mp3", "2 b.mp3"},
	}
	for name, in := range cases {
		if got := rels(OrderParts(plain(in...))); !slices.Equal(got, want[name]) {
			t.Errorf("%s: %v", name, got)
		}
	}
	// a mix of tagged and untagged files falls back to names
	if got := rels(OrderParts([]PayloadFile{tagged("2.mp3", 1, 1), {Rel: "1.mp3"}})); !slices.Equal(got, []string{"1.mp3", "2.mp3"}) {
		t.Errorf("mixed: %v", got)
	}
	if PartWidth(9) != 1 || PartWidth(30) != 2 || PartWidth(100) != 3 {
		t.Error("part width is the digits of the count")
	}
}

func TestAcceptedNeedsNoReasonAndEnoughConfidence(t *testing.T) {
	if (Match{Reason: ReasonLowConfidence, Confidence: 1}).Accepted() || (Match{}).Accepted() || !(Match{Confidence: AutoImport}).Accepted() {
		t.Fatal("accepted")
	}
}

func TestAnISBNOfThisSameWorkOrOfNoWorkIsNoDifferentBook(t *testing.T) {
	tg := importTarget(domain.FormatEbook, "x")
	for _, other := range []func(string) (int64, bool){
		func(string) (int64, bool) { return tg.Work.ID, true },
		func(string) (int64, bool) { return 7, false },
	} {
		tg.OtherWork = other
		m := MatchPayload(tg, []PayloadFile{ebookFile("x.epub", booktag.Evidence{ISBNs: []string{"9780000000002"}})})
		if m.Reason == ReasonDifferentBook {
			t.Fatalf("%+v", m)
		}
	}
}

func TestTagsNameTheWorkByTitleOutsideAudioAndNoOtherAuthor(t *testing.T) {
	tg := importTarget(domain.FormatEbook, "x")
	cases := []struct {
		ev   booktag.Evidence
		want bool
	}{
		{booktag.Evidence{Title: "Glass Rivers", Album: "Something Else"}, true},
		{booktag.Evidence{Title: "Glass Rivers"}, true},
		{booktag.Evidence{Title: "Glass Rivers", Author: "Ada Quill"}, true},
		{booktag.Evidence{Title: "Glass Rivers", Author: "Bea Other"}, false},
		{booktag.Evidence{Author: "Ada Quill"}, false},
	}
	for _, c := range cases {
		if got := tagsName(tg, c.ev); got != c.want {
			t.Errorf("%+v: %v", c.ev, got)
		}
	}
}

func TestPartWidthIsAtLeastOneDigit(t *testing.T) {
	if PartWidth(-12) != 1 || PartWidth(0) != 1 || PartWidth(9) != 1 || PartWidth(10) != 2 {
		t.Fatal("width")
	}
}
