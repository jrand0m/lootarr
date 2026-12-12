// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"testing"
	"time"
)

var at = time.Date(2026, 12, 8, 3, 15, 0, 0, time.UTC)

func TestFormatNamesAnArchiveInUTC(t *testing.T) {
	kyiv := time.FixedZone("x", 2*3600)
	if got := Format(Scheduled, at.In(kyiv)); got != "lootarr-20261208T031500Z-scheduled.tar.gz" {
		t.Fatal(got)
	}
	if got := Format(PreRestore, at.Add(999*time.Millisecond)); got != "lootarr-20261208T031500Z-pre-restore.tar.gz" {
		t.Fatal(got)
	}
}

func TestUniqueAddsASuffixWithinOneSecond(t *testing.T) {
	taken := map[string]bool{}
	for _, want := range []string{"lootarr-20261208T031500Z-manual.tar.gz", "lootarr-20261208T031500Z-manual-2.tar.gz", "lootarr-20261208T031500Z-manual-3.tar.gz"} {
		got := Unique(Manual, at, func(n string) bool { return taken[n] })
		if got != want {
			t.Fatalf("got %s want %s", got, want)
		}
		taken[got] = true
	}
}

func TestParseReadsEveryBackupName(t *testing.T) {
	cases := []struct {
		in     string
		kind   Kind
		at     time.Time
		schema int
	}{
		{"lootarr-20261208T031500Z-scheduled.tar.gz", Scheduled, at, 0},
		{"lootarr-20261208T031500Z-manual-2.tar.gz", Manual, at, 0},
		{"lootarr-20261208T031500Z-pre-restore.tar.gz", PreRestore, at, 0},
		{"lootarr-pre-v430-20261201T101500.db", PreMigration, time.Date(2026, 12, 1, 10, 15, 0, 0, time.UTC), 430},
		{"lootarr-20261201T101500.123.db", PreMigration, time.Date(2026, 12, 1, 10, 15, 0, 123e6, time.UTC), 0},
	}
	for _, c := range cases {
		n, ok := Parse(c.in)
		if !ok || n.File != c.in || n.Kind != c.kind || !n.At.Equal(c.at) || n.SchemaVersion != c.schema {
			t.Errorf("%s: %+v %v", c.in, n, ok)
		}
	}
	for _, bad := range []string{"", "../x", "a/b", "lootarr-20261208T031500Z-manual.tar.gz.partial",
		"lootarr-20261208T031500Z-weekly.tar.gz", "/lootarr-20261208T031500Z-manual.tar.gz", "x/lootarr-20261208T031500Z-manual.tar.gz",
		"lootarr-20261208T031500Z-manual.tar.gz/..", "secret.key", "lootarr.db", "lootarr-pre-v1-20261399T101500.db",
		"lootarr-20261201T101500.db", "lootarr-pre-v99999999999999999999-20261201T101500.db", "lootarr-20261301T101500.123.db"} {
		if n, ok := Parse(bad); ok {
			t.Errorf("%q parsed as %+v", bad, n)
		}
	}
}

func TestOnlyArchivesAreRestorable(t *testing.T) {
	for k, want := range map[Kind]bool{Scheduled: true, Manual: true, PreRestore: true, PreMigration: false} {
		if k.Restorable() != want {
			t.Errorf("%s", k)
		}
	}
}
