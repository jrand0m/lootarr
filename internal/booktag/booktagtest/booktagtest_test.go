// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktagtest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jrand0m/lootarr/internal/booktag"
	"github.com/jrand0m/lootarr/internal/booktag/booktagtest"
)

func read(t *testing.T, path string) booktag.Evidence {
	t.Helper()
	e, err := booktag.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestWrittenBooksReadBack(t *testing.T) {
	dir := t.TempDir()
	glass := booktagtest.Book{Title: "Glass Rivers", Author: "Ada Quill", ISBN: "9781861972712", ASIN: "B000FA5KKA"}
	for _, b := range []booktagtest.Book{glass, {Title: "Glass Rivers", Author: "Ada Quill", ISBN: "9781861972712", ISBNScheme: true}} {
		e := read(t, booktagtest.EPUB(t, filepath.Join(dir, "deep", "a.epub"), b))
		if e.Title != "Glass Rivers" || e.Author != "Ada Quill" || len(e.ISBNs) != 1 || e.ISBNs[0] != "9781861972712" || e.ASIN != b.ASIN {
			t.Fatalf("epub %#v", e)
		}
	}
	if e := read(t, booktagtest.MOBI(t, filepath.Join(dir, "a.azw3"), glass)); e.Title != "Glass Rivers" || e.ASIN != glass.ASIN {
		t.Fatalf("mobi %#v", e)
	}
	audio := booktagtest.Book{Title: "Glass Rivers", Author: "Ada Quill", Album: "Glass Rivers", Disc: 1}
	if e := read(t, booktagtest.MP3(t, filepath.Join(dir, "a.mp3"), audio)); e.Album != "Glass Rivers" || e.Author != "Ada Quill" || e.Disc != 1 || e.Track != 0 {
		t.Fatalf("mp3 %#v", e)
	}
	tagged := booktagtest.Chapters(t, filepath.Join(dir, "tagged"), audio, 3, true)
	if len(tagged) != 3 || filepath.Base(tagged[2]) != "03.mp3" {
		t.Fatal(tagged)
	}
	if e := read(t, tagged[2]); e.Track != 3 || e.Title != "Glass Rivers 03" {
		t.Fatalf("tagged chapter %#v", e)
	}
	if e := read(t, booktagtest.Chapters(t, filepath.Join(dir, "bare"), audio, 2, false)[1]); e.Track != 0 || e.Title != "" || e.Album != "" {
		t.Fatalf("untagged chapter %#v", e)
	}
	if body, err := os.ReadFile(booktagtest.Plain(t, filepath.Join(dir, "a.pdf"))); err != nil || len(body) == 0 {
		t.Fatal(err)
	}
	if small, big := booktagtest.EPUBBytes(t, glass, ""), booktagtest.EPUBBytes(t, glass, "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"); len(big) <= len(small) {
		t.Fatal("padding grows the package document")
	}
}

// failing records a fatal stop instead of ending the test.
type failing struct {
	testing.TB
	failed bool
}

func (f *failing) Helper()               {}
func (f *failing) Fatal(...any)          { f.failed = true; panic(f) }
func (f *failing) Fatalf(string, ...any) { f.failed = true; panic(f) }

func TestWriteStopsOnAnUnwritablePath(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(file, "sub", "a.pdf"), filepath.Dir(file)} {
		f := &failing{TB: t}
		func() {
			defer func() { _ = recover() }()
			booktagtest.Plain(f, path)
		}()
		if !f.failed {
			t.Errorf("%s: no failure", path)
		}
	}
}
