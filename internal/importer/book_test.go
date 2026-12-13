// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/booktag/booktagtest"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

const bookISBN = "9780306406157"

type bookEnv struct {
	*env
	books *books.Service
	units map[string]domain.BookUnit // "title/format"
	logs  *bytes.Buffer
	root  string
}

// bookEnv stores one author with Glass Rivers (an ebook edition with an
// ISBN) and Salt Engines, both wanted as ebook and audiobook.
func newBookEnv(t *testing.T, title string) *bookEnv {
	t.Helper()
	e := &bookEnv{env: newEnv(t), units: map[string]domain.BookUnit{}, logs: &bytes.Buffer{}}
	e.root = filepath.Join(filepath.Dir(e.lib), "books")
	if err := os.MkdirAll(e.root, 0o755); err != nil {
		t.Fatal(err)
	}
	both := []domain.BookUnit{{Format: domain.FormatEbook, Wanted: true, Monitored: true}, {Format: domain.FormatAudiobook, Wanted: true, Monitored: true}}
	repo := e.st.Books()
	a, _, err := repo.AddAuthor(ctx, domain.Author{OLID: "OL1A", Name: "Ada Quill", RootFolder: e.root, Path: filepath.Join(e.root, "Ada Quill"),
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksAll, Monitored: true},
		[]store.NewWork{{Work: domain.Work{OLID: "OL1W", Title: "Glass Rivers", FirstYear: 2001}, Units: both},
			{Work: domain.Work{OLID: "OL2W", Title: "Salt Engines", FirstYear: 2004}, Units: both}})
	if err != nil {
		t.Fatal(err)
	}
	works, _ := repo.Works(ctx, a.ID)
	for _, w := range works {
		units, _ := repo.Units(ctx, w.ID)
		for _, u := range units {
			e.units[w.Title+"/"+string(u.Format)] = u
		}
	}
	if _, err := repo.AddEdition(ctx, domain.Edition{WorkID: e.units["Glass Rivers/ebook"].WorkID, OLID: "OL1M", ISBN13: bookISBN, Format: domain.FormatEbook}); err != nil {
		t.Fatal(err)
	}
	e.books = books.New(books.Deps{Repo: repo, Files: e.st.Library(), Cache: e.st.Metadata(), Pub: e.rec})
	e.svc.d.Books = e.books
	e.svc.d.Log = slog.New(slog.NewTextHandler(e.logs, nil))
	e.q.title = title
	e.q.d.Kind, e.q.d.Title = domain.KindBook, title
	return e
}

func (e *bookEnv) grabbedFor(key string) domain.BookUnit {
	u := e.units[key]
	e.q.d.Links = []domain.DownloadLink{{Item: u.Ref(), Status: domain.LinkPending}}
	return u
}

func (e *bookEnv) unitFiles(t *testing.T, u domain.BookUnit) []domain.LibraryFile {
	t.Helper()
	files, err := e.st.Library().FilesOf(ctx, u.Ref())
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEbookWithItsISBNImportsAsOneNamedFile(t *testing.T) {
	title := "Ada Quill - Glass Rivers (2001) [EPUB]"
	e := newBookEnv(t, title)
	u := e.grabbedFor("Glass Rivers/ebook")
	src := filepath.Join(e.dl, title)
	booktagtest.EPUB(t, filepath.Join(src, "gr.epub"), booktagtest.Book{Title: "Glass Rivers", Author: "Ada Quill", ISBN: bookISBN})
	booktagtest.Plain(t, filepath.Join(src, "cover.jpg"))
	e.q.d.ContentPath = src
	e.completed(t, 7)
	o := e.q.outcomes[0]
	want := filepath.Join(e.root, "Ada Quill", "Glass Rivers (2001)", "Ada Quill - Glass Rivers.epub")
	if o.Status != domain.ImportImported || o.Items[0].Item != u.Ref() || len(o.Items[0].NewPaths) != 1 || o.Items[0].NewPaths[0] != want ||
		o.Items[0].Quality != "EPUB" || o.Items[0].Outcome != "imported" {
		t.Fatalf("%+v", o)
	}
	links, _ := e.st.Books().UnitFiles(ctx, u.ID)
	if len(links) != 1 || links[0].EditionID == 0 || links[0].Part != 0 {
		t.Fatalf("linked with its edition: %+v", links)
	}
	if f := e.unitFiles(t, u); len(f) != 1 || f[0].Quality != "ebook-epub" || f[0].Revision != 1 {
		t.Fatalf("%+v", f)
	}
	ev := e.rec.Of(domain.EvImportCompleted)
	if len(ev) != 1 || ev[0].Kind != domain.KindBook || ev[0].Items[0].Title != "Ada Quill - Glass Rivers (ebook)" {
		t.Fatalf("%+v", ev)
	}
	if !strings.Contains(e.logs.String(), `msg="import: book"`) || !strings.Contains(e.logs.String(), "confidence=1") {
		t.Fatalf("the import is logged: %s", e.logs.String())
	}
	// re-running the same download ends in the same state
	e.q.d.State = domain.StateImporting
	if err := e.svc.Import(ctx, 7); err != nil || e.q.outcomes[1].Status != domain.ImportImported || len(e.unitFiles(t, u)) != 1 ||
		e.q.outcomes[1].Items[0].Outcome != "imported" || len(e.q.outcomes[1].Items[0].ReplacedPaths) != 0 {
		t.Fatalf("idempotent: %v %+v", err, e.q.outcomes[1])
	}
	// the same quality again is no upgrade; a better one replaces the file
	e.q.d.ID, e.q.d.State = 8, domain.StateCompleted
	e.completed(t, 8)
	if o := e.q.outcomes[2]; o.Status != domain.ImportBlocked || o.ReasonCode != "not-upgrade" {
		t.Fatalf("%+v", o)
	}
}

func TestAnEbookUpgradeReplacesTheFile(t *testing.T) {
	title := "Ada Quill - Glass Rivers [PDF]"
	e := newBookEnv(t, title)
	u := e.grabbedFor("Glass Rivers/ebook")
	e.payload(t, map[string]string{"Glass Rivers.pdf": "pdf"})
	e.completed(t, 7)
	if o := e.q.outcomes[0]; o.Status != domain.ImportImported || o.Items[0].Quality != "PDF" {
		t.Fatalf("%+v", o)
	}
	e.q.title, e.q.d.Title = "Ada Quill - Glass Rivers [EPUB]", "Ada Quill - Glass Rivers [EPUB]"
	e.payload(t, map[string]string{"Glass Rivers.epub": "epub"})
	e.completed(t, 8)
	o := e.q.outcomes[1]
	if o.Status != domain.ImportImported || o.Items[0].Outcome != "upgraded" || len(o.Items[0].ReplacedPaths) != 1 {
		t.Fatalf("%+v", o)
	}
	if f := e.unitFiles(t, u); len(f) != 1 || f[0].Quality != "ebook-epub" {
		t.Fatalf("the old file is gone: %+v", f)
	}
}

func TestChapterFolderImportsAsOneOrderedAudiobook(t *testing.T) {
	title := "Ada Quill - Glass Rivers (Unabridged) [MP3]"
	e := newBookEnv(t, title)
	u := e.grabbedFor("Glass Rivers/audiobook")
	src := filepath.Join(e.dl, title)
	booktagtest.Chapters(t, src, booktagtest.Book{Title: "Chapter", Author: "Ada Quill", Album: "Glass Rivers"}, 30, true)
	e.q.d.ContentPath = src
	e.completed(t, 7)
	o := e.q.outcomes[0]
	if o.Status != domain.ImportImported || len(o.Items[0].NewPaths) != 30 {
		t.Fatalf("%+v", o)
	}
	dir := filepath.Join(e.root, "Ada Quill", "Glass Rivers (2001)")
	for i, name := range map[int]string{0: "Ada Quill - Glass Rivers - 01.mp3", 29: "Ada Quill - Glass Rivers - 30.mp3"} {
		if o.Items[0].NewPaths[i] != filepath.Join(dir, name) {
			t.Fatalf("part %d: %s", i+1, o.Items[0].NewPaths[i])
		}
	}
	links, _ := e.st.Books().UnitFiles(ctx, u.ID)
	if len(links) != 30 || links[0].Part != 1 || links[29].Part != 30 {
		t.Fatalf("%+v", links)
	}
}

func TestSingleM4BIsPartZero(t *testing.T) {
	title := "Ada Quill - Salt Engines [M4B]"
	e := newBookEnv(t, title)
	e.grabbedFor("Salt Engines/audiobook")
	e.payload(t, map[string]string{"Salt Engines.m4b": "audio"})
	e.completed(t, 7)
	o := e.q.outcomes[0]
	if o.Status != domain.ImportImported || filepath.Base(o.Items[0].NewPaths[0]) != "Ada Quill - Salt Engines.m4b" {
		t.Fatalf("%+v", o)
	}
}

func TestUnsureOrWrongBooksAreBlockedForTheOwner(t *testing.T) {
	title := "misc upload"
	e := newBookEnv(t, title)
	u := e.grabbedFor("Salt Engines/ebook")
	e.payload(t, map[string]string{"book.epub": "?"})
	e.completed(t, 7)
	o := e.q.outcomes[0]
	if o.Status != domain.ImportBlocked || o.ReasonCode != books.ReasonLowConfidence || len(e.unitFiles(t, u)) != 0 {
		t.Fatalf("%+v", o)
	}
	p, ok, _ := e.st.Books().Pending(ctx, 7)
	var files []books.PayloadFile
	if !ok || p.UnitID != u.ID || json.Unmarshal(p.Files, &files) != nil || len(files) != 1 || files[0].Rel != "misc upload/book.epub" {
		t.Fatalf("pending: %+v", p)
	}
	if len(e.rec.Of(domain.EvImportBlocked)) != 1 {
		t.Fatal("import.blocked is published")
	}
	// the ISBN of Glass Rivers in a download for Salt Engines is another book
	e.q.d.Title = "Ada Quill - Salt Engines"
	src := filepath.Join(e.dl, e.q.d.Title)
	booktagtest.EPUB(t, filepath.Join(src, "se.epub"), booktagtest.Book{Title: "Salt Engines", Author: "Ada Quill", ISBN: bookISBN})
	e.q.d.ContentPath = src
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.Status != domain.ImportBlocked || o.ReasonCode != books.ReasonDifferentBook {
		t.Fatalf("%+v", o)
	}
	// the owner assigns the first download by hand
	if err := e.st.Books().PutPending(ctx, store.PendingImport{DownloadID: 7, UnitID: u.ID, Reason: books.ReasonOwner,
		Candidates: []byte(`[{"editionId":0}]`), Files: []byte(`[{"rel":"misc upload/book.epub"}]`), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	e.q.d.Title = title
	e.q.d.ContentPath = filepath.Join(e.dl, title)
	e.completed(t, 7)
	if o := e.q.outcomes[2]; o.Status != domain.ImportImported || len(e.unitFiles(t, u)) != 1 {
		t.Fatalf("%+v", o)
	}
	if _, ok, _ := e.st.Books().Pending(ctx, 7); ok {
		t.Fatal("the pending import is cleared")
	}
}

func TestBookImportWithoutBooksOrLink(t *testing.T) {
	e := newBookEnv(t, "Ada Quill - Glass Rivers [EPUB]")
	e.payload(t, map[string]string{"gr.epub": "x"})
	e.q.d.Links = nil
	e.completed(t, 7)
	if o := e.q.outcomes[0]; o.Status != domain.ImportBlocked || o.ReasonCode != "no-match" {
		t.Fatalf("%+v", o)
	}
	e.grabbedFor("Glass Rivers/ebook")
	e.svc.d.Books = nil
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.Status != domain.ImportBlocked || !strings.Contains(o.Items[0].Reason, "books are disabled") {
		t.Fatalf("%+v", o)
	}
	e.svc.d.Books = e.books
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
	e.completed(t, 9)
	if len(e.q.outcomes) != 2 {
		t.Fatal("shadow mode imports nothing")
	}
}

func TestTheGrabbedReleaseTitleNamesTheBook(t *testing.T) {
	cases := []struct{ name, download, grabbed string }{
		{"the grab's title wins", "misc upload", "Ada Quill - Salt Engines (2004) [EPUB]"},
		{"no grab keeps the download's title", "Ada Quill - Salt Engines (2004) [EPUB]", ""},
	}
	for _, c := range cases {
		e := newBookEnv(t, c.download)
		e.q.title = c.grabbed
		e.grabbedFor("Salt Engines/ebook")
		// a folder name that says nothing, so only the title can name the book
		write(t, filepath.Join(e.dl, "misc", "book.epub"), "?")
		e.q.d.ContentPath = filepath.Join(e.dl, "misc")
		e.completed(t, 7)
		if o := e.q.outcomes[0]; o.Status != domain.ImportImported {
			t.Errorf("%s: %+v", c.name, o)
		}
	}
}

func TestATitleWithoutAFileTypeTakesTheFilesType(t *testing.T) {
	title := "Ada Quill - Glass Rivers"
	e := newBookEnv(t, title)
	e.grabbedFor("Glass Rivers/ebook")
	booktagtest.EPUB(t, filepath.Join(e.dl, title, "gr.epub"), booktagtest.Book{Title: "Glass Rivers", Author: "Ada Quill", ISBN: bookISBN})
	e.q.d.ContentPath = filepath.Join(e.dl, title)
	e.completed(t, 7)
	if o := e.q.outcomes[0]; o.Status != domain.ImportImported || o.Items[0].Quality != "EPUB" {
		t.Fatalf("%+v", o)
	}
}

func TestARerunKeepsWhatTheFirstRunPlaced(t *testing.T) {
	title := "Ada Quill - Glass Rivers [PDF]"
	e := newBookEnv(t, title)
	e.grabbedFor("Glass Rivers/ebook")
	e.payload(t, map[string]string{"Glass Rivers.pdf": "first"})
	e.completed(t, 7)
	dest := e.q.outcomes[0].Items[0].NewPaths[0]
	src := filepath.Join(e.dl, title, "Glass Rivers.pdf")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	write(t, src, "second")
	e.q.d.State = domain.StateImporting
	if err := e.svc.Import(ctx, 7); err != nil || e.q.outcomes[1].Status != domain.ImportImported {
		t.Fatalf("%v %+v", err, e.q.outcomes[1])
	}
	if body, err := os.ReadFile(dest); err != nil || string(body) != "first" {
		t.Fatalf("the placed file was redone: %q %v", body, err)
	}
}

func TestAnUpgradeToTheSameNameReplacesTheFileInPlace(t *testing.T) {
	title := "Ada Quill - Glass Rivers [EPUB]"
	e := newBookEnv(t, title)
	u := e.grabbedFor("Glass Rivers/ebook")
	dest := filepath.Join(e.root, "Ada Quill", "Glass Rivers (2001)", "Ada Quill - Glass Rivers.epub")
	write(t, dest, "old")
	if _, err := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: dest, Quality: "ebook-pdf", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	e.payload(t, map[string]string{"Glass Rivers.epub": "new"})
	e.completed(t, 7)
	if o := e.q.outcomes[0]; o.Status != domain.ImportImported || o.Items[0].NewPaths[0] != dest {
		t.Fatalf("%+v", o)
	}
	if body, err := os.ReadFile(dest); err != nil || string(body) != "new" {
		t.Fatalf("%q %v", body, err)
	}
}

func TestBookFilesKeepsTheFormatsSafeFiles(t *testing.T) {
	files := []File{{Rel: "a/book.epub"}, {Rel: "a/cover.jpg"}, {Rel: "a/trap.epub", Class: ClassExecutable}, {Rel: "a/book.m4b"}}
	got := bookFiles(files, domain.FormatEbook)
	if len(got) != 1 || got[0].Rel != "a/book.epub" {
		t.Fatalf("%+v", got)
	}
}

func TestLinkedUnit(t *testing.T) {
	movie := domain.DownloadLink{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 4}}
	book := domain.DownloadLink{Item: domain.ItemRef{Kind: domain.KindBook, ID: 9}}
	if id, ok := linkedUnit(store.StoredDownload{Links: []domain.DownloadLink{movie}}); id != 0 || ok {
		t.Errorf("no book: %d %v", id, ok)
	}
	if id, ok := linkedUnit(store.StoredDownload{Links: []domain.DownloadLink{movie, book}}); id != 9 || !ok {
		t.Errorf("book: %d %v", id, ok)
	}
}

var _ = context.Background
