// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLogAndBackupDefaults(t *testing.T) {
	c := mustLoad(t, inputs(nil, nil, nil))
	if c.Log.RecentLines != 10000 || c.Log.FileSize != 10<<20 || c.Log.Files != 3 {
		t.Fatalf("log %+v", c.Log)
	}
	if c.Data.Backups.Interval != 168*time.Hour || c.Data.Backups.Keep != 4 {
		t.Fatalf("backups %+v", c.Data.Backups)
	}
	if Live("log") || Live("data") {
		t.Fatal("log and data apply at start")
	}
}

func TestLogAndBackupFromEnvAndArgs(t *testing.T) {
	env := []string{"LOOTARR_DATA_BACKUPS_INTERVAL=1h", "LOOTARR_DATA_BACKUPS_KEEP=100", "LOOTARR_LOG_RECENTLINES=1000"}
	c := mustLoad(t, inputs(nil, env, nil))
	if c.Data.Backups.Interval != time.Hour || c.Data.Backups.Keep != 100 || c.Log.RecentLines != 1000 {
		t.Fatalf("%+v %+v", c.Log, c.Data.Backups)
	}
	a := mustLoad(t, inputs([]string{"--log.files=0", "--log.fileSize=1GiB"}, nil, nil))
	if a.Log.Files != 0 || a.Log.FileSize != 1<<30 {
		t.Fatalf("%+v", a.Log)
	}
	off := mustLoad(t, inputs([]string{"--data.backups.interval=0s", "--log.recentLines=50000", "--log.files=20", "--log.fileSize=1MiB"}, nil, nil))
	if off.Data.Backups.Interval != 0 || off.Log.RecentLines != 50000 || off.Log.Files != 20 || off.Log.FileSize != 1<<20 {
		t.Fatalf("%+v %+v", off.Log, off.Data.Backups)
	}
}

func TestLogAndBackupRejectBadValues(t *testing.T) {
	for _, bad := range []string{
		"--log.recentLines=999", "--log.recentLines=50001", "--log.fileSize=1023KiB", "--log.fileSize=2GiB",
		"--log.fileSize=10485760", "--log.files=-1", "--log.files=21", "--data.backups.interval=59m",
		"--data.backups.interval=1s", "--data.backups.keep=0", "--data.backups.keep=101",
	} {
		_, err := Load(inputs([]string{bad}, nil, nil), testRegistry(t))
		var errs Errors
		key := strings.TrimPrefix(bad[:strings.Index(bad, "=")], "--")
		if !errors.As(err, &errs) || len(errs) == 0 || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
