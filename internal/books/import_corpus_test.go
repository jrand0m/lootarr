// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/booktag"
	"github.com/jrand0m/lootarr/internal/booktag/booktagtest"
	"github.com/jrand0m/lootarr/internal/domain"
)

// corpusWorks is an invented library: one author, ten works, each with an
// ebook edition ISBN.
var corpusWorks = []string{"Glass Rivers", "Salt Engines", "Iron Hills", "Lantern Bay", "The Quiet Orchard", "Copper Sky",
	"Night Ferries", "Paper Wolves", "Amber Station", "Winter Ledger"}

// corpusISBN is an invented valid ISBN-13 per work.
func corpusISBN(i int) string {
	body := fmt.Sprintf("978100000%03d", i)
	sum := 0
	for j, r := range body {
		sum += int(r-'0') * (1 + 2*(j%2))
	}
	return body + fmt.Sprint((10-sum%10)%10)
}

// payload is one generated download: the work it was grabbed for, its
// name, and the files written into its folder; wrong marks a payload that
// holds another book.
type payload struct {
	work   int
	format domain.BookFormat
	name   string
	write  func(t *testing.T, dir string)
	wrong  bool
}

func corpus() []payload {
	var out []payload
	author := "Ada Quill"
	book := func(i int) booktagtest.Book { return booktagtest.Book{Title: corpusWorks[i%10], Author: author} }
	for i := range 10 { // EPUB with the work's ISBN under an unhelpful name
		out = append(out, payload{i % 10, domain.FormatEbook, fmt.Sprintf("upload %d", i), func(t *testing.T, dir string) {
			b := book(i)
			b.ISBN = corpusISBN(i % 10)
			booktagtest.EPUB(t, filepath.Join(dir, "book.epub"), b)
		}, false})
	}
	for i := range 8 { // EPUB without an ISBN, tagged
		out = append(out, payload{i, domain.FormatEbook, "x", func(t *testing.T, dir string) {
			booktagtest.EPUB(t, filepath.Join(dir, "b.epub"), book(i))
		}, false})
	}
	for i := range 7 { // PDF known by its release name
		out = append(out, payload{i, domain.FormatEbook, author + " - " + corpusWorks[i] + " (2001) [PDF]", func(t *testing.T, dir string) {
			booktagtest.Plain(t, filepath.Join(dir, "scan.pdf"))
		}, false})
	}
	for i := range 7 { // MOBI with EXTH tags
		out = append(out, payload{i + 3, domain.FormatEbook, "y", func(t *testing.T, dir string) {
			booktagtest.MOBI(t, filepath.Join(dir, "b.mobi"), book(i+3))
		}, false})
	}
	for i := range 7 { // a single M4B known by its release name
		out = append(out, payload{i, domain.FormatAudiobook, corpusWorks[i] + " by " + author + " (Unabridged) [M4B]", func(t *testing.T, dir string) {
			booktagtest.Plain(t, filepath.Join(dir, "book.m4b"))
		}, false})
	}
	for i := range 6 { // MP3 chapter sets tagged with the book, two discs for half of them
		out = append(out, payload{i + 4, domain.FormatAudiobook, "z", func(t *testing.T, dir string) {
			b := book(i + 4)
			b.Album, b.Title = b.Title, "Chapter"
			booktagtest.Chapters(t, filepath.Join(dir, "CD1"), b, 3, true)
			if i%2 == 0 {
				b.Disc = 2
				booktagtest.Chapters(t, filepath.Join(dir, "CD2"), b, 3, true)
			}
		}, false})
	}
	for i := range 2 { // mislabeled: nothing names the book
		out = append(out, payload{i, domain.FormatEbook, "new release", func(t *testing.T, dir string) {
			booktagtest.Plain(t, filepath.Join(dir, "file.pdf"))
		}, false})
	}
	for i := range 3 { // another author's book, or another work's ISBN
		out = append(out, payload{i, domain.FormatEbook, "Bea Stone - Harbour Lights [EPUB]", func(t *testing.T, dir string) {
			b := booktagtest.Book{Title: "Harbour Lights", Author: "Bea Stone"}
			if i == 2 {
				b = book(5)
				b.ISBN = corpusISBN(5)
			}
			booktagtest.EPUB(t, filepath.Join(dir, "b.epub"), b)
		}, true})
	}
	return out
}

// scan reads a generated payload the way the importer does.
func scan(t *testing.T, dir string) []PayloadFile {
	t.Helper()
	var out []PayloadFile
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ev, _ := booktag.Read(p)
		rel, _ := filepath.Rel(filepath.Dir(dir), p)
		out = append(out, PayloadFile{Rel: rel, Evidence: ev})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImportCorpus(t *testing.T) {
	a := domain.Author{Name: "Ada Quill"}
	byISBN := map[string]int64{}
	for i := range corpusWorks {
		byISBN[corpusISBN(i)] = int64(i + 1)
	}
	list := corpus()
	if len(list) != 50 {
		t.Fatalf("the corpus has 50 payloads, not %d", len(list))
	}
	auto, wrongWork := 0, 0
	for n, p := range list {
		dir := filepath.Join(t.TempDir(), fmt.Sprintf("payload %02d", n))
		p.write(t, dir)
		w := domain.Work{ID: int64(p.work + 1), Title: corpusWorks[p.work]}
		target := ImportTarget{Author: a, Work: w, Unit: domain.BookUnit{ID: w.ID, WorkID: w.ID, Format: p.format}, Name: p.name,
			Editions:  []domain.Edition{{ID: w.ID, WorkID: w.ID, ISBN13: corpusISBN(p.work), Format: domain.FormatEbook}},
			OtherWork: func(isbn string) (int64, bool) { id, ok := byISBN[isbn]; return id, ok }}
		m := MatchPayload(target, scan(t, dir))
		switch {
		case m.Accepted() && p.wrong:
			wrongWork++
			t.Errorf("payload %d (%s) imported to the wrong work: %+v", n, p.name, m)
		case m.Accepted():
			auto++
		case m.Reason == "":
			t.Errorf("payload %d blocked without a reason", n)
		case !p.wrong:
			t.Logf("payload %d blocked: %s (%s)", n, m.Reason, strings.TrimSpace(p.name))
		}
	}
	if auto < 45 || wrongWork != 0 {
		t.Fatalf("%d of 50 imported on their own (45 needed), %d to a wrong work", auto, wrongWork)
	}
}
