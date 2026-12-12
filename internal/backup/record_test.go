// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"errors"
	"testing"
)

func TestRestoreRecordTransitions(t *testing.T) {
	r, err := Mark(nil, "a.tar.gz", ByUser, at)
	if err != nil || r.State != Pending || r.Archive != "a.tar.gz" || r.RequestedBy != ByUser || !r.RequestedAt.Equal(at) || !r.CanCancel() {
		t.Fatalf("mark: %+v %v", r, err)
	}
	again, err := Mark(&r, "b.tar.gz", ByCLI, at)
	if err != nil || again.Archive != "b.tar.gz" || again.RequestedBy != ByCLI {
		t.Fatalf("mark again: %+v %v", again, err)
	}
	if _, err := r.Finish(at); !errors.Is(err, ErrTransition) {
		t.Fatal("finish from pending")
	}
	ap, err := r.Apply("before.tar.gz", Manifest{LootarrVersion: "0.17.0", SchemaVersion: 430})
	if err != nil || ap.State != Applying || ap.BeforeArchive != "before.tar.gz" || ap.FromVersion != "0.17.0" || ap.SchemaVersion != 430 || ap.CanCancel() {
		t.Fatalf("apply: %+v %v", ap, err)
	}
	if _, err := Mark(&ap, "c", ByUser, at); !errors.Is(err, ErrTransition) {
		t.Fatal("mark while applying")
	}
	if _, err := ap.Apply("x", Manifest{}); !errors.Is(err, ErrTransition) {
		t.Fatal("apply twice")
	}
	if _, err := ap.Fail("x", at); !errors.Is(err, ErrTransition) {
		t.Fatal("fail while applying")
	}
	done, err := ap.Finish(at)
	if err != nil || done.State != Done || done.FinishedAt == nil || !done.FinishedAt.Equal(at) || done.CanCancel() {
		t.Fatalf("finish: %+v %v", done, err)
	}
	if _, err := Mark(&done, "d", ByUser, at); err != nil {
		t.Fatal("mark after done")
	}
	failed, err := r.Fail("broken", at)
	if err != nil || failed.State != Failed || failed.Error != "broken" || failed.FinishedAt == nil {
		t.Fatalf("fail: %+v %v", failed, err)
	}
}

func TestRestoreRecordIsReportedOnce(t *testing.T) {
	if _, ok := (Record{State: Pending}).Report(); ok {
		t.Fatal("pending reported")
	}
	if _, ok := (Record{State: Applying}).Report(); ok {
		t.Fatal("applying reported")
	}
	for _, s := range []RecordState{Done, Failed} {
		r, ok := Record{State: s}.Report()
		if !ok || !r.Reported {
			t.Fatalf("%s not reported", s)
		}
		if _, ok := r.Report(); ok {
			t.Fatalf("%s reported twice", s)
		}
	}
}
