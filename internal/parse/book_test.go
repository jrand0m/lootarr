// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package parse

import (
	"strconv"
	"testing"
)

func bookSummary(b BookRelease) map[string]string {
	m := map[string]string{"author": b.Author, "title": b.Title, "family": string(b.Family.Value),
		"container": string(b.Container.Value), "isbn": b.ISBN.Value}
	if b.Year.Known {
		m["year"] = strconv.Itoa(b.Year.Value)
	}
	if b.Bitrate.Known {
		m["bitrate"] = strconv.Itoa(b.Bitrate.Value)
	}
	if b.Retail {
		m["retail"] = "true"
	}
	if b.Collection {
		m["collection"] = "true"
	}
	return m
}

var bookFields = []string{"author", "title", "year", "container", "family", "bitrate", "isbn", "retail", "collection"}

// TestBookCorpus parses every invented book title and requires every
// field; titles of other kinds keep their family unknown.
func TestBookCorpus(t *testing.T) {
	lines := loadCorpus(t, "books.txt")
	if len(lines) < 120 {
		t.Fatalf("corpus has %d titles, want >= 120", len(lines))
	}
	for _, want := range lines {
		got := bookSummary(ParseBook(want["t"]))
		fields := bookFields
		if want["other"] == "true" {
			fields = []string{"family", "bitrate"}
		}
		for _, f := range fields {
			if got[f] != want[f] {
				t.Errorf("%q: %s = %q, want %q", want["t"], f, got[f], want[f])
			}
		}
	}
}

func TestBookUnknownsAndFamilies(t *testing.T) {
	b := ParseBook("Just A Title")
	if b.Family.Known || b.Container.Known || b.Year.Known || b.ISBN.Known || b.Author != "" || b.Title != "Just A Title" {
		t.Fatalf("%+v", b)
	}
	for title, fam := range map[string]BookFamily{
		"Ada Quill - Glass Rivers [AAC]":                   "",
		"Ada Quill - Glass Rivers abridged [M4A]":          BookAudiobook,
		"Ada Quill - Glass Rivers (e-book)":                BookEbook,
		"Ada Quill - Glass Rivers [M4A] audio book":        BookAudiobook,
		"Ada Quill - Glass Rivers [M4A]":                   "",
		"Ada Quill - Glass Rivers Complete Works [EPUB]":   BookEbook,
		"Ada_Quill-Glass_Rivers-2001-RETAIL-EPUB-eBook-GR": BookEbook,
	} {
		if got := ParseBook(title).Family.Value; got != fam {
			t.Errorf("%q: %q, want %q", title, got, fam)
		}
	}
	if c := ParseBook("Ada Quill - Glass Rivers [M4A]").Container.Value; c != ContainerM4B {
		t.Errorf("m4a is the m4b container: %q", c)
	}
	if !ParseBook("Ada Quill - Glass Rivers Complete Works [EPUB]").Collection {
		t.Error("complete works is a collection")
	}
	if b := ParseBook("Ada_Quill-Glass_Rivers-2001-RETAIL-EPUB-eBook-GR"); b.Author != "Ada Quill" || b.Title != "Glass Rivers" || b.Group.Value != "GR" {
		t.Errorf("scene title: %+v", b)
	}
}

func TestISBN(t *testing.T) {
	for in, want := range map[string]string{
		"9780306406157": "9780306406157", "978-0-306-40615-7": "9780306406157", "0306406152": "0306406152",
		"0-8044-2957-x": "080442957X", "9780306406158": "", "0306406153": "", "12345": "", "97803064061X7": "",
	} {
		got, ok := ValidISBN(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", in, got, ok, want)
		}
	}
	if ISBN13("0306406152") != "9780306406157" || ISBN13("9780306406157") != "9780306406157" || ISBN13("x") != "" {
		t.Fatal("isbn 13")
	}
}

func TestISBNRejectsLettersAnywhereButTheTenthCheckDigit(t *testing.T) {
	// Each letter here would make the checksum add up if it were read as a digit.
	for _, in := range []string{"978030640615A", "F306406152"} {
		if got, ok := ValidISBN(in); ok {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := ISBN13("080442957X"); got != "9780804429573" {
		t.Errorf("isbn 13 of 080442957X: %q", got)
	}
}

func TestBookTitleDropsTheISBN(t *testing.T) {
	b := ParseBook("Ada Quill - Glass Rivers 9780306406157 [EPUB]")
	if b.Title != "Glass Rivers" || b.ISBN.Value != "9780306406157" {
		t.Fatalf("%+v", b)
	}
}

func TestSceneTitleGroups(t *testing.T) {
	cases := []struct{ title, author, work, group string }{
		{"Ada_Quill-Glass_Rivers-GR", "Ada Quill", "Glass Rivers", "GR"},
		{"Ada_Quill_Glass_Rivers-GR", "Ada Quill Glass Rivers", "GR", ""},
	}
	for _, c := range cases {
		b := ParseBook(c.title)
		if b.Author != c.author || b.Title != c.work || b.Group.Value != c.group {
			t.Errorf("%q: %q %q %q", c.title, b.Author, b.Title, b.Group.Value)
		}
	}
}

func TestCutAt(t *testing.T) {
	for in, want := range map[string]string{"1984 Rising": "1984 Rising", "#1984 Rising": "#", "Glass 1984": "Glass ", "Glass": "Glass"} {
		if got := cutAt(in, bookYearRe); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
