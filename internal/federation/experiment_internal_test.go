// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/store"
)

var start = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func TestExperimentViewRatesEstimateAndETA(t *testing.T) {
	e := store.FedExperiment{Peer: "ee", Kind: "movie", StartedAt: start}
	tot := store.FedBackfillTotals{Done: 2, DoneBytes: 4e6, HourBytes: 18e5, Fetching: 1, FetchingBytes: 2e6, Pending: 3, Absent: 4, Failed: 5}
	now := start.Add(2 * time.Hour)
	v := experimentView(e, tot, 8e5, now)
	// known: 3 units, 6 MB, 2 MB each; 3 pending estimated at 6 MB
	want := ExperimentView{Peer: "ee", Kind: "movie", StartedAt: start, ItemsTotal: 6, ItemsDone: 2, ItemsRemaining: 4, ItemsMissing: 4,
		ItemsFailed: 5, BytesTotal: 12e6, BytesDone: 48e5, BytesRemaining: 72e5, Estimated: true, Rate: 666, HourRate: 500}
	eta := now.Add(10810 * time.Second) // 7.2 MB at 666 B/s
	want.ETA = &eta
	if !same(v, want) {
		t.Fatalf("got  %+v\nwant %+v", v, want)
	}
}

func same(a, b ExperimentView) bool {
	eq := func(x, y *time.Time) bool { return x == nil && y == nil || x != nil && y != nil && x.Equal(*y) }
	if !eq(a.ETA, b.ETA) || !eq(a.FinishedAt, b.FinishedAt) {
		return false
	}
	a.ETA, b.ETA, a.FinishedAt, b.FinishedAt = nil, nil, nil, nil
	return a == b
}

func TestExperimentViewFinishedAndEarlyAndEmpty(t *testing.T) {
	e := store.FedExperiment{Peer: "ee", Kind: "music", StartedAt: start}
	last := start.Add(30 * time.Minute)
	v := experimentView(e, store.FedBackfillTotals{Done: 3, DoneBytes: 3600, HourBytes: 3600, LastDone: last}, 0, start.Add(3*time.Hour))
	if v.FinishedAt == nil || !v.FinishedAt.Equal(last) || v.ETA != nil || v.BytesRemaining != 0 || v.Estimated ||
		v.Rate != 3600/(3*3600) || v.HourRate != 1 {
		t.Fatalf("finished %+v", v)
	}
	// half an hour in: the hour rate counts over the time that passed
	v = experimentView(e, store.FedBackfillTotals{Done: 1, DoneBytes: 1800, HourBytes: 1800, Pending: 1}, 0, start.Add(30*time.Minute))
	if v.HourRate != 1 || v.Rate != 1 || v.BytesTotal != 3600 || v.FinishedAt != nil || v.ETA == nil ||
		!v.ETA.Equal(start.Add(time.Hour)) {
		t.Fatalf("early %+v", v)
	}
	v = experimentView(e, store.FedBackfillTotals{Pending: 4}, 0, start)
	if v.ItemsTotal != 4 || v.BytesTotal != 0 || v.Rate != 0 || v.HourRate != 0 || v.ETA != nil || v.FinishedAt != nil || !v.Estimated {
		t.Fatalf("nothing known yet %+v", v)
	}
	if v := experimentView(e, store.FedBackfillTotals{}, 0, start.Add(time.Hour)); v.FinishedAt != nil || v.ItemsTotal != 0 {
		t.Fatalf("nothing to fetch is not finished: %+v", v)
	}
}

func TestExperimentViewAtTheEdges(t *testing.T) {
	e := store.FedExperiment{Peer: "ee", Kind: "movie", StartedAt: start}
	now := start.Add(10 * time.Second)
	// one unit left to ask for: its size is an estimate
	if v := experimentView(e, store.FedBackfillTotals{Done: 1, DoneBytes: 10, Pending: 1}, 0, now); !v.Estimated {
		t.Fatalf("one pending unit is estimated: %+v", v)
	}
	// one unit done and nothing left: finished
	last := start.Add(5 * time.Second)
	if v := experimentView(e, store.FedBackfillTotals{Done: 1, DoneBytes: 10, LastDone: last}, 0, now); v.FinishedAt == nil || !v.FinishedAt.Equal(last) {
		t.Fatalf("one unit done finishes: %+v", v)
	}
	// every byte fetched but not imported yet: nothing remains and no end is estimated
	v := experimentView(e, store.FedBackfillTotals{Fetching: 1, FetchingBytes: 100}, 100, now)
	if v.BytesRemaining != 0 || v.ETA != nil || v.FinishedAt != nil || v.Rate != 10 {
		t.Fatalf("all fetched: %+v", v)
	}
	// one byte left: the end is estimated
	v = experimentView(e, store.FedBackfillTotals{Fetching: 1, FetchingBytes: 100}, 99, now)
	if v.BytesRemaining != 1 || v.ETA == nil || !v.ETA.Equal(now) {
		t.Fatalf("one byte left: %+v", v)
	}
}

func TestInflightCountsOnlyTheExperimentsPeerAndKind(t *testing.T) {
	active := []store.FedTransfer{{Peer: "ee", ItemKey: "movie:tmdb:1", Done: 10}, {Peer: "ee", ItemKey: "movie:tmdb:2", Done: 5},
		{Peer: "ff", ItemKey: "movie:tmdb:1", Done: 100}, {Peer: "ee", ItemKey: "tv:tmdb:1", Done: 1000}, {Peer: "ee", ItemKey: "bad", Done: 7}}
	if got := inflightOf(active, store.FedExperiment{Peer: "ee", Kind: "movie"}); got != 15 {
		t.Fatal(got)
	}
}

func TestAskOutcome(t *testing.T) {
	b := store.FedBackfill{Peer: "ee", ItemKey: "movie:tmdb:1", State: store.BackfillPending}
	check := func(name string, got store.FedBackfill, busy bool, state string, retry time.Duration, wantBusy bool) {
		t.Helper()
		wantRetry := time.Time{}
		if retry > 0 {
			wantRetry = start.Add(retry)
		}
		if got.State != state || !got.RetryAt.Equal(wantRetry) || busy != wantBusy {
			t.Fatalf("%s: %+v busy=%v", name, got, busy)
		}
	}
	got, busy := askOutcome(b, nil, true, 70, start)
	check("fetched", got, busy, store.BackfillFetching, 0, false)
	if got.Size != 70 {
		t.Fatalf("size %+v", got)
	}
	got, busy = askOutcome(b, peerdl.ErrPreparing, false, 0, start)
	check("preparing", got, busy, store.BackfillPending, time.Minute, false)
	got, busy = askOutcome(b, errors.New("429 slow down"), false, 0, start)
	check("busy", got, busy, store.BackfillPending, time.Minute, true)
	for _, err := range []error{nil, errRefused, peerdl.ErrNotFound} {
		got, busy := askOutcome(b, err, false, 70, start)
		check(fmt.Sprint(err), got, busy, store.BackfillAbsent, 6*time.Hour, false)
		if got.Size != 0 {
			t.Fatalf("%v: size %+v", err, got)
		}
	}
}

func TestPerSecond(t *testing.T) {
	if perSecond(10, 0) != 0 || perSecond(10, 999*time.Millisecond) != 0 || perSecond(10, time.Second) != 10 || perSecond(10, 2*time.Second) != 5 {
		t.Fatal("per second")
	}
}

func TestFreeSpaceReadsTheNearestExistingFolder(t *testing.T) {
	root := t.TempDir()
	var asked []string
	s := &Service{d: Deps{FreeSpace: func(p string) int64 {
		asked = append(asked, p)
		if p == root {
			return 42
		}
		return 0
	}}}
	free := s.freeSpace(filepath.Join(root, "peer-downloads", "x"))
	if n, err := free(); n != 42 || err != nil || len(asked) != 1 || asked[0] != root {
		t.Fatalf("%d %v %v", n, err, asked)
	}
	if n, err := s.freeSpace(filepath.Join(t.TempDir(), "y"))(); n != 0 || !errors.Is(err, errFreeUnknown) {
		t.Fatalf("unknown: %d %v", n, err)
	}
	one := &Service{d: Deps{FreeSpace: func(string) int64 { return 1 }}}
	if n, err := one.freeSpace(root)(); n != 1 || err != nil {
		t.Fatalf("one byte free: %d %v", n, err)
	}
	if (&Service{}).freeSpace(root) != nil {
		t.Fatal("no port, no check")
	}
}

func TestSettleOutcome(t *testing.T) {
	b := store.FedBackfill{Peer: "ee", ItemKey: "movie:tmdb:1", State: store.BackfillFetching, Size: 9}
	tr := func(st peerdl.State) store.FedTransfer { return store.FedTransfer{State: string(st)} }
	cases := []struct {
		name          string
		t             store.FedTransfer
		ok, wanted    bool
		changed       bool
		state         string
		done, retried bool
	}{
		{"failed", tr(peerdl.StateFailed), true, true, true, store.BackfillFailed, false, false},
		{"running", tr(peerdl.StateDownloading), true, true, false, store.BackfillFetching, false, false},
		{"queued and imported elsewhere", tr(peerdl.StateQueued), true, false, false, store.BackfillFetching, false, false},
		{"completed, not imported", tr(peerdl.StateCompleted), true, true, false, store.BackfillFetching, false, false},
		{"completed and imported", tr(peerdl.StateCompleted), true, false, true, store.BackfillDone, true, false},
		{"removed after import", store.FedTransfer{}, false, false, true, store.BackfillDone, true, false},
		{"removed, still missing", store.FedTransfer{}, false, true, true, store.BackfillPending, false, true},
	}
	for _, tc := range cases {
		got, changed := settleOutcome(b, tc.t, tc.ok, tc.wanted, start)
		if changed != tc.changed || got.State != tc.state || got.DoneAt.Equal(start) != tc.done ||
			got.RetryAt.Equal(start.Add(time.Hour)) != tc.retried || got.Size != 9 {
			t.Fatalf("%s: %+v %v", tc.name, got, changed)
		}
	}
}
