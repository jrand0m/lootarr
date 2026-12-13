// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestAddAuthorStoresWorksMonitorsThroughTheProfileAndPublishes(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Formats: []string{"audiobook", "ebook"}, SearchNow: true, Tags: []string{"fav"}})
	if a.Name != "Ada Quill" || a.SortName != "Quill, Ada" || a.Path != filepath.Join(f.root, "Ada Quill") || a.EbookProfile != "ebook" ||
		a.AudiobookProfile != "audiobook" || a.MetadataProfile != "standard" || a.NewWorks != domain.NewWorksAll || !a.Monitored {
		t.Fatalf("%+v", a)
	}
	us := f.unitsByTitle(t, a.ID)
	if len(us) != 6 {
		t.Fatalf("a unit per work and format: %v", us)
	}
	if g := us["Glass Rivers/ebook"]; !g.Monitored || !g.Wanted || !g.AvailablePublished {
		t.Fatalf("published work: %+v", g)
	}
	if !us["Glass Rivers/audiobook"].Monitored || us["The Glass Rivers Omnibus/ebook"].Monitored {
		t.Fatal("collections stay unmonitored under the standard profile")
	}
	if s := us["Salt Engines/ebook"]; !s.Monitored || s.AvailablePublished {
		t.Fatalf("future work monitored, not yet available: %+v", s)
	}
	evs := f.pub.of(domain.EvItemAdded)
	if len(evs) != 1 || !evs[0].Data.(domain.ItemEventData).SearchNow || evs[0].Kind != domain.KindBook || evs[0].Items[0].Title != "Ada Quill" {
		t.Fatalf("%+v", evs)
	}
	again, created, err := f.svc.AddAuthor(context.Background(), AddAuthorRequest{OLID: "OL1A", Formats: []string{"ebook"}})
	if err != nil || created || again.ID != a.ID || len(f.pub.of(domain.EvItemAdded)) != 1 {
		t.Fatalf("adding twice returns the author: %v %v", created, err)
	}
	stored, ok, err := f.st.Books().Author(context.Background(), a.ID)
	if err != nil || !ok || stored.NextRefresh.IsZero() {
		t.Fatalf("refresh scheduled: %+v %v", stored, err)
	}
}

func TestAddAuthorMonitorModes(t *testing.T) {
	cases := map[string]struct {
		req  AddAuthorRequest
		want map[string]bool
	}{
		"future":              {AddAuthorRequest{Monitor: "future"}, map[string]bool{"Glass Rivers": false, "Salt Engines": true}},
		"none":                {AddAuthorRequest{Monitor: "none"}, map[string]bool{"Glass Rivers": false, "Salt Engines": false}},
		"selected":            {AddAuthorRequest{Monitor: "selected", Selected: []string{"OL2W"}}, map[string]bool{"Glass Rivers": false, "The Glass Rivers Omnibus": true}},
		"no metadata profile": {AddAuthorRequest{MetadataProfile: "none"}, map[string]bool{"Glass Rivers": false, "Salt Engines": false}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			a := f.add(t, c.req)
			us := f.unitsByTitle(t, a.ID)
			for title, want := range c.want {
				if got := us[title+"/ebook"].Monitored; got != want {
					t.Errorf("%s: %v", title, got)
				}
			}
		})
	}
}

func TestAddAuthorPagesThroughWorks(t *testing.T) {
	f := newFixture(t)
	f.meta.pageSize = 1
	a := f.add(t, AddAuthorRequest{})
	if us := f.unitsByTitle(t, a.ID); len(us) != 3 {
		t.Fatalf("every page stored: %v", us)
	}
}

func TestAddAuthorRefusesBadInput(t *testing.T) {
	f := newFixture(t)
	cases := map[string]AddAuthorRequest{
		"olId":             {OLID: "OL1W", Formats: []string{"ebook"}},
		"monitor":          {OLID: "OL1A", Formats: []string{"ebook"}, Monitor: "some"},
		"newWorks":         {OLID: "OL1A", Formats: []string{"ebook"}, NewWorks: "later"},
		"formats":          {OLID: "OL1A", Formats: []string{"paper"}},
		"ebookProfile":     {OLID: "OL1A", Formats: []string{"ebook"}, EbookProfile: "audiobook"},
		"audiobookProfile": {OLID: "OL1A", Formats: []string{"ebook"}, AudiobookProfile: "lossless"},
		"metadataProfile":  {OLID: "OL1A", Formats: []string{"ebook"}, MetadataProfile: "gone"},
		"rootFolder":       {OLID: "OL1A", Formats: []string{"ebook"}, RootFolder: "/elsewhere"},
	}
	for field, req := range cases {
		_, _, err := f.svc.AddAuthor(context.Background(), req)
		var fe FieldError
		if !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
	if _, _, err := f.svc.AddAuthor(context.Background(), AddAuthorRequest{OLID: "OL1A"}); err == nil {
		t.Error("no formats accepted")
	}
	if _, _, err := f.svc.AddAuthor(context.Background(), AddAuthorRequest{OLID: "OL7A", Formats: []string{"ebook"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown author: %v", err)
	}
}

func TestAddAuthorUsesTheCacheWhileTheProviderIsDown(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.fetchAuthor(context.Background(), "OL1A"); err != nil {
		t.Fatal(err)
	}
	down := errors.New("provider down")
	f.meta.set(func(m *fakeMeta) { m.err = down })
	if _, err := f.svc.fetchAuthor(context.Background(), "OL1A"); err != nil {
		t.Fatalf("cached record: %v", err)
	}
	if _, err := f.svc.fetchAuthor(context.Background(), "OL5A"); !errors.Is(err, down) {
		t.Fatalf("uncached author while down: %v", err)
	}
	f.noMD = true
	if _, err := f.svc.fetchAuthor(context.Background(), "OL5A"); !errors.Is(err, ErrNoMetadata) {
		t.Fatalf("no provider: %v", err)
	}
}

func TestLookup(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{})
	res, err := f.svc.Lookup(ctx, "glass")
	if err != nil || len(res.Authors) != 2 || res.Authors[0].LibraryID != a.ID || res.Authors[1].LibraryID != 0 || len(res.Works) != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	if w := res.Works[0]; w.LibraryID == 0 || w.AuthorName != "Ada Quill" || w.CoverURL != "https://covers.example/11.jpg" {
		t.Fatalf("%+v", w)
	}
	for _, term := range []string{"isbn:" + isbnGlass, "978-0-306-40615-7", "0306406152"} {
		res, err = f.svc.Lookup(ctx, term)
		if term == "0306406152" {
			if err != nil || len(res.Works) != 0 {
				t.Fatalf("an isbn-10 the provider lacks answers nothing: %+v %v", res, err)
			}
			continue
		}
		if err != nil || len(res.Works) != 1 || res.Works[0].Edition == nil || res.Works[0].Edition.ID != "OL1M" {
			t.Fatalf("%s: %+v %v", term, res, err)
		}
	}
	if res, err = f.svc.Lookup(ctx, "ol:OL1A"); err != nil || len(res.Authors) != 1 || res.Authors[0].LibraryID != a.ID {
		t.Fatalf("%+v %v", res, err)
	}
	if res, err = f.svc.Lookup(ctx, "ol:OL3W"); err != nil || len(res.Works) != 1 || res.Works[0].Title != "Salt Engines" {
		t.Fatalf("%+v %v", res, err)
	}
	var fe FieldError
	for _, bad := range []string{"isbn:123", "ol:nope"} {
		if _, err = f.svc.Lookup(ctx, bad); !errors.As(err, &fe) || fe.Field != "term" {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	f.noMD = true
	if _, err = f.svc.Lookup(ctx, "glass"); !errors.Is(err, ErrNoMetadata) {
		t.Fatal(err)
	}
}

func TestQualityProfileFallsBackToTheFormatDefault(t *testing.T) {
	a := domain.Author{EbookProfile: "gone", AudiobookProfile: "ebook"}
	if QualityProfile(a, domain.FormatEbook).Key() != "ebook" || QualityProfile(a, domain.FormatAudiobook).Key() != "audiobook" {
		t.Fatal("fallback")
	}
	if !ProfileServes("audiobook", domain.FormatAudiobook) || ProfileServes("ebook", domain.FormatAudiobook) || ProfileServes("gone", domain.FormatEbook) {
		t.Fatal("serves")
	}
}

var _ plugin.BookMetadata = (*fakeMeta)(nil)

func TestAddAuthorThatFailsCreatesNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if a, created, err := f.svc.AddAuthor(ctx, AddAuthorRequest{OLID: "OL8A", Formats: []string{"paper"}}); err == nil || created || a.ID != 0 {
		t.Fatalf("a bad request: %+v %v %v", a, created, err)
	}
	if a, created, err := f.svc.AddAuthor(ctx, AddAuthorRequest{OLID: "OL5A", Formats: []string{"ebook"}}); err == nil || created || a.ID != 0 {
		t.Fatalf("an author the provider lacks: %+v %v %v", a, created, err)
	}
}

func TestAddAuthorAddedMeanwhileAnswersTheStoredAuthor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.meta.onAuthor = func() {
		f.meta.onAuthor = nil
		if _, _, err := f.st.Books().AddAuthor(ctx, domain.Author{OLID: "OL1A", Name: "Ada Quill", RootFolder: f.root, Path: f.root + "/Ada Quill",
			EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksNone}, nil); err != nil {
			t.Error(err)
		}
	}
	a, created, err := f.svc.AddAuthor(ctx, AddAuthorRequest{OLID: "OL1A", Formats: []string{"ebook"}})
	if err != nil || created || a.OLID != "OL1A" || len(f.pub.of(domain.EvItemAdded)) != 0 {
		t.Fatalf("%+v %v %v %d", a, created, err, len(f.pub.of(domain.EvItemAdded)))
	}
}
