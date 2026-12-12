// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"testing"
	"time"
)


func TestBackfillAddsOnceAndListsDueUnitsInOrder(t *testing.T) {
	f, ctx := fedStore(t)
	rows := []FedBackfill{
		{Peer: "ee", ItemKey: "music:mb:b", Unit: "u2", Kind: "music", State: BackfillPending},
		{Peer: "ee", ItemKey: "music:mb:a", Unit: "u1", Kind: "music", State: BackfillPending},
		{Peer: "ee", ItemKey: "music:mb:c", Unit: "u3", Kind: "music", State: BackfillAbsent, RetryAt: t0.Add(time.Hour)},
		{Peer: "ff", ItemKey: "music:mb:a", Unit: "u1", Kind: "music", State: BackfillPending},
	}
	for _, b := range rows {
		if err := f.AddBackfill(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	// adding again keeps the row as it is
	if err := f.AddBackfill(ctx, FedBackfill{Peer: "ee", ItemKey: "music:mb:b", Unit: "u2", Kind: "music", State: BackfillDone}); err != nil {
		t.Fatal(err)
	}
	due, err := f.DueBackfill(ctx, "ee", t0, 10)
	if err != nil || len(due) != 2 || due[0].ItemKey != "music:mb:a" || due[1].ItemKey != "music:mb:b" || due[1].State != BackfillPending {
		t.Fatalf("due %+v %v", due, err)
	}
	if due, _ := f.DueBackfill(ctx, "ee", t0, 1); len(due) != 1 {
		t.Fatalf("limit: %+v", due)
	}
	// the absent unit is probed again once its retry time came
	if due, _ := f.DueBackfill(ctx, "ee", t0.Add(time.Hour), 10); len(due) != 3 {
		t.Fatalf("retry: %+v", due)
	}
}

func TestBackfillSetClearAndFetchingList(t *testing.T) {
	f, ctx := fedStore(t)
	a := FedBackfill{Peer: "ee", ItemKey: "movie:tmdb:1", Kind: "movie", State: BackfillPending}
	b := FedBackfill{Peer: "ee", ItemKey: "movie:tmdb:2", Kind: "movie", State: BackfillPending}
	c := FedBackfill{Peer: "ee", ItemKey: "tv:tmdb:3", Unit: "S01E01", Kind: "tv", State: BackfillPending}
	for _, r := range []FedBackfill{a, b, c} {
		_ = f.AddBackfill(ctx, r)
	}
	a.State, a.Size = BackfillFetching, 700
	if err := f.SetBackfill(ctx, a); err != nil {
		t.Fatal(err)
	}
	got, err := f.BackfillIn(ctx, BackfillFetching)
	if err != nil || len(got) != 1 || got[0].Size != 700 || got[0].ItemKey != a.ItemKey {
		t.Fatalf("%+v %v", got, err)
	}
	if err := f.ClearBackfill(ctx, "ee", "movie"); err != nil {
		t.Fatal(err)
	}
	if due, _ := f.DueBackfill(ctx, "ee", t0, 10); len(due) != 1 || due[0].Kind != "tv" {
		t.Fatalf("clear removes the kind's waiting rows only: %+v", due)
	}
	if got, _ := f.BackfillIn(ctx, BackfillFetching); len(got) != 1 {
		t.Fatal("clear keeps rows that are fetching")
	}
	if err := f.DeleteBackfill(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.BackfillIn(ctx, BackfillFetching); len(got) != 0 {
		t.Fatal("deleted")
	}
}

func TestBackfillTotalsCountSinceTheStart(t *testing.T) {
	f, ctx := fedStore(t)
	add := func(key, kind, state string, size int64, done time.Time) {
		t.Helper()
		b := FedBackfill{Peer: "ee", ItemKey: key, Kind: kind, State: state, Size: size, DoneAt: done}
		if err := f.AddBackfill(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	add("movie:tmdb:1", "movie", BackfillDone, 100, t0.Add(-time.Minute)) // before the start
	add("movie:tmdb:2", "movie", BackfillDone, 200, t0.Add(10*time.Minute))
	add("movie:tmdb:3", "movie", BackfillDone, 400, t0.Add(90*time.Minute))
	add("movie:tmdb:4", "movie", BackfillFetching, 800, time.Time{})
	add("movie:tmdb:5", "movie", BackfillPending, 0, time.Time{})
	add("movie:tmdb:6", "movie", BackfillPending, 0, time.Time{})
	add("movie:tmdb:7", "movie", BackfillAbsent, 0, time.Time{})
	add("movie:tmdb:8", "movie", BackfillFailed, 0, time.Time{})
	add("music:mb:9", "music", BackfillDone, 5, t0.Add(time.Minute))
	got, err := f.BackfillTotals(ctx, "ee", "movie", t0, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := FedBackfillTotals{Done: 2, DoneBytes: 600, HourBytes: 400, Fetching: 1, FetchingBytes: 800, Pending: 2, Absent: 1, Failed: 1,
		LastDone: t0.Add(90 * time.Minute)}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if empty, err := f.BackfillTotals(ctx, "ff", "movie", t0, t0); err != nil || empty != (FedBackfillTotals{}) {
		t.Fatalf("%+v %v", empty, err)
	}
}

func TestExperimentsKeepOneStartPerPeerAndKind(t *testing.T) {
	f, ctx := fedStore(t)
	for _, e := range []FedExperiment{{Peer: "ee", Kind: "music", StartedAt: t0}, {Peer: "ee", Kind: "movie", StartedAt: t0},
		{Peer: "ee", Kind: "music", StartedAt: t0.Add(time.Hour)}} {
		if err := f.PutExperiment(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.Experiments(ctx)
	if err != nil || len(got) != 2 || got[0].Kind != "movie" || got[1].Kind != "music" || !got[1].StartedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("%+v %v", got, err)
	}
}
