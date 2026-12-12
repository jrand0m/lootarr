// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/booktag/booktagtest"
)

const isbn = "9780306406157"

func TestEPUB(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]booktagtest.Book{
		"urn.epub":    {Title: "Glass Rivers", Author: "Ada Quill", ISBN: isbn},
		"scheme.epub": {Title: "Glass Rivers", Author: "Ada Quill", ISBN: "0-306-40615-2", ISBNScheme: true, ASIN: "B00TEST123"},
	}
	for name, b := range cases {
		ev, err := Read(booktagtest.EPUB(t, filepath.Join(dir, name), b))
		if err != nil || ev.Title != "Glass Rivers" || ev.Author != "Ada Quill" || len(ev.ISBNs) != 1 || ev.ISBNs[0] != isbn || ev.Source != SourceEPUB {
			t.Errorf("%s: %#v %v", name, ev, err)
		}
		if name == "scheme.epub" && ev.ASIN != "B00TEST123" {
			t.Errorf("asin: %#v", ev)
		}
	}
}

func TestBrokenOrHugeFilesGiveNoEvidence(t *testing.T) {
	dir := t.TempDir()
	huge := booktagtest.EPUBBytes(t, booktagtest.Book{Title: "Big", ISBN: isbn}, strings.Repeat("x", maxOPF+1))
	files := map[string][]byte{"huge.epub": huge, "broken.epub": []byte("PK not a zip"), "short.mobi": []byte("tiny"),
		"truncated.azw3": booktagtest.MOBIBytes(booktagtest.Book{Title: "Cut", ISBN: isbn})[:120]}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		if ev, err := Read(p); err != nil || ev.Title != "" || len(ev.ISBNs) != 0 {
			t.Errorf("%s: %#v %v", name, ev, err)
		}
	}
	if _, err := Read(filepath.Join(dir, "missing.epub")); err == nil {
		t.Error("a missing file is an error")
	}
}

func TestMOBI(t *testing.T) {
	for _, name := range []string{"book.mobi", "book.azw3"} {
		p := booktagtest.MOBI(t, filepath.Join(t.TempDir(), name), booktagtest.Book{Title: "Salt Engines", Author: "Ada Quill", ISBN: "0306406152", ASIN: "B00TEST999"})
		ev, err := Read(p)
		if err != nil || ev.Title != "Salt Engines" || ev.Author != "Ada Quill" || ev.ISBNs[0] != isbn || ev.ASIN != "B00TEST999" || ev.Source != SourceMOBI {
			t.Errorf("%s: %#v %v", name, ev, err)
		}
	}
}

func TestAudioAndOtherFiles(t *testing.T) {
	dir := t.TempDir()
	p := booktagtest.MP3(t, filepath.Join(dir, "07.mp3"), booktagtest.Book{Title: "Chapter 7", Author: "Ada Quill", Album: "Glass Rivers", Track: 7, Disc: 2})
	ev, err := Read(p)
	if err != nil || ev.Title != "Chapter 7" || ev.Author != "Ada Quill" || ev.Album != "Glass Rivers" || ev.Track != 7 || ev.Disc != 2 || ev.Source != SourceAudio {
		t.Fatalf("%#v %v", ev, err)
	}
	for _, name := range []string{"book.pdf", "book.m4b", "notes.txt"} {
		if ev, err := Read(booktagtest.Plain(t, filepath.Join(dir, name))); err != nil || ev.Title != "" || len(ev.ISBNs) != 0 {
			t.Errorf("%s: names only: %#v %v", name, ev, err)
		}
	}
}

func TestValidISBNsOnly(t *testing.T) {
	if got := isbns("urn:isbn:9780306406158", "9780306406157", "isbn 0-306-40615-2", "uuid:1234", "ISBN: 0306406152"); len(got) != 1 || got[0] != isbn {
		t.Fatalf("%#v", got)
	}
}
