// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestFederationCountChangesAfterVectorAndKinds(t *testing.T) {
	f, ctx := fedStore(t)
	for _, c := range []FedChange{chg("a", "movie", 1), chg("a", "movie", 2), chg("b", "movie", 1), chg("a", "tv", 1)} {
		if _, err := f.AppendChange(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	n, err := f.CountChangesAfter(ctx, FedVector{{"a", "movie"}: 1}, []domain.MediaKind{domain.KindMovie})
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	if n, _ := f.CountChangesAfter(ctx, nil, nil); n != 4 {
		t.Fatalf("everything: %d", n)
	}
}

func TestFederationRecentChangesNewestFirstWithOffset(t *testing.T) {
	f, ctx := fedStore(t)
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for i, c := range []FedChange{chg("a", "movie", 1), chg("a", "movie", 2), chg("b", "tv", 1)} {
		c.ReceivedAt = base.Add(time.Duration(i) * time.Minute)
		if _, err := f.AppendChange(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.RecentChanges(ctx, 0, 2)
	if err != nil || len(got) != 2 || got[0].Origin != "b" || got[1].Counter != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	got, _ = f.RecentChanges(ctx, 2, 2)
	if len(got) != 1 || got[0].Counter != 1 || got[0].Origin != "a" {
		t.Fatalf("second page %+v", got)
	}
}

func TestFederationChangesAfterStaysWithinTheLimitAcrossStreams(t *testing.T) {
	f, ctx := fedStore(t)
	for _, c := range []FedChange{chg("a", "movie", 1), chg("a", "movie", 2), chg("b", "movie", 1), chg("b", "movie", 2),
		chg("b", "movie", 3), chg("b", "movie", 4), chg("b", "movie", 5)} {
		if _, err := f.AppendChange(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.ChangesAfter(ctx, nil, nil, 3)
	if err != nil || len(got) != 3 {
		t.Fatalf("%d changes %v", len(got), err)
	}
}

func TestFederationLogFailuresAreReportedWithNothingAdded(t *testing.T) {
	f, ctx := fedStore(t)
	if err := f.s.exec(ctx, "DROP TABLE fed_changes"); err != nil {
		t.Fatal(err)
	}
	if added, err := f.AppendChange(ctx, chg("a", "movie", 1)); added || err == nil {
		t.Fatalf("added %v err %v", added, err)
	}
	if n, err := f.CountChangesAfter(ctx, nil, nil); n != 0 || err == nil {
		t.Fatalf("count %d err %v", n, err)
	}
}

func TestFederationCountFailureAfterListingStreamsCountsNothing(t *testing.T) {
	f, ctx := fedStore(t)
	if err := f.s.exec(ctx, "DROP TABLE fed_changes"); err != nil {
		t.Fatal(err)
	}
	// a log whose rows cannot be counted by counter
	if err := f.s.exec(ctx, "CREATE VIEW fed_changes AS SELECT 'a' AS origin, 'movie' AS kind"); err != nil {
		t.Fatal(err)
	}
	if n, err := f.CountChangesAfter(ctx, nil, nil); n != 0 || err == nil {
		t.Fatalf("count %d err %v", n, err)
	}
}
