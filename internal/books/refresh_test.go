// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestRefreshAddsUpdatesKeepsAndAnnounces(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Formats: []string{"ebook", "audiobook"}})
	old := day0.AddDate(-1, 0, 0)
	later := day0.AddDate(0, 2, 0)
	f.meta.set(func(m *fakeMeta) {
		m.works = []plugin.BookWorkRecord{
			{ID: "OL1W", Title: "Glass Rivers (Revised)", FirstYear: 2001, FirstPublished: &pubDate},
			{ID: "OL3W", Title: "Salt Engines", FirstYear: 2026, FirstPublished: &nextDate, AuthorIDs: []string{"OL1A"}},
			{ID: "OL4W", Title: "Copper Tides", FirstYear: 2025, FirstPublished: &old},
			{ID: "OL5W", Title: "Iron Weather", FirstYear: 2026, FirstPublished: &later},
		}
	})
	f.advance(time.Hour)
	res, err := f.svc.RefreshAuthor(ctx, a.ID)
	if err != nil || res.Added != 2 || res.Updated != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	us := f.unitsByTitle(t, a.ID)
	if len(us) != 10 {
		t.Fatalf("removed upstream works stay, new works in both formats: %d", len(us))
	}
	if _, ok := us["The Glass Rivers Omnibus/ebook"]; !ok {
		t.Fatal("removed upstream work dropped")
	}
	if !us["Copper Tides/ebook"].Monitored || !us["Iron Weather/audiobook"].Monitored || !us["Copper Tides/ebook"].AvailablePublished ||
		us["Iron Weather/ebook"].AvailablePublished {
		t.Fatalf("new works monitored under all: %+v", us)
	}
	added := f.pub.of(domain.EvItemAdded)
	if len(added) != 5 { // the author at add, then four new units
		t.Fatalf("item.added per new unit: %d", len(added))
	}
	if d := added[1].Data.(domain.ItemEventData); d.Reason != "new work" || added[1].Items[0].Ref.Variant != "ebook" {
		t.Fatalf("%+v", added[1])
	}
	if up := f.pub.of(domain.EvItemUpdated); len(up) != 1 || up[0].Data.(domain.ItemEventData).Reason != "refresh" {
		t.Fatalf("%+v", up)
	}
	if f.logs.count("books: refreshed author") != 1 {
		t.Fatal("refresh logged")
	}
	stored, _, _ := f.st.Books().Author(ctx, a.ID)
	want := f.now.Add(30*24*time.Hour + time.Duration(a.ID%24)*time.Hour)
	if !stored.NextRefresh.Equal(want) || !stored.RefreshedAt.Equal(f.now) {
		t.Fatalf("next refresh %v, want %v", stored.NextRefresh, want)
	}
	again, err := f.svc.RefreshAuthor(ctx, a.ID)
	if err != nil || again.Added != 0 || again.Updated != 0 || len(f.unitsByTitle(t, a.ID)) != 10 || len(f.pub.of(domain.EvItemAdded)) != 5 {
		t.Fatalf("a second refresh changes nothing: %+v %v", again, err)
	}
}

func TestRefreshNewWorksModes(t *testing.T) {
	recent := day0.AddDate(0, 0, -1)
	for mode, want := range map[string]bool{"all": true, "new": true, "none": false} {
		f := newFixture(t)
		f.now = day0.AddDate(0, -1, 0)
		a := f.add(t, AddAuthorRequest{NewWorks: mode})
		f.now = day0
		f.meta.set(func(m *fakeMeta) {
			m.works = append(m.works, plugin.BookWorkRecord{ID: "OL4W", Title: "Copper Tides", FirstPublished: &recent})
		})
		if _, err := f.svc.RefreshAuthor(context.Background(), a.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.unitsByTitle(t, a.ID)["Copper Tides/ebook"].Monitored; got != want {
			t.Errorf("%s: %v", mode, got)
		}
	}
}

func TestRefreshDueTakesABatchAndKeepsFailuresDue(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{})
	if err := f.svc.RefreshDue(ctx); err != nil || len(f.pub.of(domain.EvItemUpdated)) != 0 {
		t.Fatal("nothing due yet")
	}
	f.advance(32 * 24 * time.Hour)
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("down") })
	if err := f.svc.RefreshDue(ctx); err != nil {
		t.Fatal(err)
	}
	if due, _ := f.st.Books().DueForRefresh(ctx, f.now, 20); len(due) != 1 || due[0].ID != a.ID {
		t.Fatal("a failed refresh stays due")
	}
	f.meta.set(func(m *fakeMeta) { m.err = nil })
	if err := f.svc.RefreshDue(ctx); err != nil || len(f.pub.of(domain.EvItemUpdated)) != 1 {
		t.Fatal("refreshed when the provider is back")
	}
	if due, _ := f.st.Books().DueForRefresh(ctx, f.now, 20); len(due) != 0 {
		t.Fatal("refreshed author still due")
	}
	if _, err := f.svc.RefreshAuthor(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	f.noMD = true
	if _, err := f.svc.RefreshAuthor(ctx, a.ID); !errors.Is(err, ErrNoMetadata) {
		t.Fatal(err)
	}
}

func TestAuthorFormats(t *testing.T) {
	if got := AuthorFormats(nil); len(got) != 1 || got[0] != domain.FormatEbook {
		t.Fatal(got)
	}
	got := AuthorFormats([]domain.BookUnit{{Format: domain.FormatAudiobook, Wanted: true}, {Format: domain.FormatEbook}})
	if len(got) != 1 || got[0] != domain.FormatAudiobook {
		t.Fatal(got)
	}
}

func TestEnsureEditions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{})
	w, _, _ := f.st.Books().WorkByOLID(ctx, "OL1W")
	if _, err := f.st.Books().AddEdition(ctx, domain.Edition{WorkID: w.ID, Local: true, ISBN13: "9781861972712"}); err != nil {
		t.Fatal(err)
	}
	eds, stale, err := f.svc.EnsureEditions(ctx, w.ID)
	if err != nil || stale || len(eds) != 3 || f.logs.count("books: editions fetched") != 1 {
		t.Fatalf("%+v %v %v", eds, stale, err)
	}
	if _, _, err = f.svc.EnsureEditions(ctx, w.ID); err != nil || f.logs.count("books: editions fetched") != 1 {
		t.Fatal("fresh editions are not fetched again")
	}
	f.advance(31 * 24 * time.Hour)
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("down") })
	eds, stale, err = f.svc.EnsureEditions(ctx, w.ID)
	if err != nil || !stale || len(eds) != 3 {
		t.Fatalf("provider down: stored editions, stale: %d %v %v", len(eds), stale, err)
	}
	if _, _, err = f.svc.EnsureEditions(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	_ = a
}

func TestEditionOf(t *testing.T) {
	e := EditionOf(7, plugin.BookEditionRecord{ID: "OL1M", ISBN10: []string{"0306406152"}, Format: "audiobook", Narrators: []string{"Rae"},
		Publishers: []string{"P"}, Languages: []string{"eng"}})
	if e.WorkID != 7 || e.ISBN13 != "9780306406157" || e.Format != domain.FormatAudiobook || e.Narrator != "Rae" || e.Publisher != "P" || e.Language != "eng" {
		t.Fatalf("%+v", e)
	}
	if e := EditionOf(1, plugin.BookEditionRecord{Format: "print"}); e.Format != "" || e.ISBN13 != "" {
		t.Fatalf("%+v", e)
	}
}

func TestCheckReleasedAnnouncesOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.meta.works = append(f.meta.works, plugin.BookWorkRecord{ID: "OL4W", Title: "Undated"})
	a := f.add(t, AddAuthorRequest{Formats: []string{"ebook", "audiobook"}})
	if err := f.svc.CheckReleased(ctx); err != nil || len(f.pub.of(domain.EvItemAvailable)) != 0 {
		t.Fatal("units out at add were marked then")
	}
	f.now = nextDate.Add(time.Hour)
	if err := f.svc.CheckReleased(ctx); err != nil {
		t.Fatal(err)
	}
	evs := f.pub.of(domain.EvItemAvailable)
	if len(evs) != 2 || evs[0].Data.(domain.ItemEventData).Reason != "released" || evs[0].Items[0].Title != "Ada Quill - Salt Engines (ebook)" {
		t.Fatalf("%+v", evs)
	}
	if err := f.svc.CheckReleased(ctx); err != nil || len(f.pub.of(domain.EvItemAvailable)) != 2 || f.logs.count("books: work released") != 2 {
		t.Fatal("announced once")
	}
	if f.unitsByTitle(t, a.ID)["Undated/ebook"].AvailablePublished {
		t.Fatal("a work without a date is never announced")
	}
}

func TestPublishedUnits(t *testing.T) {
	ws := []domain.Work{{ID: 1, PublishDate: &past}, {ID: 2, PublishDate: &future}, {ID: 3}}
	us := []domain.BookUnit{{ID: 10, WorkID: 1, Monitored: true, Wanted: true}, {ID: 11, WorkID: 1, Wanted: true}, {ID: 12, WorkID: 1, Monitored: true},
		{ID: 13, WorkID: 2, Monitored: true, Wanted: true}, {ID: 14, WorkID: 3, Monitored: true, Wanted: true}}
	if got := PublishedUnits(ws, us, day0); len(got) != 1 || got[0] != 10 {
		t.Fatal(got)
	}
}

func TestChangedSeesEveryStoredField(t *testing.T) {
	d1, d2, d1b := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2002, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	base := domain.Work{OLID: "OL1W", Title: "T", FirstYear: 2001, Series: "S", SeriesPosition: "1", Pages: 10, CoverID: "c", PublishDate: &d1}
	existing := []domain.Work{base}
	same := base
	same.PublishDate = &d1b
	if changed(existing, same) || changed(existing, domain.Work{OLID: "OL9W", Title: "other"}) {
		t.Fatal("unchanged or unknown")
	}
	edits := map[string]func(*domain.Work){
		"title": func(w *domain.Work) { w.Title = "U" }, "year": func(w *domain.Work) { w.FirstYear = 2002 },
		"series": func(w *domain.Work) { w.Series = "R" }, "position": func(w *domain.Work) { w.SeriesPosition = "2" },
		"pages": func(w *domain.Work) { w.Pages = 11 }, "cover": func(w *domain.Work) { w.CoverID = "d" },
		"date": func(w *domain.Work) { w.PublishDate = &d2 }, "no date": func(w *domain.Work) { w.PublishDate = nil },
	}
	for name, edit := range edits {
		w := base
		edit(&w)
		if !changed(existing, w) {
			t.Errorf("%s not seen", name)
		}
	}
	undated := base
	undated.PublishDate = nil
	if changed([]domain.Work{undated}, undated) {
		t.Fatal("two missing dates are the same")
	}
}

func TestMetadataProfileFallsBackToStandard(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if err := f.st.Books().PutMetadataProfile(ctx, domain.BookMetadataProfile{Key: "long", Name: "Long", MinPages: 300}); err != nil {
		t.Fatal(err)
	}
	if p, err := f.svc.metadataProfile(ctx, "long"); err != nil || p.Key != "long" || p.MinPages != 300 {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := f.svc.metadataProfile(ctx, "gone"); err != nil || p.Key != "standard" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestRefreshAnnouncesASingleNewWork(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{})
	old := day0.AddDate(-1, 0, 0)
	f.meta.set(func(m *fakeMeta) {
		m.works = append(m.works, plugin.BookWorkRecord{ID: "OL4W", Title: "Copper Tides", FirstYear: 2025, FirstPublished: &old, AuthorIDs: []string{"OL1A"}})
	})
	if _, err := f.svc.RefreshAuthor(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	added := f.pub.of(domain.EvItemAdded)
	if len(added) != 2 || added[1].Items[0].Title != "Ada Quill - Copper Tides (ebook)" || !added[1].Data.(domain.ItemEventData).Monitored {
		t.Fatalf("%+v", added)
	}
}

func TestCheckReleasedAnnouncesMonitoredUnits(t *testing.T) {
	f := newFixture(t)
	f.add(t, AddAuthorRequest{})
	f.now = nextDate.Add(time.Hour)
	if err := f.svc.CheckReleased(context.Background()); err != nil {
		t.Fatal(err)
	}
	if evs := f.pub.of(domain.EvItemAvailable); len(evs) != 1 || !evs[0].Data.(domain.ItemEventData).Monitored {
		t.Fatalf("%+v", evs)
	}
}
