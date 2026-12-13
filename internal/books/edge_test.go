// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestMergeAnnouncesTheTargetAndKeepsTheAlias(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	omnibus, salt := us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	if _, err := f.svc.Merge(ctx, omnibus, salt); err != nil {
		t.Fatal(err)
	}
	evs := f.pub.of(domain.EvItemUpdated)
	last := evs[len(evs)-1]
	if d := last.Data.(domain.ItemEventData); d.Reason != "merged" || len(last.Items) != 1 || last.Items[0].Ref.Variant != "work" || last.Items[0].Ref.ID != salt {
		t.Fatalf("%+v", last)
	}
	// the source stays as an alias, so a refresh does not bring it back
	if _, err := f.svc.RefreshAuthor(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.Stop()
	d, _ := f.svc.Detail(ctx, a.ID)
	for _, w := range d.Works {
		if w.ID == omnibus || w.Title == "The Glass Rivers Omnibus" {
			t.Fatalf("the merged work came back: %+v", d.Works)
		}
	}
}

func TestLocalAudiobookEditionKeepsNarratorAndLength(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Formats: []string{"audiobook"}})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/audiobook"].WorkID
	e, err := f.svc.AddEdition(ctx, w, EditionInput{Format: "audiobook", Narrator: "Rae Moss", DurationSec: 36000, Language: "eng"})
	if err != nil || !e.Local || e.Narrator != "Rae Moss" || e.DurationSec != 36000 {
		t.Fatalf("%+v %v", e, err)
	}
	lw, err := f.svc.AddLocalWork(ctx, a.ID, LocalWork{Title: "Night Ferries", FirstYear: 2020, Series: "Harbour", SeriesPosition: "3", Formats: []string{"ebook"}})
	if err != nil || !lw.Local || lw.Series != "Harbour" || lw.SeriesPosition != "3" {
		t.Fatalf("%+v %v", lw, err)
	}
}

func TestProviderDownReadsTheDatabase(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"].WorkID
	if _, err := f.svc.Work(ctx, w); err != nil {
		t.Fatal(err)
	}
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("provider down"); m.calls = 0 })
	if rows, _, err := f.svc.List(ctx, 0, 10); err != nil || len(rows) != 1 {
		t.Fatalf("list: %v", err)
	}
	if d, err := f.svc.Detail(ctx, a.ID); err != nil || len(d.Works) == 0 {
		t.Fatalf("detail: %v", err)
	}
	if wd, err := f.svc.Work(ctx, w); err != nil || wd.Stale || len(wd.Editions) == 0 {
		t.Fatalf("fresh editions are read from the database: %+v %v", wd, err)
	}
	f.advance(40 * 24 * time.Hour)
	if wd, err := f.svc.Work(ctx, w); err != nil || !wd.Stale || len(wd.Editions) == 0 {
		t.Fatalf("old editions are kept and marked stale: %+v %v", wd, err)
	}
	if f.meta.calls != 0 {
		t.Fatalf("no author call while reading: %d", f.meta.calls)
	}
}

func TestItemNamesAuthorsWorksAndUnits(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	cases := []struct {
		ref  domain.ItemRef
		want string
	}{
		{a.Ref(), "Ada Quill"},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantWork, ID: u.WorkID}, "Ada Quill - Glass Rivers"},
		{u.Ref(), "Ada Quill - Glass Rivers (ebook)"},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantAuthor, ID: 999}, ""},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantWork, ID: 999}, ""},
		{domain.ItemRef{Kind: domain.KindBook, Variant: "ebook", ID: 999}, ""},
	}
	for _, c := range cases {
		if got := f.svc.Item(ctx, c.ref); got.Title != c.want || got.Ref != c.ref {
			t.Errorf("%+v: %+v, want %q", c.ref, got, c.want)
		}
	}
}

func TestEditCountsEachChangedAuthor(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	off := false
	if n, err := f.svc.Edit(ctx, []int64{a.ID}, Patch{Monitored: &off}); err != nil || n != 1 {
		t.Fatalf("one changed field: %d %v", n, err)
	}
	if stored, _, _ := f.st.Books().Author(ctx, a.ID); stored.Monitored {
		t.Fatal("stored")
	}
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 1 || len(up[0].Data.(domain.ItemEventData).Changed) != 1 {
		t.Fatalf("%+v", up)
	}
	bad := "gone"
	for _, ids := range [][]int64{{a.ID, 999}, {999, a.ID}} {
		if n, err := f.svc.Edit(ctx, ids, Patch{Monitored: &off}); err == nil || n != 0 {
			t.Fatalf("%v: %d %v", ids, n, err)
		}
	}
	if n, err := f.svc.Edit(ctx, []int64{a.ID}, Patch{MetadataProfile: &bad}); err == nil || n != 0 {
		t.Fatalf("a bad patch: %d %v", n, err)
	}
	none := "none"
	if n, err := f.svc.Edit(ctx, []int64{a.ID}, Patch{MetadataProfile: &none}); err != nil || n != 1 {
		t.Fatalf("a known metadata profile: %d %v", n, err)
	}
}

func TestSetMonitoredAnnouncesOnlyKnownUnits(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	if n, err := f.svc.SetMonitored(ctx, []int64{u.ID, 999}, true); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 1 || len(up[0].Items) != 1 || up[0].Items[0].Ref != u.Ref() {
		t.Fatalf("%+v", up)
	}
}

func TestSetFormatsAnswersTheWork(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	d, err := f.svc.SetFormats(ctx, u.WorkID, map[domain.BookFormat]bool{domain.FormatAudiobook: true})
	if err != nil || d.Work.ID != u.WorkID || len(d.Units) != 2 {
		t.Fatalf("%+v %v", d, err)
	}
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 1 {
		t.Fatalf("%+v", up)
	}
}

func TestAddLocalWorkMonitorsItsUnitsAndAnnounces(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	if _, err := f.svc.AddLocalWork(ctx, a.ID, LocalWork{Title: "Night Ferries", Formats: []string{"ebook", "audiobook"}}); err != nil {
		t.Fatal(err)
	}
	us := f.unitsByTitle(t, a.ID)
	if !us["Night Ferries/ebook"].Monitored || !us["Night Ferries/audiobook"].Monitored {
		t.Fatalf("%+v", us)
	}
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 1 || up[0].Data.(domain.ItemEventData).Changed[0] != "works" {
		t.Fatalf("%+v", up)
	}
}

func TestMergeRefusesEachBadTarget(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	glass, omnibus, salt := us["Glass Rivers/ebook"].WorkID, us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	other, _, err := f.st.Books().AddAuthor(ctx, domain.Author{OLID: "OL9A", Name: "Bea Stone", RootFolder: f.root, Path: f.root + "/Bea Stone",
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksNone},
		[]store.NewWork{{Work: domain.Work{OLID: "OL9W", Title: "Harbour Lights"}, Units: []domain.BookUnit{{Format: domain.FormatEbook}}}})
	if err != nil {
		t.Fatal(err)
	}
	theirs := f.unitsByTitle(t, other.ID)["Harbour Lights/ebook"].WorkID
	if _, err := f.svc.Merge(ctx, omnibus, salt); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]int64{"itself": {glass, glass}, "another author": {glass, theirs}, "an alias": {glass, omnibus}} {
		var fe FieldError
		if _, err := f.svc.Merge(ctx, c[0], c[1]); !errors.As(err, &fe) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMergeOfAnOrphanWorkAnnouncesNothing(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	omnibus, salt := us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	f.sideSQL(t, "PRAGMA foreign_keys = OFF", "DELETE FROM book_authors")
	_, _ = f.svc.Merge(ctx, omnibus, salt)
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 0 {
		t.Fatalf("%+v", up)
	}
}

func TestAddEditionKeepsAnISBN10OnlyWhenGivenOne(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"].WorkID
	if e, err := f.svc.AddEdition(ctx, w, EditionInput{ISBN: isbnGlass}); err != nil || e.ISBN13 != isbnGlass || e.ISBN10 != "" {
		t.Fatalf("%+v %v", e, err)
	}
	if e, err := f.svc.AddEdition(ctx, w, EditionInput{ISBN: "0306406152"}); err != nil || e.ISBN13 != isbnGlass || e.ISBN10 != "0306406152" {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestEnsureEditionsRefetchesOnceTheCadenceIsUp(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"].WorkID
	if _, _, err := f.svc.EnsureEditions(ctx, w); err != nil {
		t.Fatal(err)
	}
	f.advance(f.svc.cadence())
	if _, _, err := f.svc.EnsureEditions(ctx, w); err != nil || f.logs.count("books: editions fetched") != 2 {
		t.Fatalf("%v %d", err, f.logs.count("books: editions fetched"))
	}
	if _, stale, err := f.svc.EnsureEditions(ctx, 999); err == nil || stale {
		t.Fatal("an unknown work is not stale")
	}
}

func TestCadenceIsAtLeastADay(t *testing.T) {
	f := newFixture(t)
	f.svc.d.RefreshDays = func() int { return 0 }
	if c := f.svc.cadence(); c != 24*time.Hour {
		t.Fatal(c)
	}
}
