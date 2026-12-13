// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

var bookDay = time.Date(2021, 5, 1, 0, 0, 0, 0, time.UTC)

func bookAuthor(olid string) domain.Author {
	return domain.Author{OLID: olid, Name: "Ada Quill", SortName: "Quill, Ada", RootFolder: "/b", Path: "/b/Ada Quill",
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksAll,
		Monitored: true, Tags: []string{"t"}, AddedAt: bookDay}
}

func ebookUnit(monitored bool) domain.BookUnit {
	return domain.BookUnit{Format: domain.FormatEbook, Wanted: true, Monitored: monitored}
}

func addBookAuthor(t *testing.T, r Books) (domain.Author, []domain.Work) {
	t.Helper()
	ctx := context.Background()
	past := bookDay.AddDate(-1, 0, 0)
	works := []NewWork{
		{Work: domain.Work{OLID: "OL1W", Title: "Glass Rivers", FirstYear: 2001, PublishDate: &past, Languages: []string{"eng"}, Pages: 300},
			Units: []domain.BookUnit{ebookUnit(true), {Format: domain.FormatAudiobook, Wanted: true}}},
		{Work: domain.Work{OLID: "OL2W", Title: "Salt Engines", FirstYear: 1999}, Units: []domain.BookUnit{ebookUnit(false)}},
	}
	a, created, err := r.AddAuthor(ctx, bookAuthor("OL1A"), works)
	must(t, err)
	if !created || a.ID == 0 || a.Tags[0] != "t" || a.NewWorks != domain.NewWorksAll {
		t.Fatalf("%+v %v", a, created)
	}
	ws, err := r.Works(ctx, a.ID)
	must(t, err)
	return a, ws
}

func TestBooksAddAuthorWithWorksAndUnits(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	a, ws := addBookAuthor(t, r)
	if len(ws) != 2 || ws[0].Title != "Salt Engines" || ws[1].Languages[0] != "eng" || ws[1].PublishDate == nil {
		t.Fatalf("works by year: %+v", ws)
	}
	again, created, err := r.AddAuthor(ctx, bookAuthor("OL1A"), nil)
	if err != nil || created || again.ID != a.ID {
		t.Fatalf("known ol id must return the stored author: %+v %v %v", again, created, err)
	}
	units, err := r.Units(ctx, ws[1].ID)
	must(t, err)
	if len(units) != 2 || units[0].Format != domain.FormatEbook || !units[0].Monitored || units[1].Monitored {
		t.Fatalf("units: %+v", units)
	}
	byOL, ok, err := r.AuthorByOLID(ctx, "OL1A")
	if err != nil || !ok || byOL.ID != a.ID {
		t.Fatal("by ol id")
	}
	if _, ok, _ := r.Author(ctx, 999); ok {
		t.Fatal("unknown author")
	}
	w, ok, err := r.WorkByOLID(ctx, "OL2W")
	if err != nil || !ok || w.Title != "Salt Engines" {
		t.Fatalf("work by ol id %+v", w)
	}
}

func TestBooksWorkIndexes(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	a, _ := addBookAuthor(t, r)
	for range 2 {
		if _, err := r.AddLocalWork(ctx, NewWork{Work: domain.Work{AuthorID: a.ID, Local: true, Title: "Notes"}}); err != nil {
			t.Fatalf("two local works are allowed: %v", err)
		}
	}
	err := r.s.exec(ctx, "INSERT INTO book_works (author_id, ol_id, title) VALUES (?, 'OL1W', 'dup')", a.ID)
	if err == nil {
		t.Fatal("a duplicate open library work per author must be refused")
	}
}

func TestBooksSyncWorksKeepsLocalAndAliases(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	a, ws := addBookAuthor(t, r)
	local, err := r.AddLocalWork(ctx, NewWork{Work: domain.Work{AuthorID: a.ID, Local: true, Title: "Notes"},
		Units: []domain.BookUnit{ebookUnit(true)}})
	must(t, err)
	must(t, r.MergeWork(ctx, ws[0].ID, ws[1].ID))
	sync := []NewWork{
		{Work: domain.Work{OLID: "OL1W", Title: "Glass Rivers (revised)", FirstYear: 2002}},
		{Work: domain.Work{OLID: "OL3W", Title: "Copper Moon", FirstYear: 2010}, Units: []domain.BookUnit{ebookUnit(true)}},
	}
	must(t, r.SyncWorks(ctx, a.ID, sync))
	must(t, r.SyncWorks(ctx, a.ID, sync))
	got, err := r.Works(ctx, a.ID)
	must(t, err)
	titles := map[string]domain.Work{}
	for _, w := range got {
		titles[w.Title] = w
	}
	if len(got) != 4 || titles["Glass Rivers (revised)"].FirstYear != 2002 || titles["Notes"].ID != local.ID ||
		titles["Salt Engines"].AliasOf != ws[1].ID || titles["Copper Moon"].ID == 0 {
		t.Fatalf("sync: %+v", got)
	}
	units, _ := r.Units(ctx, titles["Copper Moon"].ID)
	if len(units) != 1 || !units[0].Monitored {
		t.Fatalf("new work units: %+v", units)
	}
}

func TestBooksListAuthorsCounts(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Books()
	a, ws := addBookAuthor(t, r)
	second, _, err := r.AddAuthor(ctx, bookAuthor("OL2A"), nil)
	must(t, err)
	units, _ := r.Units(ctx, ws[1].ID)
	f, err := s.Library().SaveFile(ctx, domain.LibraryFile{Item: units[0].Ref(), Path: "/b/a.epub", Size: 1000, AddedAt: bookDay})
	must(t, err)
	must(t, r.SetUnitFiles(ctx, units[0].ID, []domain.BookFile{{FileID: f.ID}}))
	rows, next, err := r.ListAuthors(ctx, 0, 1)
	must(t, err)
	if len(rows) != 1 || next != a.ID || rows[0].Ebook != (FormatCount{Wanted: 2, Have: 1}) ||
		rows[0].Audiobook != (FormatCount{Wanted: 1}) || rows[0].SizeBytes != 1000 {
		t.Fatalf("page: %+v next %d", rows, next)
	}
	rows, next, err = r.ListAuthors(ctx, next, 1)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != second.ID || next != second.ID {
		t.Fatalf("second page: %+v %d", rows, next)
	}
	var n int
	must(t, r.EachAuthor(ctx, func(domain.Author) error { n++; return nil }))
	if n != 2 {
		t.Fatal("each author")
	}
}

func TestBooksRefreshSchedule(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	a, _ := addBookAuthor(t, r)
	b, _, err := r.AddAuthor(ctx, bookAuthor("OL2A"), nil)
	must(t, err)
	must(t, r.MarkRefreshed(ctx, a.ID, bookDay, bookDay.Add(48*time.Hour)))
	due, err := r.DueForRefresh(ctx, bookDay.Add(time.Hour), 10)
	must(t, err)
	if len(due) != 1 || due[0].ID != b.ID {
		t.Fatalf("due: %+v", due)
	}
	due, _ = r.DueForRefresh(ctx, bookDay.Add(72*time.Hour), 1)
	if len(due) != 1 || due[0].ID != b.ID {
		t.Fatalf("ordered by next refresh with a limit: %+v", due)
	}
	got, _, _ := r.Author(ctx, a.ID)
	if !got.RefreshedAt.Equal(bookDay) || !got.NextRefresh.Equal(bookDay.Add(48*time.Hour)) {
		t.Fatalf("%+v", got)
	}
	got.Name, got.Monitored, got.Tags = "Ada Q.", false, []string{"x"}
	must(t, r.UpdateAuthor(ctx, got))
	got, _, _ = r.Author(ctx, a.ID)
	if got.Name != "Ada Q." || got.Monitored || got.Tags[0] != "x" {
		t.Fatalf("update: %+v", got)
	}
}

func TestBooksMergeMovesUnitsFilesAndEditions(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Books()
	_, ws := addBookAuthor(t, r)
	from, into := ws[0], ws[1] // Salt Engines (ebook only) into Glass Rivers (both)
	must(t, r.SetEditions(ctx, from.ID, []domain.Edition{{OLID: "OL9M", ISBN13: "9780000000002", Format: domain.FormatEbook}}, bookDay))
	fu, _ := r.Units(ctx, from.ID)
	f, err := s.Library().SaveFile(ctx, domain.LibraryFile{Item: fu[0].Ref(), Path: "/b/s.epub", AddedAt: bookDay})
	must(t, err)
	must(t, r.SetUnitFiles(ctx, fu[0].ID, []domain.BookFile{{FileID: f.ID}}))
	must(t, r.MergeWork(ctx, from.ID, into.ID))
	eds, _ := r.Editions(ctx, into.ID)
	if len(eds) != 1 || eds[0].OLID != "OL9M" {
		t.Fatalf("editions moved: %+v", eds)
	}
	iu, _ := r.Units(ctx, into.ID)
	files, _ := r.UnitFiles(ctx, iu[0].ID)
	if len(files) != 1 || files[0].FileID != f.ID {
		t.Fatalf("files moved to the target's unit: %+v", files)
	}
	src, _, _ := r.Work(ctx, from.ID)
	if src.AliasOf != into.ID {
		t.Fatalf("source stays as an alias: %+v", src)
	}
	if left, _ := r.Units(ctx, from.ID); len(left) != 0 {
		t.Fatalf("source units: %+v", left)
	}
}

func TestBooksEditions(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	_, ws := addBookAuthor(t, r)
	w := ws[1]
	local, err := r.AddEdition(ctx, domain.Edition{WorkID: w.ID, Local: true, Format: domain.FormatAudiobook, Narrator: "Rae Lin", DurationSec: 3600})
	must(t, err)
	eds := []domain.Edition{{OLID: "OL5M", ISBN10: "0306406152", ISBN13: "9780306406157", Format: domain.FormatEbook, Language: "eng"}}
	must(t, r.SetEditions(ctx, w.ID, eds, bookDay))
	must(t, r.SetEditions(ctx, w.ID, eds, bookDay))
	got, _ := r.Editions(ctx, w.ID)
	if len(got) != 2 || got[0].ID != local.ID || got[1].ISBN13 != "9780306406157" {
		t.Fatalf("editions: %+v", got)
	}
	for _, isbn := range []string{"0306406152", "9780306406157"} {
		e, ok, err := r.EditionByISBN(ctx, isbn)
		if err != nil || !ok || e.OLID != "OL5M" {
			t.Fatalf("%s: %+v %v", isbn, e, err)
		}
	}
	if _, ok, _ := r.EditionByISBN(ctx, "9999999999"); ok {
		t.Fatal("unknown isbn")
	}
	wk, _, _ := r.Work(ctx, w.ID)
	if !wk.EditionsFetchedAt.Equal(bookDay) {
		t.Fatalf("fetched at %v", wk.EditionsFetchedAt)
	}
}

func TestBooksUnitsMonitorWantedAndAvailability(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	_, ws := addBookAuthor(t, r)
	old, undated := ws[1], ws[0]
	units, _ := r.Units(ctx, undated.ID)
	n, err := r.SetUnitsMonitored(ctx, []int64{units[0].ID}, true, domain.PinOwner)
	must(t, err)
	if n != 1 {
		t.Fatal("one changed")
	}
	if u, _, _ := r.Unit(ctx, units[0].ID); !u.Monitored || u.Pin != domain.PinOwner {
		t.Fatalf("%+v", u)
	}
	must(t, r.SetWanted(ctx, undated.ID, map[domain.BookFormat]bool{domain.FormatEbook: false, domain.FormatAudiobook: true}))
	units, _ = r.Units(ctx, undated.ID)
	if len(units) != 2 || units[0].Wanted || !units[1].Wanted {
		t.Fatalf("wanted: %+v", units)
	}
	var pending []int64
	must(t, r.PendingAvailability(ctx, bookDay, func(u domain.BookUnit) error { pending = append(pending, u.ID); return nil }))
	if len(pending) != 1 {
		t.Fatalf("only the published, monitored, wanted unit: %v", pending)
	}
	must(t, r.MarkAvailable(ctx, pending))
	pending = nil
	must(t, r.PendingAvailability(ctx, bookDay, func(u domain.BookUnit) error { pending = append(pending, u.ID); return nil }))
	if len(pending) != 0 {
		t.Fatal("marked units are not pending")
	}
	up, err := r.Upcoming(ctx, bookDay.AddDate(-2, 0, 0), bookDay)
	must(t, err)
	if len(up) != 2 || up[0].Work.ID != old.ID || up[0].Author.Name != "Ada Quill" {
		t.Fatalf("upcoming: %+v", up)
	}
	var wanted int
	must(t, r.EachWantedUnit(ctx, func(v UnitView) error {
		if v.Author.ID == 0 || v.Work.ID != v.Unit.WorkID {
			t.Errorf("view %+v", v)
		}
		wanted++
		return nil
	}))
	if wanted != 3 {
		t.Fatalf("wanted units: %d", wanted)
	}
	v, ok, err := r.UnitView(ctx, units[1].ID)
	if err != nil || !ok || v.Work.Title != undated.Title {
		t.Fatalf("unit view %+v", v)
	}
}

func TestBooksUnitFilesReplace(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Books()
	_, ws := addBookAuthor(t, r)
	units, _ := r.Units(ctx, ws[1].ID)
	au := units[1]
	lib := s.Library()
	var parts []domain.BookFile
	for i := 1; i <= 3; i++ {
		f, err := lib.SaveFile(ctx, domain.LibraryFile{Item: au.Ref(), Path: "/b/" + string(rune('a'+i)) + ".mp3", AddedAt: bookDay})
		must(t, err)
		parts = append(parts, domain.BookFile{FileID: f.ID, Part: i})
	}
	must(t, r.SetUnitFiles(ctx, au.ID, parts))
	must(t, r.SetUnitFiles(ctx, au.ID, parts[:2]))
	got, _ := r.UnitFiles(ctx, au.ID)
	if len(got) != 2 || got[0].Part != 1 || got[1].Part != 2 {
		t.Fatalf("replaced: %+v", got)
	}
	if err := r.SetUnitFiles(ctx, au.ID, []domain.BookFile{{FileID: parts[0].FileID, Part: 1}, {FileID: parts[1].FileID, Part: 1}}); err == nil {
		t.Fatal("two files with one part must be refused")
	}
}

func TestBooksMetadataProfiles(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	ps, err := r.MetadataProfiles(ctx)
	must(t, err)
	if len(ps) != 2 || ps[0].Key != "none" || !ps[0].Builtin || ps[1].Key != "standard" || !ps[1].ExcludeCollections {
		t.Fatalf("seeded: %+v", ps)
	}
	if err := r.PutMetadataProfile(ctx, domain.BookMetadataProfile{Key: "standard", Name: "x"}); !errors.Is(err, ErrBuiltin) {
		t.Fatalf("built-in put: %v", err)
	}
	if err := r.DeleteMetadataProfile(ctx, "none"); !errors.Is(err, ErrBuiltin) {
		t.Fatalf("built-in delete: %v", err)
	}
	long := domain.BookMetadataProfile{Key: "long", Name: "Long", MinPages: 200, Languages: []string{"eng"}}
	must(t, r.PutMetadataProfile(ctx, long))
	long.MinPages = 250
	must(t, r.PutMetadataProfile(ctx, long))
	got, ok, err := r.MetadataProfile(ctx, "long")
	if err != nil || !ok || got.MinPages != 250 || got.Languages[0] != "eng" || got.Builtin {
		t.Fatalf("%+v", got)
	}
	a := bookAuthor("OL7A")
	a.MetadataProfile = "long"
	_, _, err = r.AddAuthor(ctx, a, nil)
	must(t, err)
	var inUse InUseError
	if err := r.DeleteMetadataProfile(ctx, "long"); !errors.As(err, &inUse) || inUse.Authors != 1 {
		t.Fatalf("in use: %v", err)
	}
	must(t, r.PutMetadataProfile(ctx, domain.BookMetadataProfile{Key: "spare", Name: "Spare"}))
	must(t, r.DeleteMetadataProfile(ctx, "spare"))
	if _, ok, _ := r.MetadataProfile(ctx, "spare"); ok {
		t.Fatal("deleted")
	}
	if n, _ := r.ProfileUse(ctx, "long"); n != 1 {
		t.Fatal("profile use")
	}
}

func TestBooksPendingImports(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	p := PendingImport{DownloadID: 7, UnitID: 3, Reason: "low-confidence", Candidates: []byte(`[{"score":0.5}]`),
		Files: []byte(`[{"rel":"a.mp3"}]`), CreatedAt: bookDay}
	must(t, r.PutPending(ctx, p))
	p.Reason = "different-book"
	must(t, r.PutPending(ctx, p))
	got, ok, err := r.Pending(ctx, 7)
	if err != nil || !ok || got.Reason != "different-book" || string(got.Files) != `[{"rel":"a.mp3"}]` || !got.CreatedAt.Equal(bookDay) {
		t.Fatalf("%+v %v", got, err)
	}
	must(t, r.DropPending(ctx, 7))
	if _, ok, _ := r.Pending(ctx, 7); ok {
		t.Fatal("dropped")
	}
}

func TestBooksDeleteAuthorCascades(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Books()
	a, ws := addBookAuthor(t, r)
	units, _ := r.Units(ctx, ws[1].ID)
	f, err := s.Library().SaveFile(ctx, domain.LibraryFile{Item: units[0].Ref(), Path: "/b/a.epub", AddedAt: bookDay})
	must(t, err)
	must(t, r.SetUnitFiles(ctx, units[0].ID, []domain.BookFile{{FileID: f.ID}}))
	must(t, r.SetEditions(ctx, ws[1].ID, []domain.Edition{{OLID: "OL5M"}}, bookDay))
	must(t, r.DeleteAuthor(ctx, a.ID))
	must(t, r.DeleteAuthor(ctx, a.ID))
	for _, table := range []string{"book_works", "book_units", "book_editions", "book_files"} {
		var n int
		must(t, s.R().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n))
		if n != 0 {
			t.Errorf("%s: %d rows left", table, n)
		}
	}
	if _, ok, _ := s.Library().File(ctx, f.ID); !ok {
		t.Fatal("library files stay")
	}
}

func TestBooksAuthorTimesRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	a, _ := addBookAuthor(t, r)
	must(t, r.MarkRefreshed(ctx, a.ID, bookDay.Add(24*time.Hour), bookDay.Add(48*time.Hour)))
	check := func(name string, got domain.Author) {
		if !got.AddedAt.Equal(bookDay) || !got.RefreshedAt.Equal(bookDay.Add(24*time.Hour)) || !got.NextRefresh.Equal(bookDay.Add(48*time.Hour)) {
			t.Errorf("%s: added %v refreshed %v next %v", name, got.AddedAt, got.RefreshedAt, got.NextRefresh)
		}
	}
	got, _, err := r.Author(ctx, a.ID)
	must(t, err)
	check("author", got)
	rows, _, err := r.ListAuthors(ctx, 0, 10)
	must(t, err)
	check("list", rows[0].Author)
}

func TestBooksListAuthorsLastPage(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	addBookAuthor(t, r)
	if rows, next, err := r.ListAuthors(ctx, 0, 5); err != nil || len(rows) != 1 || next != 0 {
		t.Fatalf("a short page is the last: %d rows, next %d, %v", len(rows), next, err)
	}
	if rows, next, err := r.ListAuthors(ctx, 0, 0); err != nil || len(rows) != 0 || next != 0 {
		t.Fatalf("no limit, no page: %d rows, next %d, %v", len(rows), next, err)
	}
}

func TestBooksSetEditionsStoresProviderEditions(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Books()
	_, ws := addBookAuthor(t, r)
	must(t, r.SetEditions(ctx, ws[0].ID, []domain.Edition{{OLID: "OL7M", Local: true, Format: domain.FormatEbook}}, bookDay))
	got, _ := r.Editions(ctx, ws[0].ID)
	if len(got) != 1 || got[0].Local {
		t.Fatalf("a provider edition: %+v", got)
	}
	must(t, r.SetEditions(ctx, ws[0].ID, nil, bookDay))
	if got, _ := r.Editions(ctx, ws[0].ID); len(got) != 0 {
		t.Fatalf("replaced on the next fetch: %+v", got)
	}
}
