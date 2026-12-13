// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktag

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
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

// zipOf builds an EPUB-like zip from name → body entries.
func zipOf(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readBytes(t *testing.T, name string, body []byte) Evidence {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, body, 0o644); err != nil {
		t.Fatal(err)
	}
	ev, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func TestEPUBWithoutAReadablePackageGivesNoEvidence(t *testing.T) {
	const opfBody = `<package><metadata><title>Glass Rivers</title></metadata></package>`
	cases := map[string]map[string]string{
		"no rootfile":      {"META-INF/container.xml": `<container><rootfiles></rootfiles></container>`, "content.opf": opfBody},
		"no container":     {"content.opf": opfBody},
		"missing package":  {"META-INF/container.xml": `<container><rootfiles><rootfile full-path="gone.opf"/></rootfiles></container>`},
		"broken container": {"META-INF/container.xml": `<container><rootfiles>`, "content.opf": opfBody},
	}
	for name, entries := range cases {
		if ev := readBytes(t, "book.epub", zipOf(t, entries)); ev.Source != "" || ev.Title != "" {
			t.Errorf("%s: %#v", name, ev)
		}
	}
}

func TestEPUBPackageAtTheSizeLimitIsRead(t *testing.T) {
	b := booktagtest.Book{Title: "Glass Rivers", ISBN: isbn}
	base := opfSize(t, booktagtest.EPUBBytes(t, b, ""))
	at := booktagtest.EPUBBytes(t, b, strings.Repeat("x", maxOPF-base))
	if n := opfSize(t, at); n != maxOPF {
		t.Fatalf("package document is %d bytes", n)
	}
	if ev := readBytes(t, "at.epub", at); ev.Title != "Glass Rivers" {
		t.Fatalf("at the limit: %#v", ev)
	}
}

func opfSize(t *testing.T, epub []byte) int {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(epub), int64(len(epub)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if f.Name == "OEBPS/content.opf" {
			return int(f.UncompressedSize64)
		}
	}
	t.Fatal("no package document")
	return 0
}

// mobiAt is a MOBI's bytes with the 4 bytes at off replaced.
func mobiAt(off int, v []byte) []byte {
	b := booktagtest.MOBIBytes(booktagtest.Book{Title: "Salt Engines", ISBN: isbn})
	copy(b[off:], v)
	return b
}

func TestDamagedMOBIHeadersGiveNoEvidence(t *testing.T) {
	const mobi = 78 + 8 + 2 + 16 // record 0 after the record list and gap, MOBI header after the PalmDOC one
	whole := booktagtest.MOBIBytes(booktagtest.Book{Title: "Salt Engines", ISBN: isbn})
	exth := mobi + int(binary.BigEndian.Uint32(whole[mobi+4:]))
	cases := map[string][]byte{
		"not MOBI":        mobiAt(mobi, []byte("NOPE")),
		"no EXTH flag":    mobiAt(mobi+0x70, []byte{0, 0, 0, 0}),
		"not EXTH":        mobiAt(exth, []byte("NOPE")),
		"cut in the flag": whole[:mobi+0x70+2],
	}
	if ev := readBytes(t, "whole.mobi", whole); ev.Title != "Salt Engines" {
		t.Fatalf("intact file: %#v", ev)
	}
	for name, body := range cases {
		if ev := readBytes(t, "book.mobi", body); ev.Title != "" || ev.Source != "" {
			t.Errorf("%s: %#v", name, ev)
		}
	}
}

// exthRecord is one EXTH record whose length field says l.
func exthRecord(typ uint32, l int, v string) []byte {
	rec := binary.BigEndian.AppendUint32(nil, typ)
	rec = binary.BigEndian.AppendUint32(rec, uint32(l))
	return append(rec, v...)
}

func TestEXTHRecords(t *testing.T) {
	cases := []struct {
		name  string
		recs  [][]byte
		title string
	}{
		{"empty value is skipped", [][]byte{exthRecord(exthAuthor, 8, ""), exthRecord(exthTitle, 12, "Salt")}, "Salt"},
		{"too short a length stops", [][]byte{exthRecord(exthAuthor, 4, ""), exthRecord(exthTitle, 12, "Salt")}, ""},
		{"a length past the end stops", [][]byte{exthRecord(exthTitle, 64, "Salt")}, ""},
	}
	for _, c := range cases {
		buf := bytes.Join(c.recs, nil)
		if ev := exthEvidence(buf, 0, len(c.recs)); ev.Title != c.title || ev.Source != SourceMOBI {
			t.Errorf("%s: %#v", c.name, ev)
		}
	}
}

func TestFits(t *testing.T) {
	buf := []byte{1, 2}
	cases := []struct {
		off, n int
		want   bool
	}{{0, 2, true}, {0, 0, true}, {2, 0, true}, {1, 2, false}, {-1, 1, false}, {0, -1, false}, {3, 0, false}}
	for _, c := range cases {
		if got := fits(buf, c.off, c.n); got != c.want {
			t.Errorf("fits(%d, %d) = %v", c.off, c.n, got)
		}
	}
}
