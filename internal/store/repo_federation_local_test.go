// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"testing"
	"time"
)

func TestFederationObservedLookupByLocalRow(t *testing.T) {
	f, ctx := fedStore(t)
	o := FedObserved{ItemKey: "movie:tmdb:1", LocalKind: "movie", LocalID: 7, Projection: `{"monitored":true}`,
		Dots: `["a:movie:1"]`, Pending: `{}`}
	if err := f.PutObserved(ctx, o); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.ObservedByLocal(ctx, "movie", 7)
	if !ok || err != nil || got.ItemKey != o.ItemKey || got.Dots != o.Dots || got.Projection != o.Projection {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	if _, ok, _ := f.ObservedByLocal(ctx, "tv", 7); ok {
		t.Fatal("other kind matched")
	}
	if _, ok, _ := f.ObservedByLocal(ctx, "movie", 0); ok {
		t.Fatal("id 0 means not in the library and is never a lookup key")
	}
}

func TestFederationObservedFlagsAndDefaults(t *testing.T) {
	f, ctx := fedStore(t)
	if err := f.PutObserved(ctx, FedObserved{ItemKey: "tv:tmdb:1", LocalKind: "tv", Projection: `{}`}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := f.Observed(ctx, "tv:tmdb:1")
	if got.Dots != "[]" || got.Pending != "{}" || got.Suppressed || got.ApplyError != "" {
		t.Fatalf("defaults: %+v", got)
	}
	got.Suppressed, got.Pending, got.ApplyError, got.LocalID = true, `{"episode.S01E01.monitored":true}`, "no profile", 3
	if err := f.PutObserved(ctx, got); err != nil {
		t.Fatal(err)
	}
	again, ok, err := f.Observed(ctx, "tv:tmdb:1")
	if !ok || err != nil || !again.Suppressed || again.Pending != got.Pending || again.ApplyError != "no profile" || again.LocalID != 3 {
		t.Fatalf("%+v %v %v", again, ok, err)
	}
	all, err := f.ObservedAll(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("%+v %v", all, err)
	}
	if err := f.DeleteObserved(ctx, "tv:tmdb:1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.Observed(ctx, "tv:tmdb:1"); ok {
		t.Fatal("not deleted")
	}
}

func TestFederationSearchQueueOrderedByDueTime(t *testing.T) {
	f, ctx := fedStore(t)
	t0 := time.UnixMilli(10_000)
	for _, q := range []FedSearch{
		{ItemKey: "movie:x:late", Due: t0.Add(2 * time.Minute), Reason: "bootstrap"},
		{ItemKey: "movie:x:soon", Due: t0.Add(time.Minute), Reason: "hint-wait"},
		{ItemKey: "movie:x:future", Due: t0.Add(time.Hour), Reason: "hint-retry"},
	} {
		if err := f.QueueSearch(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.QueueSearch(ctx, FedSearch{ItemKey: "movie:x:late", Due: t0.Add(3 * time.Minute), Reason: "bootstrap"}); err != nil {
		t.Fatal(err)
	}
	due, err := f.DueSearches(ctx, t0.Add(10*time.Minute), 10)
	if err != nil || len(due) != 2 || due[0].ItemKey != "movie:x:soon" || due[1].ItemKey != "movie:x:late" ||
		!due[1].Due.Equal(t0.Add(3*time.Minute)) || due[0].Reason != "hint-wait" {
		t.Fatalf("%+v %v", due, err)
	}
	if one, _ := f.DueSearches(ctx, t0.Add(10*time.Minute), 1); len(one) != 1 {
		t.Fatalf("limit: %+v", one)
	}
	if err := f.DequeueSearch(ctx, "movie:x:soon"); err != nil {
		t.Fatal(err)
	}
	if due, _ = f.DueSearches(ctx, t0.Add(10*time.Minute), 10); len(due) != 1 {
		t.Fatalf("%+v", due)
	}
	if err := f.QueueSearch(ctx, FedSearch{ItemKey: "k", Due: t0, Reason: "bogus"}); err == nil {
		t.Fatal("unknown reason must be rejected")
	}
}

func TestFederationFileSums(t *testing.T) {
	f, ctx := fedStore(t)
	s := FedFileSum{FileID: 4, Size: 100, MTimeNS: 1234567890123, SHA256: "ab", ComputedAt: time.UnixMilli(50)}
	if err := f.PutFileSum(ctx, s); err != nil {
		t.Fatal(err)
	}
	s.SHA256 = "cd"
	if err := f.PutFileSum(ctx, s); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.FileSum(ctx, 4)
	if !ok || err != nil || got.SHA256 != "cd" || got.MTimeNS != s.MTimeNS || got.Size != 100 || !got.ComputedAt.Equal(s.ComputedAt) {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	if err := f.DeleteFileSum(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.FileSum(ctx, 4); ok {
		t.Fatal("not deleted")
	}
}

func transfer(client string) FedTransfer {
	return FedTransfer{ClientID: client, ItemKey: "movie:tmdb:1", Peer: "b", Category: "movies", Folder: "/stage/1",
		State: "queued", Size: 100, CreatedAt: time.UnixMilli(1), UpdatedAt: time.UnixMilli(1)}
}

func TestFederationTransfersByClientID(t *testing.T) {
	f, ctx := fedStore(t)
	if err := f.PutTransfer(ctx, transfer("c1")); err != nil {
		t.Fatal(err)
	}
	if err := f.PutTransfer(ctx, transfer("c2")); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.TransferByClient(ctx, "c1")
	if !ok || err != nil || got.ID == 0 || got.Manifest != "{}" || got.State != "queued" || got.Size != 100 {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	if err := f.SetTransferProgress(ctx, "c1", FedProgress{State: "downloading", Done: 40, Attempts: 1, Error: "e", At: time.UnixMilli(9)}); err != nil {
		t.Fatal(err)
	}
	got, _, _ = f.TransferByClient(ctx, "c1")
	if got.State != "downloading" || got.Done != 40 || got.Attempts != 1 || got.Error != "e" || !got.UpdatedAt.Equal(time.UnixMilli(9)) || got.Peer != "b" {
		t.Fatalf("%+v", got)
	}
	active, err := f.TransfersIn(ctx, "downloading", "stalled")
	if err != nil || len(active) != 1 || active[0].ClientID != "c1" {
		t.Fatalf("%+v %v", active, err)
	}
	if err := f.PutTransfer(ctx, FedTransfer{ClientID: "c3", State: "bogus"}); err == nil {
		t.Fatal("unknown state must be rejected")
	}
	if err := f.DeleteTransfer(ctx, "c2"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.TransferByClient(ctx, "c2"); ok {
		t.Fatal("not deleted")
	}
}

func TestFederationPutTransferKeepsProgressOfExistingJob(t *testing.T) {
	f, ctx := fedStore(t)
	_ = f.PutTransfer(ctx, transfer("c1"))
	_ = f.SetTransferProgress(ctx, "c1", FedProgress{State: "downloading", Done: 40, At: time.UnixMilli(5)})
	again := transfer("c1")
	again.Manifest = `{"files":[]}`
	if err := f.PutTransfer(ctx, again); err != nil {
		t.Fatal(err)
	}
	got, _, _ := f.TransferByClient(ctx, "c1")
	if got.Done != 40 || got.State != "downloading" || got.Manifest != `{"files":[]}` {
		t.Fatalf("%+v", got)
	}
}

func TestFederationOffers(t *testing.T) {
	f, ctx := fedStore(t)
	o := FedOffer{ItemKey: "movie:tmdb:1", Peer: "b", Reason: "stalled", Quality: "1080p", CreatedAt: time.UnixMilli(3)}
	for _, x := range []FedOffer{o, {ItemKey: "movie:tmdb:1", Peer: "c", Reason: "not-found", CreatedAt: time.UnixMilli(2)}} {
		if err := f.PutOffer(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	o.Reason = "not-found"
	if err := f.PutOffer(ctx, o); err != nil {
		t.Fatal(err)
	}
	got, err := f.Offers(ctx, "movie:tmdb:1")
	if err != nil || len(got) != 2 || got[0].Peer != "b" || got[0].Reason != "not-found" || got[0].Quality != "1080p" {
		t.Fatalf("%+v %v", got, err)
	}
	all, _ := f.AllOffers(ctx)
	if len(all) != 2 {
		t.Fatalf("%+v", all)
	}
	if err := f.DeleteOffer(ctx, "movie:tmdb:1", "", "b"); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.Offers(ctx, "movie:tmdb:1"); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	if err := f.PutOffer(ctx, FedOffer{ItemKey: "k", Peer: "p", Reason: "bogus"}); err == nil {
		t.Fatal("unknown reason must be rejected")
	}
}

func TestFederationSearchQueuedAndNextDue(t *testing.T) {
	f, ctx := fedStore(t)
	if _, ok, err := f.NextSearch(ctx); ok || err != nil {
		t.Fatalf("empty queue: %v %v", ok, err)
	}
	t0 := time.UnixMilli(50_000)
	_ = f.QueueSearch(ctx, FedSearch{ItemKey: "movie:x:b", Due: t0.Add(time.Hour), Reason: "hint-wait"})
	_ = f.QueueSearch(ctx, FedSearch{ItemKey: "movie:x:a", Due: t0, Reason: "bootstrap"})
	if next, ok, err := f.NextSearch(ctx); !ok || err != nil || next.ItemKey != "movie:x:a" || !next.Due.Equal(t0) {
		t.Fatalf("next %+v %v %v", next, ok, err)
	}
	for key, want := range map[string]bool{"movie:x:a": true, "movie:x:b": true, "movie:x:c": false} {
		if got, err := f.SearchQueued(ctx, key); err != nil || got != want {
			t.Errorf("%s: %v %v", key, got, err)
		}
	}
}

func TestFederationTransferKeepsTheDownloadItReplaces(t *testing.T) {
	f, ctx := fedStore(t)
	j := transfer("c1")
	j.Replaces = 77
	if err := f.PutTransfer(ctx, j); err != nil {
		t.Fatal(err)
	}
	_ = f.SetTransferProgress(ctx, "c1", FedProgress{State: "completed", Done: 100, At: time.UnixMilli(5)})
	got, _, _ := f.TransferByClient(ctx, "c1")
	done, _ := f.TransfersIn(ctx, "completed")
	if got.Replaces != 77 || len(done) != 1 || done[0].Replaces != 77 {
		t.Fatalf("%+v %+v", got, done)
	}
}
