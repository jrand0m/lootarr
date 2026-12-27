// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/backup"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func startTestKernel(t *testing.T, dir string, args ...string) *kernel {
	t.Helper()
	c := parse(append([]string{"--data.dir=" + dir}, args...), nil, &bytes.Buffer{}, &bytes.Buffer{})
	cfg, ok := c.load()
	if !ok {
		t.Fatal("config")
	}
	k, err := startKernel(context.Background(), cfg, newLogger(cli{stderr: io.Discard}, "info"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTheConfiguredBackupIntervalWins(t *testing.T) {
	dir := t.TempDir()
	k := startTestKernel(t, dir, "--data.backups.interval=2h")
	if j, ok := k.job(backup.JobName); !ok || j.Interval != 2*time.Hour || k.nextRun(backup.JobName)() == nil {
		t.Fatalf("%+v %v", j, ok)
	}
	k.close()
	k = startTestKernel(t, dir, "--data.backups.interval=3h")
	defer k.close()
	if j, _ := k.job(backup.JobName); j.Interval != 3*time.Hour || j.NextRun == nil || time.Until(*j.NextRun) < 150*time.Minute {
		t.Fatalf("kept the stored interval or its due time: %+v", j)
	}
	next := *k.nextRun(backup.JobName)()
	k.close()
	k2 := startTestKernel(t, dir, "--data.backups.interval=3h")
	defer k2.close()
	if got := *k2.nextRun(backup.JobName)(); got.Sub(next).Abs() > time.Second {
		t.Fatalf("a restart moved the next backup from %s to %s", next, got)
	}
}

func TestAStoredIntervalThatDiffersIsReplacedWithItsDueTime(t *testing.T) {
	dir := t.TempDir()
	startTestKernel(t, dir, "--data.backups.interval=3h").close()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	soon := time.Now().Add(30 * time.Minute)
	err = st.Jobs().Save(context.Background(), domain.JobState{Name: backup.JobName, Enabled: true, Interval: 2 * time.Hour, NextRun: &soon})
	st.Close()
	if err != nil {
		t.Fatal(err)
	}
	k := startTestKernel(t, dir, "--data.backups.interval=3h")
	defer k.close()
	if j, _ := k.job(backup.JobName); j.Interval != 3*time.Hour || j.NextRun == nil || time.Until(*j.NextRun) < 150*time.Minute {
		t.Fatalf("kept the stored interval or its due time: %+v", j)
	}
}

func TestBackupsOff(t *testing.T) {
	k := startTestKernel(t, t.TempDir(), "--data.backups.interval=0s")
	defer k.close()
	if _, ok := k.job(backup.JobName); ok {
		t.Fatal("job registered while off")
	}
	if k.backup.Schedule().Enabled {
		t.Fatal("schedule on")
	}
}

func TestAStartThatBrokeOffClosesQuietly(t *testing.T) {
	k := startTestKernel(t, t.TempDir())
	k.close()
	var logs bytes.Buffer
	half := &kernel{store: k.store, log: slog.New(slog.NewTextHandler(&logs, nil))}
	half.close() // no modules, no jobs, no bus yet
	if logs.Len() != 0 {
		t.Fatal(logs.String())
	}
}
