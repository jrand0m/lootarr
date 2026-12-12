// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func count(list []Archive, k Kind) int {
	n := 0
	for _, a := range list {
		if a.Kind == k {
			n++
		}
	}
	return n
}

func TestScheduledBackupLogsAndPublishes(t *testing.T) {
	r := newRig(t)
	if err := r.svc.Scheduled(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := r.bus.Of(domain.EvBackupCompleted)
	if len(done) != 1 || done[0].Actor != "automation" || done[0].Data.(domain.BackupEventData).Reason != "scheduled" ||
		done[0].Data.(domain.BackupEventData).Kind != "scheduled" {
		t.Fatalf("%+v", done)
	}
	if !strings.Contains(r.logs.String(), `"msg":"scheduled backup written"`) || !strings.Contains(r.logs.String(), `"sizeBytes":`) {
		t.Fatal(r.logs.String())
	}
}

func TestRetentionRemovesOnlyOldScheduledArchives(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	for range 2 {
		_, _ = r.svc.Run(ctx, Manual, ByUser)
	}
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), "lootarr-pre-v430-20200101T101500.db"), []byte("db"), 0o600)
	for range 4 {
		_, _ = r.svc.Run(ctx, Scheduled, BySchedule)
	}
	before, _ := r.svc.List(ctx)
	oldest := before[len(before)-1]
	for _, a := range before {
		if a.Kind == Scheduled {
			oldest = a
		}
	}
	if err := r.svc.Scheduled(ctx); err != nil {
		t.Fatal(err)
	}
	list, _ := r.svc.List(ctx)
	if count(list, Scheduled) != 4 || count(list, Manual) != 2 || count(list, PreMigration) != 1 {
		t.Fatalf("%+v", list)
	}
	for _, a := range list {
		if a.Name == oldest.Name {
			t.Fatal("the oldest scheduled archive stayed")
		}
	}
	removed := r.bus.Of(domain.EvBackupRemoved)
	if len(removed) != 1 || removed[0].Actor != "automation" || removed[0].Data.(domain.BackupEventData).Reason != "retention" ||
		removed[0].Data.(domain.BackupEventData).File != oldest.Name {
		t.Fatalf("%+v", removed)
	}
	if !strings.Contains(r.logs.String(), `"msg":"backup removed by retention","file":"`+oldest.Name+`","keep":4`) {
		t.Fatal(r.logs.String())
	}
	if err := r.svc.Scheduled(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.svc.List(ctx); count(list, Scheduled) != 4 {
		t.Fatal("a second run changed the count")
	}
}

func TestAFailedScheduledRunReturnsItsError(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Snapshot = func(context.Context, string) error { return errors.New("no") }
	})
	if err := r.svc.Scheduled(context.Background()); err == nil {
		t.Fatal("failure swallowed")
	}
	if !strings.Contains(r.logs.String(), `"msg":"backup failed"`) {
		t.Fatal(r.logs.String())
	}
}
