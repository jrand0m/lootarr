// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "testing"

func TestParseBookInputs(t *testing.T) {
	for in, want := range map[string]BookFormat{"ebook": FormatEbook, "audiobook": FormatAudiobook} {
		if got, err := ParseBookFormat(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "print", "Ebook"} {
		if _, err := ParseBookFormat(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	if m, err := ParseNewWorksMode(""); err != nil || m != NewWorksAll {
		t.Errorf("new works default: %v %v", m, err)
	}
	if m, err := ParseNewWorksMode("none"); err != nil || m != NewWorksNone {
		t.Errorf("new works none: %v %v", m, err)
	}
	if _, err := ParseNewWorksMode("x"); err == nil {
		t.Error("bad new works mode")
	}
	for in, want := range map[string]BookMonitor{"": BookMonitorAll, "all": BookMonitorAll, "future": BookMonitorFuture, "none": BookMonitorNone, "selected": BookMonitorSelected} {
		if got, err := ParseBookMonitor(in); err != nil || got != want {
			t.Errorf("monitor %q: %v %v", in, got, err)
		}
	}
	if _, err := ParseBookMonitor("latest"); err == nil {
		t.Error("bad monitor accepted")
	}
}

func TestBookRefs(t *testing.T) {
	if r := (Author{ID: 3}).Ref(); r != (ItemRef{Kind: KindBook, ID: 3, Variant: VariantAuthor}) {
		t.Errorf("author ref %+v", r)
	}
	if r := (Work{ID: 4}).Ref(); r != (ItemRef{Kind: KindBook, ID: 4, Variant: VariantWork}) {
		t.Errorf("work ref %+v", r)
	}
	if r := (BookUnit{ID: 5, Format: FormatAudiobook}).Ref(); r != (ItemRef{Kind: KindBook, ID: 5, Variant: "audiobook"}) {
		t.Errorf("unit ref %+v", r)
	}
	if !(BookUnit{Pin: PinOwner}).Pinned() || (BookUnit{}).Pinned() {
		t.Error("pinned")
	}
}

func TestBookMetadataProfileAllows(t *testing.T) {
	std := BookMetadataProfile{Key: "standard", ExcludeCollections: true}
	cases := []struct {
		name string
		p    BookMetadataProfile
		w    Work
		want bool
	}{
		{"standard allows a plain work", std, Work{Pages: 300}, true},
		{"standard excludes a collection", std, Work{Collection: true}, false},
		{"collections allowed when not excluded", BookMetadataProfile{Key: "all"}, Work{Collection: true}, true},
		{"none allows nothing", BookMetadataProfile{Key: "none"}, Work{Pages: 300}, false},
		{"below the minimum pages", BookMetadataProfile{Key: "long", MinPages: 100}, Work{Pages: 99}, false},
		{"at the minimum pages", BookMetadataProfile{Key: "long", MinPages: 100}, Work{Pages: 100}, true},
		{"one page is below the minimum", BookMetadataProfile{Key: "long", MinPages: 100}, Work{Pages: 1}, false},
		{"unknown pages pass", BookMetadataProfile{Key: "long", MinPages: 100}, Work{}, true},
		{"no languages means any", BookMetadataProfile{Key: "x"}, Work{Languages: []string{"fre"}}, true},
		{"language listed", BookMetadataProfile{Key: "x", Languages: []string{"eng", "fre"}}, Work{Languages: []string{"fre"}}, true},
		{"language not listed", BookMetadataProfile{Key: "x", Languages: []string{"eng"}}, Work{Languages: []string{"fre"}}, false},
		{"unknown language passes", BookMetadataProfile{Key: "x", Languages: []string{"eng"}}, Work{}, true},
	}
	for _, c := range cases {
		if got := c.p.Allows(c.w); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestWorkEventItem(t *testing.T) {
	if it := (Work{ID: 2, Title: "Glass Rivers"}).EventItem("Ada Quill"); it.Title != "Ada Quill - Glass Rivers" || it.Ref.Variant != VariantWork {
		t.Errorf("%+v", it)
	}
	if it := (Author{ID: 1, Name: "Ada Quill", Tags: []string{"t"}}).EventItem(); it.Title != "Ada Quill" || it.Tags[0] != "t" {
		t.Errorf("%+v", it)
	}
}

func TestAuthorProfileForPicksTheFormatsProfile(t *testing.T) {
	a := Author{EbookProfile: "epub", AudiobookProfile: "m4b"}
	if a.ProfileFor(FormatAudiobook) != "m4b" || a.ProfileFor(FormatEbook) != "epub" {
		t.Fatalf("audiobook %q ebook %q", a.ProfileFor(FormatAudiobook), a.ProfileFor(FormatEbook))
	}
}
