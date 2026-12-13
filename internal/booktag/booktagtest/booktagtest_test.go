// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktagtest_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// opfOf is the package document inside an EPUB's bytes.
func opfOf(t *testing.T, epub []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(epub), int64(len(epub)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open("OEBPS/content.opf")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	body, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestEPUBIdentifierForms(t *testing.T) {
	const scheme, urn = `<dc:identifier opf:scheme="ISBN">`, `urn:isbn:`
	cases := []struct {
		name      string
		b         booktagtest.Book
		has, nope []string
	}{
		{"urn form", booktagtest.Book{ISBN: "9781861972712"}, []string{urn + "9781861972712"}, []string{scheme}},
		{"scheme form", booktagtest.Book{ISBN: "9781861972712", ISBNScheme: true}, []string{scheme + "9781861972712<"}, []string{urn}},
		{"no isbn", booktagtest.Book{ISBNScheme: true}, nil, []string{scheme, urn}},
	}
	for _, c := range cases {
		doc := opfOf(t, booktagtest.EPUBBytes(t, c.b, ""))
		for _, s := range c.has {
			if !strings.Contains(doc, s) {
				t.Errorf("%s: no %q in %s", c.name, s, doc)
			}
		}
		for _, s := range c.nope {
			if strings.Contains(doc, s) {
				t.Errorf("%s: unexpected %q in %s", c.name, s, doc)
			}
		}
	}
}

func TestMOBILayout(t *testing.T) {
	b := booktagtest.MOBIBytes(booktagtest.Book{Title: "Salt", ISBN: "0306406152"})
	if n := binary.BigEndian.Uint16(b[76:]); n != 1 {
		t.Errorf("records %d", n)
	}
	if off := binary.BigEndian.Uint32(b[78:]); off != 88 {
		t.Errorf("record 0 at %d", off)
	}
	if !bytes.Equal(b[82:88], make([]byte, 6)) {
		t.Errorf("record attributes and gap %v", b[82:88])
	}
	const exth = 88 + 16 + 232
	if string(b[exth:exth+4]) != "EXTH" || binary.BigEndian.Uint32(b[exth+4:]) != uint32(len(b)-exth) || binary.BigEndian.Uint32(b[exth+8:]) != 2 {
		t.Errorf("EXTH header %v (file %d bytes)", b[exth:exth+12], len(b))
	}
}

func TestMP3Layout(t *testing.T) {
	path := booktagtest.MP3(t, filepath.Join(t.TempDir(), "a.mp3"), booktagtest.Book{Title: "Salt", Author: "Ada Quill", Track: 2})
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:3]) != "ID3" || !bytes.Equal(b[3:6], []byte{3, 0, 0}) {
		t.Fatalf("ID3 header %v", b[:10])
	}
	frames := 0
	for off := 10; b[off] != 0; frames++ {
		size := int(binary.BigEndian.Uint32(b[off+4:]))
		if !bytes.Equal(b[off+8:off+10], []byte{0, 0}) {
			t.Errorf("frame %s flags %v", b[off:off+4], b[off+8:off+10])
		}
		off += 10 + size
	}
	if frames != 3 {
		t.Errorf("%d frames", frames)
	}
}
