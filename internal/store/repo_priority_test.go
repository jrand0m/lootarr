// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestPrioritiesRoundTripMoveDeleteAndReopen(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s := open(t, dir)
	r := s.Priorities()
	id, err := r.Create(ctx, 7, []byte(`{"step":"pinned"}`))
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	if _, err := r.Create(ctx, 7, []byte(`{}`)); err == nil {
		t.Fatal("one priority per download")
	}
	id2, _ := r.Create(ctx, 8, []byte(`{"step":"asked"}`))
	if err := r.Save(ctx, PriorityRow{ID: id, DownloadID: 9, Data: []byte(`{"step":"more_seeders"}`)}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, dir)
	r = s.Priorities()
	got, err := r.All(ctx)
	want := []PriorityRow{{ID: id, DownloadID: 9, Data: []byte(`{"step":"more_seeders"}`)}, {ID: id2, DownloadID: 8, Data: []byte(`{"step":"asked"}`)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %+v", err, got)
	}
	if err := r.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.All(ctx); len(got) != 1 || got[0].ID != id2 {
		t.Fatalf("%+v", got)
	}
	if id3, _ := r.Create(ctx, 9, []byte(`{}`)); id3 <= id2 {
		t.Fatalf("ids are never reused: %d", id3)
	}
}

func TestRescuePairs(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Priorities()
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if err := r.AddPairs(ctx, RescuePair{DownloadID: 1, Group: 5, ReplacedBy: 2, CreatedAt: at}, RescuePair{DownloadID: 2, Group: 5, CreatedAt: at},
		RescuePair{DownloadID: 3, Group: 6, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := r.AddPairs(ctx, RescuePair{DownloadID: 2, Group: 5, ReplacedBy: 4, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Pairs(ctx)
	if err != nil || len(got) != 3 || got[1] != (RescuePair{DownloadID: 2, Group: 5, ReplacedBy: 4, CreatedAt: at}) {
		t.Fatalf("%v %+v", err, got)
	}
	if err := r.DeletePairs(ctx, []int64{1, 2}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Pairs(ctx); len(got) != 1 || got[0].DownloadID != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestRescueSearchesArePrunedAfterAnHour(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Priorities()
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for _, x := range []RescueSearch{{At: at, Priority: 1, Item: "movie:1"}, {At: at.Add(30 * time.Minute), Priority: 2, Item: "tv:4"},
		{At: at.Add(61 * time.Minute), Priority: 1, Item: "movie:1"}} {
		if err := r.AddSearch(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.Searches(ctx, time.Time{})
	if err != nil || len(got) != 2 || got[0] != (RescueSearch{At: at.Add(30 * time.Minute), Priority: 2, Item: "tv:4"}) {
		t.Fatalf("%v %+v", err, got)
	}
	if got, _ := r.Searches(ctx, at.Add(time.Hour)); len(got) != 1 {
		t.Fatalf("since: %+v", got)
	}
}
func TestLinkedItems(t *testing.T) {
	a, b := domain.ItemRef{Kind: domain.KindTV, ID: 1}, domain.ItemRef{Kind: domain.KindTV, ID: 2}
	d := StoredDownload{Download: domain.Download{Links: []domain.DownloadLink{{Item: a}, {Item: b}}}}
	if got := d.LinkedItems(); len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("%v", got)
	}
}
