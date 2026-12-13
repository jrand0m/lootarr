// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

var (
	day0     = time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	past     = day0.AddDate(-3, 0, 0)
	future   = day0.AddDate(1, 0, 0)
	standard = domain.BookMetadataProfile{Key: "standard", ExcludeCollections: true}
	noneProf = domain.BookMetadataProfile{Key: "none", ExcludeCollections: true}
)

func TestIsCollection(t *testing.T) {
	cases := map[string]plugin.BookWorkRecord{
		"subject collections":  {Title: "Tales", Subjects: []string{"Fiction", "Collections"}},
		"subject anthologies":  {Title: "Tales", Subjects: []string{"Anthologies"}},
		"omnibus":              {Title: "The Rivers Omnibus"},
		"box set":              {Title: "Water Cycle Box Set"},
		"collected":            {Title: "Collected Stories"},
		"complete works":       {Title: "The Complete Works"},
		"numbered books range": {Title: "Water Cycle Books 1-3"},
	}
	for name, r := range cases {
		if !IsCollection(r) {
			t.Errorf("%s: not a collection", name)
		}
	}
	for _, r := range []plugin.BookWorkRecord{{Title: "Glass Rivers", Subjects: []string{"Fiction"}}, {Title: "Book of Days"}} {
		if IsCollection(r) {
			t.Errorf("%q is a collection", r.Title)
		}
	}
}

func TestMergeWorks(t *testing.T) {
	existing := []domain.Work{
		{ID: 1, OLID: "OL1W", Title: "Glass Rivers", FirstYear: 1998},
		{ID: 2, Local: true, Title: "Notes"},
		{ID: 3, OLID: "OL9W", Title: "Old Name", AliasOf: 1},
	}
	when := time.Date(2003, 4, 5, 0, 0, 0, 0, time.UTC)
	recs := []plugin.BookWorkRecord{
		{ID: "OL1W", Title: "Glass Rivers", FirstYear: 1999, AuthorIDs: []string{"OL1A", "OL2A"}},
		{ID: "OL2W", Title: "The Salt Engines", FirstYear: 2003, FirstPublished: &when, Languages: []string{"eng"}, PagesMedian: 200,
			Series: "Cycle", SeriesPosition: "2", CoverID: "7", Subjects: []string{"Collections"}},
		{ID: "OL2W", Title: "repeat"},
		{ID: "OL5W", Title: "glass rivers!"},
		{ID: "OL9W", Title: "Old Name Revised"},
		{ID: "OL6W", Title: "Notes"},
	}
	got := MergeWorks("OL1A", existing, recs)
	if len(got) != 4 {
		t.Fatalf("one row per work, duplicates folded: %+v", got)
	}
	if got[0].Work.OLID != "OL1W" || got[0].New || got[0].Work.FirstYear != 1999 || len(got[0].Work.OtherAuthors) != 1 || got[0].Work.OtherAuthors[0] != "OL2A" {
		t.Fatalf("changed year updated, other author kept: %+v", got[0])
	}
	w := got[1].Work
	if !got[1].New || w.SortTitle != "Salt Engines" || w.PublishDate != &when || w.Pages != 200 || w.Series != "Cycle" || w.SeriesPosition != "2" ||
		w.CoverID != "7" || !w.Collection || w.Languages[0] != "eng" {
		t.Fatalf("new work: %+v", got[1])
	}
	if got[2].Work.OLID != "OL9W" || got[2].New || got[2].Work.Title != "Old Name Revised" {
		t.Fatalf("an alias's id is updated, never re-created: %+v", got[2])
	}
	if got[3].Work.OLID != "OL6W" || !got[3].New {
		t.Fatalf("a provider work titled like a local one is its own row: %+v", got[3])
	}
}

func TestOrderWorks(t *testing.T) {
	ws := []domain.Work{{Title: "B", SortTitle: "B"}, {Title: "Z", SortTitle: "Z", FirstYear: 2001}, {Title: "A", SortTitle: "A", FirstYear: 2001},
		{Title: "Old", SortTitle: "Old", FirstYear: 1990}}
	OrderWorks(ws)
	if ws[0].Title != "Old" || ws[1].Title != "A" || ws[2].Title != "Z" || ws[3].Title != "B" {
		t.Fatalf("%+v", ws)
	}
	if SortTitle("The Glass Rivers") != "Glass Rivers" || SortTitle("A Map") != "Map" || SortTitle("An Owl") != "Owl" || SortTitle("Theory") != "Theory" {
		t.Fatal("sort title")
	}
}

func TestApplyMonitor(t *testing.T) {
	old := domain.Work{OLID: "OL1W", PublishDate: &past}
	next := domain.Work{OLID: "OL2W", PublishDate: &future}
	coll := domain.Work{OLID: "OL3W", Collection: true}
	cases := []struct {
		mode domain.BookMonitor
		p    domain.BookMetadataProfile
		w    domain.Work
		want bool
	}{
		{domain.BookMonitorAll, standard, old, true},
		{domain.BookMonitorAll, standard, coll, false},
		{domain.BookMonitorAll, noneProf, old, false},
		{domain.BookMonitorFuture, standard, old, false},
		{domain.BookMonitorFuture, standard, next, true},
		{domain.BookMonitorFuture, noneProf, next, false},
		{domain.BookMonitorNone, standard, old, false},
		{domain.BookMonitorSelected, noneProf, old, true},
		{domain.BookMonitorSelected, standard, coll, true},
		{domain.BookMonitorSelected, standard, next, false},
	}
	selected := map[string]bool{"OL1W": true, "OL3W": true}
	for i, c := range cases {
		if got := ApplyMonitor(c.mode, c.p, c.w, selected, day0); got != c.want {
			t.Errorf("%d %s %s %s: %v", i, c.mode, c.p.Key, c.w.OLID, got)
		}
	}
}

func TestNewWorkMonitored(t *testing.T) {
	added := day0.AddDate(0, -1, 0)
	before, after := added.AddDate(0, 0, -1), added.AddDate(0, 0, 1)
	cases := []struct {
		mode domain.NewWorksMode
		p    domain.BookMetadataProfile
		w    domain.Work
		want bool
	}{
		{domain.NewWorksAll, standard, domain.Work{}, true},
		{domain.NewWorksAll, noneProf, domain.Work{}, false},
		{domain.NewWorksAll, standard, domain.Work{Collection: true}, false},
		{domain.NewWorksNew, standard, domain.Work{PublishDate: &after}, true},
		{domain.NewWorksNew, standard, domain.Work{PublishDate: &before}, false},
		{domain.NewWorksNew, standard, domain.Work{}, false},
		{domain.NewWorksNone, standard, domain.Work{PublishDate: &after}, false},
	}
	for i, c := range cases {
		if got := NewWorkMonitored(c.mode, c.p, c.w, added); got != c.want {
			t.Errorf("%d: %v", i, got)
		}
	}
}

func TestIsPublishedAndUnits(t *testing.T) {
	if !IsPublished(domain.Work{}, day0) || !IsPublished(domain.Work{PublishDate: &day0}, day0) || IsPublished(domain.Work{PublishDate: &future}, day0) {
		t.Fatal("published")
	}
	us := UnitsFor([]domain.BookFormat{domain.FormatEbook, domain.FormatAudiobook}, true)
	if len(us) != 2 || us[0].Format != domain.FormatEbook || !us[1].Monitored || !us[1].Wanted {
		t.Fatalf("%+v", us)
	}
}

func TestMergeWorksFoldsOnlyTitlesOfLiveProviderWorks(t *testing.T) {
	existing := []domain.Work{{ID: 1, OLID: "OL1W", Title: "Glass Rivers"}, {ID: 2, OLID: "OL2W", Title: "Salt Engines", AliasOf: 3}}
	recs := []plugin.BookWorkRecord{{ID: "OL9W", Title: "Glass Rivers"}, {ID: "OL8W", Title: "Salt Engines"}}
	got := MergeWorks("OL1A", existing, recs)
	if len(got) != 1 || got[0].Work.OLID != "OL8W" || !got[0].New {
		t.Fatalf("a live work's title folds a duplicate, an alias's title does not: %+v", got)
	}
}

func TestOrderWorksPutsUnknownYearsLast(t *testing.T) {
	ws := []domain.Work{{Title: "none"}, {Title: "late", FirstYear: 2001}, {Title: "early", FirstYear: 1}}
	OrderWorks(ws)
	if ws[0].Title != "early" || ws[1].Title != "late" || ws[2].Title != "none" {
		t.Fatalf("%+v", ws)
	}
}
