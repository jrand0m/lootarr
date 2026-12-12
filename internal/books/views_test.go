// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
)

func TestStatusOf(t *testing.T) {
	p, _ := decide.Lookup(domain.KindBook, "ebook")
	w := domain.Work{PublishDate: &past}
	u := domain.BookUnit{ID: 1, Format: domain.FormatEbook, Wanted: true, Monitored: true}
	epub := []domain.LibraryFile{{Quality: "ebook-epub", Size: 10}}
	pdf := []domain.LibraryFile{{Quality: "ebook-pdf", Size: 5}, {Quality: "ebook-epub", Size: 7}}
	cases := []struct {
		w     domain.Work
		u     domain.BookUnit
		files []domain.LibraryFile
		want  string
	}{
		{w, u, epub, StatusHave},
		{w, u, pdf, StatusCutoffUnmet},
		{w, domain.BookUnit{Format: domain.FormatEbook}, nil, StatusNotWanted},
		{domain.Work{PublishDate: &future}, u, nil, StatusUnreleased},
		{w, u, nil, StatusMissing},
	}
	for i, c := range cases {
		if got := StatusOf(p, c.w, c.u, c.files, day0); got.Status != c.want {
			t.Errorf("%d: %s, want %s", i, got.Status, c.want)
		}
	}
	if st := StatusOf(p, w, u, pdf, day0); st.SizeBytes != 12 || st.Parts != 2 || st.Quality != "PDF" {
		t.Fatalf("%+v", st)
	}
	if !CutoffMet(p, decide.CurrentFile{Quality: "ebook-epub"}) || CutoffMet(p, decide.CurrentFile{Quality: "nope"}) {
		t.Fatal("cutoff")
	}
}

func TestSeriesOf(t *testing.T) {
	ws := []domain.Work{{ID: 1, Series: "B", SeriesPosition: "2"}, {ID: 2, Series: "B", SeriesPosition: "1"}, {ID: 3, Series: "A", SeriesPosition: "x"},
		{ID: 4, Series: "A", SeriesPosition: "1.5"}, {ID: 5}, {ID: 6, Series: "B", AliasOf: 2}}
	got := SeriesOf(ws)
	if len(got) != 2 || got[0].Name != "A" || got[0].WorkIDs[0] != 4 || got[1].WorkIDs[0] != 2 || len(got[1].WorkIDs) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestDetailWithFilesAndMerge(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	u := us["Glass Rivers/ebook"]
	file, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: "/b/a.epub", Size: 100, Quality: "ebook-epub"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.Detail(ctx, a.ID)
	if err != nil || d.Works[0].Units[domain.FormatEbook].Status != StatusHave || d.Works[0].CoverURL != "https://covers.example/11.jpg" {
		t.Fatalf("%+v %v", d.Works[0], err)
	}
	wd, err := f.svc.Work(ctx, u.WorkID)
	if err != nil || len(wd.Units) != 1 || len(wd.Units[0].Files) != 1 || wd.Units[0].Files[0].FileID != file.ID || wd.Units[0].Files[0].Quality != "EPUB" {
		t.Fatalf("%+v %v", wd, err)
	}
	omnibus, salt := us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	var fe FieldError
	if _, err = f.svc.Merge(ctx, omnibus, omnibus); !errors.As(err, &fe) {
		t.Fatal(err)
	}
	if _, err = f.svc.Merge(ctx, omnibus, 999); !errors.As(err, &fe) {
		t.Fatal(err)
	}
	if _, err = f.svc.Merge(ctx, 999, salt); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if wd, err = f.svc.Merge(ctx, omnibus, salt); err != nil || wd.Work.ID != salt {
		t.Fatal(err)
	}
	if d, _ = f.svc.Detail(ctx, a.ID); len(d.Works) != 2 {
		t.Fatalf("an alias is not listed: %d", len(d.Works))
	}
	if _, err = f.svc.Detail(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err = f.svc.Work(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	up, err := f.svc.Upcoming(ctx, day0, day0.AddDate(1, 0, 0))
	if err != nil || len(up) != 1 || up[0].Title != "Salt Engines" || up[0].Author != "Ada Quill" {
		t.Fatalf("%+v %v", up, err)
	}
	f.noMD = true
	if d, _ = f.svc.Detail(ctx, a.ID); d.Works[0].CoverURL != "" {
		t.Fatal("no provider, no cover address")
	}
}

func TestEditPatch(t *testing.T) {
	known := func(k string) bool { return k == "standard" || k == "none" }
	s := func(v string) *string { return &v }
	b := func(v bool) *bool { return &v }
	a := domain.Author{EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksAll,
		Monitored: true, Tags: []string{"a"}}
	changed, err := ApplyPatch(&a, Patch{MetadataProfile: s("none"), NewWorks: s("none"), Monitored: b(false),
		Tags: &TagEdit{Add: []string{"b", " ", "a"}, Remove: []string{"a"}}, EbookProfile: s("ebook")}, known)
	if err != nil || len(changed) != 4 || a.MetadataProfile != "none" || a.NewWorks != domain.NewWorksNone || a.Monitored || len(a.Tags) != 1 || a.Tags[0] != "b" {
		t.Fatalf("%v %+v %v", changed, a, err)
	}
	for field, p := range map[string]Patch{
		"ebookProfile": {EbookProfile: s("audiobook")}, "audiobookProfile": {AudiobookProfile: s("ebook")},
		"metadataProfile": {MetadataProfile: s("gone")}, "newWorks": {NewWorks: s("later")},
	} {
		var fe FieldError
		if _, err := ApplyPatch(&a, p, known); !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestEditDeleteAndMonitor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.add(t, AddAuthorRequest{Monitor: "none"})
	if n, err := f.svc.Edit(ctx, []int64{a.ID}, Patch{}); err != nil || n != 0 || len(f.pub.of(domain.EvItemUpdated)) != 0 {
		t.Fatal("an empty patch changes nothing")
	}
	if _, err := f.svc.Edit(ctx, []int64{999}, Patch{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	if n, err := f.svc.SetMonitored(ctx, []int64{u.ID}, true); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, _ := f.svc.SetMonitored(ctx, []int64{u.ID}, true); n != 0 || len(f.pub.of(domain.EvItemUpdated)) != 1 {
		t.Fatal("monitoring twice publishes once")
	}
	if got := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]; !got.Monitored || got.Pin != domain.PinOwner {
		t.Fatalf("%+v", got)
	}
	if _, err := f.svc.SetFormats(ctx, 999, nil); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := f.svc.AddLocalWork(ctx, a.ID, LocalWork{Formats: []string{"ebook"}}); err == nil {
		t.Fatal("a title is required")
	}
	if _, err := f.svc.AddLocalWork(ctx, 999, LocalWork{Title: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := f.svc.AddEdition(ctx, u.WorkID, EditionInput{Format: "paper"}); err == nil {
		t.Fatal("format checked")
	}
	if _, err := f.svc.AddEdition(ctx, u.WorkID, EditionInput{ISBN: "123"}); err == nil {
		t.Fatal("isbn checked")
	}
	if _, err := f.svc.AddEdition(ctx, 999, EditionInput{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: "/b/a.epub", Quality: "ebook-epub"}); err != nil {
		t.Fatal(err)
	}
	f.mode = domain.ModeShadow
	var me domain.ModeError
	if err := f.svc.Delete(ctx, a.ID, true); !errors.As(err, &me) {
		t.Fatal("shadow mode never deletes files")
	}
	f.mode = domain.ModeActive
	if err := f.svc.Delete(ctx, a.ID, true); err != nil {
		t.Fatal(err)
	}
	ev := f.pub.of(domain.EvItemDeleted)
	if len(ev) != 1 || len(ev[0].Items) != 2 || !ev[0].Data.(domain.ItemEventData).FilesDeleted {
		t.Fatalf("%+v", ev)
	}
	if err := f.svc.Delete(ctx, a.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
