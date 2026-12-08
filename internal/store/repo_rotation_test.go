// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/rotation"
)

func TestRotationRoundTripDeleteAndReopen(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s := open(t, dir)
	at := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	full := rotation.Record{DownloadID: 7, Phase: rotation.Probe, Trials: 2, TrialStart: at, TrialBytes: 10,
		Rate: 2.5, Measured: true, LastBytes: 11, LastSeen: at.Add(time.Second), FirstSeen: at.Add(2 * time.Second),
		ProgressAt: at.Add(3 * time.Second), WaitUntil: at.Add(4 * time.Second), SeedsAtTrial: 3, ScrapeSeeds: 4,
		ScrapePeers: 5, ScrapedAt: at.Add(5 * time.Second), DownplayedAt: at.Add(6 * time.Second)}
	empty := rotation.Record{DownloadID: 8, Phase: rotation.Waiting}
	if err := s.Rotation().Save(ctx, []rotation.Record{full, empty}); err != nil {
		t.Fatal(err)
	}
	full.Trials = 3
	if err := s.Rotation().Save(ctx, []rotation.Record{full}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, dir)
	got, err := s.Rotation().All(ctx)
	if err != nil || !reflect.DeepEqual(got[7], full) || !reflect.DeepEqual(got[8], empty) || len(got) != 2 {
		t.Fatalf("%v\n%+v\n%+v", err, got[7], got[8])
	}
	if err := s.Rotation().Delete(ctx, []int64{7, 99}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Rotation().All(ctx); len(got) != 1 || got[8].Phase != rotation.Waiting {
		t.Fatalf("%+v", got)
	}
}

func TestRotationErrorsOnClosedStore(t *testing.T) {
	s := open(t, t.TempDir())
	s.Close()
	ctx := context.Background()
	if _, err := s.Rotation().All(ctx); err == nil {
		t.Fatal("closed store")
	}
	if err := s.Rotation().Save(ctx, []rotation.Record{{DownloadID: 1}}); err == nil {
		t.Fatal("closed store")
	}
	if err := s.Rotation().Delete(ctx, []int64{1}); err == nil {
		t.Fatal("closed store")
	}
}
