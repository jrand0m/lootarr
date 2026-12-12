// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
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
