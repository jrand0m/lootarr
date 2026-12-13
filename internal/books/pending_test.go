// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

var ctx = context.Background()

// blocked keeps a low-confidence import of two MP3 parts for Glass Rivers'
// audiobook and answers the units of the author.
func (f *fixture) blocked(t *testing.T) (domain.Author, map[string]domain.BookUnit) {
	t.Helper()
	a := f.add(t, AddAuthorRequest{Formats: []string{"ebook", "audiobook"}})
	units := f.unitsByTitle(t, a.ID)
	m := Match{Reason: ReasonLowConfidence, Confidence: 0.3, Files: []PayloadFile{{Rel: "dl/02.mp3", Size: 2}, {Rel: "dl/01.mp3", Size: 1}}}
	if err := f.svc.Block(context.Background(), 7, units["Glass Rivers/audiobook"].ID, m); err != nil {
		t.Fatal(err)
	}
	return a, units
}

func TestPendingImportAnswersItsCandidates(t *testing.T) {
	f := newFixture(t)
	a, units := f.blocked(t)
	p, err := f.svc.Pending(ctx, 7)
	if err != nil || p.Author.ID != a.ID || p.Unit.ID != units["Glass Rivers/audiobook"].ID || p.Work.Title != "Glass Rivers" ||
		p.Reason != ReasonLowConfidence || len(p.Files) != 2 || len(p.Candidates) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := f.svc.Pending(ctx, 8); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := f.svc.Block(ctx, 9, p.Unit.ID, Match{Reason: ReasonDifferentBook, EditionID: 3, Confidence: 0.2, Evidence: EvidenceISBN}); err != nil {
		t.Fatal(err)
	}
	if p, _ := f.svc.Pending(ctx, 9); len(p.Candidates) != 1 || p.Candidates[0].EditionID != 3 || p.Candidates[0].Evidence != EvidenceISBN {
		t.Fatalf("%+v", p)
	}
}

func TestAssignImportsWithTheOwnersChoice(t *testing.T) {
	f := newFixture(t)
	_, units := f.blocked(t)
	if _, err := f.svc.Assign(ctx, 7, AssignRequest{UnitID: units["Salt Engines/audiobook"].ID, Order: []string{"dl/01.mp3", "dl/02.mp3"}}); err == nil {
		t.Fatal("without an importer the assignment is refused")
	}
	var ran int64
	f.svc.d.Import = func(_ context.Context, id int64) (domain.ImportOutcome, error) {
		ran = id
		return domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}, nil
	}
	salt := units["Salt Engines/audiobook"]
	o, err := f.svc.Assign(ctx, 7, AssignRequest{UnitID: salt.ID, Order: []string{"dl/01.mp3", "dl/02.mp3"}})
	if err != nil || ran != 7 || o.Status != domain.ImportImported {
		t.Fatalf("%v %d %+v", err, ran, o)
	}
	as, ok, err := f.svc.Assignment(ctx, 7)
	if err != nil || !ok || as.UnitID != salt.ID || len(as.Order) != 2 || as.Order[0] != "dl/01.mp3" {
		t.Fatalf("the importer reads the choice: %+v %v %v", as, ok, err)
	}
}

func TestAssignRefusesAnotherAuthorAnEditionOfAnotherWorkAndABadOrder(t *testing.T) {
	f := newFixture(t)
	_, units := f.blocked(t)
	f.svc.d.Import = func(context.Context, int64) (domain.ImportOutcome, error) { return domain.ImportOutcome{}, nil }
	other, _, err := f.st.Books().AddAuthor(ctx, domain.Author{OLID: "OL9A", Name: "Bea Stone", RootFolder: f.root, Path: f.root + "/Bea Stone",
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksNone},
		[]store.NewWork{{Work: domain.Work{OLID: "OL9W", Title: "Harbour Lights"}, Units: []domain.BookUnit{{Format: domain.FormatAudiobook}}}})
	if err != nil {
		t.Fatal(err)
	}
	theirs := f.unitsByTitle(t, other.ID)["Harbour Lights/audiobook"]
	glass := units["Glass Rivers/audiobook"]
	ed, err := f.st.Books().AddEdition(ctx, domain.Edition{WorkID: glass.WorkID, Local: true, Format: domain.FormatAudiobook})
	if err != nil {
		t.Fatal(err)
	}
	eds := []domain.Edition{ed}
	ok := []string{"dl/02.mp3", "dl/01.mp3"}
	for name, c := range map[string]struct {
		req   AssignRequest
		field string
	}{
		"another author":    {AssignRequest{UnitID: theirs.ID, Order: ok}, "unitId"},
		"no such unit":      {AssignRequest{UnitID: 999, Order: ok}, "unitId"},
		"another work":      {AssignRequest{UnitID: units["Salt Engines/audiobook"].ID, EditionID: eds[0].ID, Order: ok}, "editionId"},
		"missing a file":    {AssignRequest{UnitID: glass.ID, Order: []string{"dl/01.mp3"}}, "order"},
		"a file twice":      {AssignRequest{UnitID: glass.ID, Order: []string{"dl/01.mp3", "dl/01.mp3"}}, "order"},
		"a stranger":        {AssignRequest{UnitID: glass.ID, Order: []string{"dl/01.mp3", "dl/03.mp3"}}, "order"},
		"the wrong format":  {AssignRequest{UnitID: units["Glass Rivers/ebook"].ID, Order: ok}, "order"},
		"an empty ordering": {AssignRequest{UnitID: glass.ID}, "order"},
	} {
		var fe FieldError
		if _, err := f.svc.Assign(ctx, 7, c.req); !errors.As(err, &fe) || fe.Field != c.field {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.svc.Assign(ctx, 7, AssignRequest{UnitID: glass.ID, EditionID: eds[0].ID, Order: ok}); err != nil {
		t.Fatalf("an edition of the work: %v", err)
	}
	if _, err := f.svc.Assign(ctx, 8, AssignRequest{UnitID: glass.ID, Order: ok}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestRenamePreviewListsMovesWithoutTouchingDisk(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Formats: []string{"audiobook"}})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/audiobook"]
	var links []domain.BookFile
	for i, name := range []string{"one.mp3", "two.mp3"} {
		p := filepath.Join(a.Path, "old", name)
		lf, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: p, Quality: "audiobook-mp3"})
		if err != nil {
			t.Fatal(err)
		}
		links = append(links, domain.BookFile{FileID: lf.ID, Part: i + 1})
	}
	if err := f.svc.FileUnit(ctx, 1, u.ID, links); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.RenamePreview(ctx, a.ID)
	want := filepath.Join(a.Path, "Glass Rivers (2001)", "Ada Quill - Glass Rivers - 2.mp3")
	if err != nil || len(got) != 2 || got[1].From != filepath.Join(a.Path, "old", "two.mp3") || got[1].To != want {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := os.Stat(filepath.Dir(want)); !os.IsNotExist(err) {
		t.Fatal("the preview changes nothing on disk")
	}
	if _, err := f.svc.RenamePreview(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestImportAndRenameRoutes(t *testing.T) {
	f := newFixture(t)
	a, units := f.blocked(t)
	f.svc.d.Import = func(_ context.Context, id int64) (domain.ImportOutcome, error) {
		return domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}, nil
	}
	srv := f.serve(t, nil)
	if st, body := call(t, srv, "GET", "/api/v1/books/imports/7", ""); st != 200 || body["reason"] != ReasonLowConfidence || len(body["files"].([]any)) != 2 {
		t.Fatalf("%d %v", st, body)
	}
	for _, path := range []string{"/api/v1/books/imports/8", "/api/v1/books/imports/x"} {
		if st, _ := call(t, srv, "GET", path, ""); st != 404 && st != 400 {
			t.Fatalf("%s: %d", path, st)
		}
	}
	glass := strconv.FormatInt(units["Glass Rivers/audiobook"].ID, 10)
	if st, body := call(t, srv, "POST", "/api/v1/books/imports/7", `{"unitId":`+glass+`,"order":["dl/01.mp3"]}`); st != 400 || code(body) != "invalid" {
		t.Fatalf("%d %v", st, body)
	}
	if st, body := call(t, srv, "POST", "/api/v1/books/imports/7", `{"unitId":`+glass+`,"order":["dl/01.mp3","dl/02.mp3"]}`); st != 200 || body["status"] != "imported" {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ := call(t, srv, "POST", "/api/v1/books/imports/0", `{}`); st != 400 {
		t.Fatal(st)
	}
	if st, body := call(t, srv, "GET", "/api/v1/books/authors/"+strconv.FormatInt(a.ID, 10)+"/rename", ""); st != 200 || body["raw"] != "[]\n" {
		t.Fatalf("%d %v", st, body)
	}
}

func TestAssignmentAnswersOnlyTheOwnersChoice(t *testing.T) {
	f := newFixture(t)
	_, units := f.blocked(t)
	if _, ok, err := f.svc.Assignment(ctx, 7); err != nil || ok {
		t.Fatalf("a blocked import is no choice: %v %v", ok, err)
	}
	f.svc.d.Import = func(context.Context, int64) (domain.ImportOutcome, error) { return domain.ImportOutcome{}, nil }
	glass := units["Glass Rivers/audiobook"]
	ed, err := f.st.Books().AddEdition(ctx, domain.Edition{WorkID: glass.WorkID, Local: true, Format: domain.FormatAudiobook})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Assign(ctx, 7, AssignRequest{UnitID: glass.ID, EditionID: ed.ID, Order: []string{"dl/01.mp3", "dl/02.mp3"}}); err != nil {
		t.Fatal(err)
	}
	if as, ok, err := f.svc.Assignment(ctx, 7); err != nil || !ok || as.EditionID != ed.ID {
		t.Fatalf("%+v %v %v", as, ok, err)
	}
	if p, _ := f.svc.Pending(ctx, 7); len(p.Candidates) != 1 || p.Candidates[0].Score != 1 || p.Candidates[0].EditionID != ed.ID {
		t.Fatalf("the owner's pick scores 1: %+v", p.Candidates)
	}
	if err := f.st.Books().PutPending(ctx, store.PendingImport{DownloadID: 8, UnitID: glass.ID, Reason: ReasonOwner, Candidates: []byte("[]"),
		Files: []byte("[]")}); err != nil {
		t.Fatal(err)
	}
	if as, ok, err := f.svc.Assignment(ctx, 8); err != nil || !ok || as.EditionID != 0 {
		t.Fatalf("no edition picked: %+v %v %v", as, ok, err)
	}
}

func TestBlockKeepsEvidenceWithoutAnEdition(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	if err := f.svc.Block(ctx, 9, u.ID, Match{Reason: ReasonLowConfidence, Evidence: EvidenceISBN}); err != nil {
		t.Fatal(err)
	}
	if p, _ := f.svc.Pending(ctx, 9); len(p.Candidates) != 1 || p.Candidates[0].Evidence != EvidenceISBN {
		t.Fatalf("%+v", p.Candidates)
	}
}

func TestFileUnitClearsTheBlockedImport(t *testing.T) {
	f := newFixture(t)
	_, units := f.blocked(t)
	if err := f.svc.FileUnit(ctx, 7, units["Glass Rivers/audiobook"].ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Pending(ctx, 7); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestFilePathNumbersPartsFromOne(t *testing.T) {
	f := newFixture(t)
	tg := ImportTarget{Author: domain.Author{Name: "Ada Quill", Path: "/b/Ada Quill"}, Work: domain.Work{Title: "Glass Rivers", FirstYear: 2001},
		Unit: domain.BookUnit{Format: domain.FormatAudiobook}}
	if p := f.svc.FilePath(tg, 1, 2, ".mp3", "x.mp3"); filepath.Base(p) != "Ada Quill - Glass Rivers - 1.mp3" {
		t.Fatal(p)
	}
	if p := f.svc.FilePath(tg, 0, 1, ".mp3", "x.mp3"); filepath.Base(p) != "Ada Quill - Glass Rivers.mp3" {
		t.Fatal(p)
	}
}

func TestCheckOrderNeedsAtLeastOneFile(t *testing.T) {
	if _, err := checkOrder(nil, domain.FormatEbook, nil); err == nil {
		t.Fatal("nothing to import")
	}
	files := []PayloadFile{{Rel: "dl/a.epub"}}
	if got, err := checkOrder(files, domain.FormatEbook, []string{"dl/a.epub"}); err != nil || len(got) != 1 {
		t.Fatalf("one file: %+v %v", got, err)
	}
}

func TestRenamePreviewSkipsFilesInPlace(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Formats: []string{"ebook", "audiobook"}})
	us := f.unitsByTitle(t, a.ID)
	w, _, _ := f.st.Books().Work(ctx, us["Glass Rivers/ebook"].WorkID)
	place := FilePath(a, w, us["Glass Rivers/audiobook"], 0, 1, ".m4b", "x.m4b", f.svc.d.Naming())
	for unit, path := range map[string]string{"Glass Rivers/ebook": filepath.Join(a.Path, "old.epub"), "Glass Rivers/audiobook": place} {
		u := us[unit]
		lf, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: path, Quality: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.FileUnit(ctx, 1, u.ID, []domain.BookFile{{FileID: lf.ID}}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.svc.RenamePreview(ctx, a.ID)
	if err != nil || len(got) != 1 || got[0].From != filepath.Join(a.Path, "old.epub") {
		t.Fatalf("%+v %v", got, err)
	}
}
