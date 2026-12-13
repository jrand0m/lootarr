// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestAddWorkByISBNAddsTheAuthorAndWantsOnlyThatWork(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	d, created, err := f.svc.AddWork(ctx, AddWorkRequest{ISBN: "978-0-306-40615-7", Formats: []string{"ebook", "audiobook"}, SearchNow: true})
	if err != nil || !created || d.Work.Title != "Glass Rivers" || d.Author.Name != "Ada Quill" {
		t.Fatalf("%+v %v %v", d, created, err)
	}
	a, _, _ := f.st.Books().Author(ctx, d.Author.ID)
	if a.NewWorks != domain.NewWorksNone {
		t.Fatalf("an author added for one book follows no new works: %s", a.NewWorks)
	}
	units := f.unitsByTitle(t, a.ID)
	if !units["Glass Rivers/ebook"].Monitored || !units["Glass Rivers/audiobook"].Monitored || units["Salt Engines/ebook"].Monitored {
		t.Fatalf("only the asked work is monitored: %+v", units)
	}
	if ed, ok, _ := f.st.Books().EditionByISBN(ctx, isbnGlass); !ok || ed.WorkID != d.Work.ID {
		t.Fatalf("the edition is stored: %+v", ed)
	}
	added := f.pub.of(domain.EvItemAdded)
	if len(added) != 1 || !added[0].Data.(domain.ItemEventData).SearchNow {
		t.Fatalf("%+v", added)
	}
	// a known work answers unchanged
	if again, created, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL1W", Formats: []string{"ebook"}}); err != nil || created || again.Work.ID != d.Work.ID {
		t.Fatalf("%+v %v %v", again, created, err)
	}
}

func TestAddWorkUnderAKnownAuthorKeepsItsOtherWorks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	d, created, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL3W", Formats: []string{"audiobook"}})
	if err != nil || !created || d.Author.ID != a.ID {
		t.Fatalf("%+v %v %v", d, created, err)
	}
	units := f.unitsByTitle(t, a.ID)
	if !units["Salt Engines/audiobook"].Monitored || units["Salt Engines/audiobook"].Pin != domain.PinOwner || units["Glass Rivers/ebook"].Monitored {
		t.Fatalf("%+v", units)
	}
	if ev := f.pub.of(domain.EvItemAdded); len(ev) != 2 || ev[1].Items[0].Ref != units["Salt Engines/audiobook"].Ref() {
		t.Fatalf("the unit is announced: %+v", ev)
	}
}

func TestAddWorkRefusesBadInput(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var fe FieldError
	for _, req := range []AddWorkRequest{{}, {ISBN: "9780306406158"}, {OLID: "OL1A"}, {OLID: "OL1W"}} {
		if _, _, err := f.svc.AddWork(ctx, req); !errors.As(err, &fe) {
			t.Errorf("%+v: %v", req, err)
		}
	}
	if _, _, err := f.svc.AddWork(ctx, AddWorkRequest{ISBN: "9780000000002", Formats: []string{"ebook"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown isbn: %v", err)
	}
	f.noMD = true
	if _, _, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL1W", Formats: []string{"ebook"}}); !errors.Is(err, ErrNoMetadata) {
		t.Errorf("no provider: %v", err)
	}
}

func TestAddWorkRoute(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	if st, body := call(t, srv, "POST", "/api/v1/books/works", `{"isbn":"`+isbnGlass+`","formats":["ebook"]}`); st != 201 || body["work"] == nil {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ := call(t, srv, "POST", "/api/v1/books/works", `{"olId":"OL1W","formats":["ebook"]}`); st != 200 {
		t.Fatalf("known: %d", st)
	}
	if st, body := call(t, srv, "POST", "/api/v1/books/works", `{"isbn":"123"}`); st != 400 || code(body) != "invalid" {
		t.Fatalf("%d %v", st, body)
	}
}

func TestAddWorkThatFailsCreatesNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, req := range []AddWorkRequest{{ISBN: "123", Formats: []string{"ebook"}}, {OLID: "OL1W", Formats: []string{"paper"}}} {
		if _, created, err := f.svc.AddWork(ctx, req); err == nil || created {
			t.Errorf("%+v: %v %v", req, created, err)
		}
	}
	f.noMD = true
	if _, created, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL1W", Formats: []string{"ebook"}}); err == nil || created {
		t.Fatalf("no provider: %v %v", created, err)
	}
}

func TestAddWorkByISBNKeepsTheEditionOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("provider down") })
	d, _, err := f.svc.AddWork(ctx, AddWorkRequest{ISBN: isbnGlass, Formats: []string{"ebook"}})
	if err != nil || d.Author.ID != a.ID {
		t.Fatalf("%+v %v", d, err)
	}
	if _, _, err := f.svc.AddWork(ctx, AddWorkRequest{ISBN: isbnGlass, Formats: []string{"audiobook"}}); err != nil {
		t.Fatal(err)
	}
	eds, err := f.st.Books().Editions(ctx, d.Work.ID)
	if err != nil || len(eds) != 1 || eds[0].ISBN13 != isbnGlass {
		t.Fatalf("the found edition is kept once: %+v %v", eds, err)
	}
}

func TestAddWorkWantsAndAnnouncesTheChosenFormats(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	if _, _, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL3W", Formats: []string{"audiobook"}}); err != nil {
		t.Fatal(err)
	}
	if u := f.unitsByTitle(t, a.ID)["Salt Engines/audiobook"]; !u.Wanted || !u.Monitored {
		t.Fatalf("%+v", u)
	}
	added := f.pub.of(domain.EvItemAdded)
	if d := added[len(added)-1].Data.(domain.ItemEventData); !d.Monitored {
		t.Fatalf("%+v", d)
	}
}

func TestAddWorkStoresANewWorkOfAKnownAuthor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	f.meta.set(func(m *fakeMeta) {
		m.works = append(m.works, plugin.BookWorkRecord{ID: "OL4W", Title: "Iron Hills", FirstYear: 2012, AuthorIDs: []string{"OL1A"}})
	})
	d, created, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL4W", Formats: []string{"ebook"}})
	if err != nil || !created || d.Work.Title != "Iron Hills" || d.Work.AuthorID != a.ID {
		t.Fatalf("%+v %v %v", d, created, err)
	}
	if u := f.unitsByTitle(t, a.ID)["Iron Hills/ebook"]; !u.Monitored || !u.Wanted {
		t.Fatalf("%+v", u)
	}
}

func TestAddWorkOfACoAuthorKeepsItWhereItIs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	bea, _, err := f.st.Books().AddAuthor(ctx, domain.Author{OLID: "OL9A", Name: "Bea Stone", RootFolder: f.root, Path: f.root + "/Bea Stone",
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksNone},
		[]store.NewWork{{Work: domain.Work{OLID: "OL4W", Title: "Iron Hills"}, Units: []domain.BookUnit{{Format: domain.FormatEbook}}}})
	if err != nil {
		t.Fatal(err)
	}
	f.meta.set(func(m *fakeMeta) {
		m.works = append(m.works, plugin.BookWorkRecord{ID: "OL4W", Title: "Iron Hills", AuthorIDs: []string{"OL1A", "OL9A"}})
	})
	d, _, err := f.svc.AddWork(ctx, AddWorkRequest{OLID: "OL4W", Formats: []string{"ebook"}})
	if err != nil || d.Work.AuthorID != bea.ID {
		t.Fatalf("%+v %v", d, err)
	}
	if works, _ := f.st.Books().Works(ctx, a.ID); len(works) != 3 {
		t.Fatalf("no copy under the first author: %+v", works)
	}
}

func TestUnitsToWantNamesMissingFormatsAsMinusOne(t *testing.T) {
	units := []domain.BookUnit{{ID: 3, Format: domain.FormatEbook, Wanted: true, Monitored: true}}
	if got := unitsToWant(units, []domain.BookFormat{domain.FormatEbook, domain.FormatAudiobook}); !slices.Equal(got, []int64{-1}) {
		t.Fatalf("%v", got)
	}
}

func TestAnnounceUnitsSkipsUnknownUnits(t *testing.T) {
	f := newFixture(t)
	f.svc.announceUnits(context.Background(), []int64{999}, false)
	if ev := f.pub.of(domain.EvItemAdded); len(ev) != 1 || len(ev[0].Items) != 0 {
		t.Fatalf("%+v", ev)
	}
}

func TestAddWorkByAKnownISBNAddsNoSecondEdition(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	us := f.unitsByTitle(t, a.ID)
	if _, err := f.st.Books().AddEdition(ctx, domain.Edition{WorkID: us["Salt Engines/ebook"].WorkID, Local: true, ISBN13: isbnGlass}); err != nil {
		t.Fatal(err)
	}
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("provider down") })
	d, _, err := f.svc.AddWork(ctx, AddWorkRequest{ISBN: isbnGlass, Formats: []string{"ebook"}})
	if err != nil {
		t.Fatal(err)
	}
	if eds, _ := f.st.Books().Editions(ctx, d.Work.ID); len(eds) != 0 {
		t.Fatalf("the ISBN is already known: %+v", eds)
	}
}
