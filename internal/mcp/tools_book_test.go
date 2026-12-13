// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"testing"

	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// fakeBooks is a books library with one work whose units are 7 (ebook) and
// 8 (audiobook).
type fakeBooks struct {
	reqs      []books.AddWorkRequest
	monitored map[int64]bool
	err       error
}

func (f *fakeBooks) AddWork(_ context.Context, req books.AddWorkRequest) (books.WorkDetail, bool, error) {
	if f.err != nil {
		return books.WorkDetail{}, false, f.err
	}
	f.reqs = append(f.reqs, req)
	created := false
	d := books.WorkDetail{Work: domain.Work{ID: 3, Title: "Glass Rivers"}}
	for _, fm := range req.Formats {
		id := map[string]int64{"ebook": 7, "audiobook": 8}[fm]
		created = created || !f.monitored[id]
		f.monitored[id] = true
		d.Units = append(d.Units, books.UnitStatus{UnitID: id, Format: domain.BookFormat(fm)})
	}
	return d, created, nil
}

func (f *fakeBooks) Unit(_ context.Context, id int64) (store.UnitView, error) {
	if id != 7 && id != 8 {
		return store.UnitView{}, books.ErrNotFound
	}
	format := map[int64]domain.BookFormat{7: domain.FormatEbook, 8: domain.FormatAudiobook}[id]
	return store.UnitView{Author: domain.Author{Name: "Ada Quill", Monitored: true}, Work: domain.Work{ID: 3, Title: "Glass Rivers"},
		Unit: domain.BookUnit{ID: id, WorkID: 3, Format: format, Wanted: true, Monitored: f.monitored[id]}}, nil
}

func (f *fakeBooks) SetMonitored(_ context.Context, ids []int64, on bool) (int, error) {
	for _, id := range ids {
		f.monitored[id] = on
	}
	return len(ids), nil
}

func TestRequestBook(t *testing.T) {
	h := newHarness(t)
	fb := &fakeBooks{monitored: map[int64]bool{}}
	running := false
	h.s.d.Books = func() Books {
		if !running {
			return nil
		}
		return fb
	}
	h.fails(t, "request_book", map[string]any{"isbn": "9780306406157"}, "book is disabled")
	h.modes[domain.KindBook] = domain.ModeActive
	h.fails(t, "request_book", map[string]any{"isbn": "9780306406157"}, "book is disabled")
	running = true
	fb.err = books.ErrNoMetadata
	h.fails(t, "request_book", map[string]any{"isbn": "9780306406157"}, "Settings › Metadata")
	fb.err = nil
	h.fails(t, "request_book", map[string]any{}, "isbn")
	h.ok(t, "request_book", map[string]any{"isbn": "9780306406157"}, "requested: Ada Quill - Glass Rivers (ebook)")
	if r := fb.reqs[0]; r.ISBN != "9780306406157" || len(r.Formats) != 1 || !r.SearchNow || r.EbookProfile != "ebook" ||
		r.AudiobookProfile != "audiobook" || r.MetadataProfile != "standard" {
		t.Fatalf("%+v", r)
	}
	h.ok(t, "request_book", map[string]any{"isbn": "9780306406157"}, "already in the library")
	h.ok(t, "request_book", map[string]any{"openLibraryId": "OL1W", "format": "both"}, "requested: Ada Quill - Glass Rivers (audiobook)")
	if r := fb.reqs[2]; r.OLID != "OL1W" || len(r.Formats) != 2 {
		t.Fatalf("both formats: %+v", r)
	}
	h.ok(t, "request_status", map[string]any{"kind": "book", "id": 7}, "Ada Quill - Glass Rivers (ebook)")
	h.fails(t, "request_status", map[string]any{"kind": "book"}, "unit id")
	h.fails(t, "request_status", map[string]any{"kind": "book", "id": 99}, "not found")
	h.ok(t, "cancel_request", map[string]any{"kind": "book", "id": 8}, "cancelled")
	if fb.monitored[8] {
		t.Fatal("cancel unmonitors the unit")
	}
	h.fails(t, "get_item", map[string]any{"kind": "book", "id": 1}, "do not list books yet")
}

func TestBookStatus(t *testing.T) {
	h := newHarness(t)
	fb := &fakeBooks{monitored: map[int64]bool{8: true}}
	h.s.d.Books = func() Books { return fb }
	h.modes[domain.KindBook] = domain.ModeActive
	cases := []struct {
		id          int64
		monitored   bool
		files, have int
	}{
		{7, false, 0, 0}, // the author is monitored, the unit is not
		{8, true, 2, 1},  // two parts are one copy
	}
	for _, c := range cases {
		st, refs, err := h.s.bookStatus(t.Context(), target{ID: c.id})
		if err != nil || st.Monitored != c.monitored || st.Wanted != 1 || len(st.Files) != c.files || st.Have != c.have ||
			len(refs) != 1 || refs[0].Kind != domain.KindBook || refs[0].ID != c.id {
			t.Errorf("unit %d: %+v %v %v", c.id, st, refs, err)
		}
	}
}
