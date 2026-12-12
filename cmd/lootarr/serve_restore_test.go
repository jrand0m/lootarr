// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/backup"
	"github.com/jrand0m/lootarr/internal/store"
)

func historyTypes(t *testing.T, dir string) []string {
	t.Helper()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	list, _, _ := st.History().List(context.Background(), 0, 500)
	var out []string
	for _, e := range list {
		out = append(out, string(e.Event.Type))
	}
	return out
}

func count(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func mark(t *testing.T, dir, name string) {
	t.Helper()
	rec, _ := backup.Mark(nil, name, backup.ByUser, time.Now())
	if err := backup.WriteRecord(dir, rec); err != nil {
		t.Fatal(err)
	}
}

func TestServeAppliesAMarkedRestore(t *testing.T) {
	dir := t.TempDir()
	setSetting(t, dir, "one")
	_, out, _ := cliRun(t, nil, "backup", "--data.dir="+dir)
	name := filepath.Base(strings.Fields(out)[0])
	setSetting(t, dir, "two")
	mark(t, dir, name)
	serveDir(t, dir).stop()
	if getSetting(t, dir) != "one" {
		t.Fatal("serve did not restore")
	}
	if n := count(historyTypes(t, dir), "backup.restored"); n != 1 {
		t.Fatalf("%d restored events", n)
	}
	serveDir(t, dir).stop()
	if n := count(historyTypes(t, dir), "backup.restored"); n != 1 {
		t.Fatalf("a second start added one: %d", n)
	}
}

func TestServeKeepsTheDataWhenTheArchiveIsCorrupt(t *testing.T) {
	dir := t.TempDir()
	setSetting(t, dir, "one")
	_, out, _ := cliRun(t, nil, "backup", "--data.dir="+dir)
	path := strings.Fields(out)[0]
	raw, _ := os.ReadFile(path)
	_ = os.WriteFile(path, raw[:1000], 0o600)
	setSetting(t, dir, "two")
	mark(t, dir, filepath.Base(path))
	serveDir(t, dir).stop()
	if getSetting(t, dir) != "two" || count(historyTypes(t, dir), "backup.restore_failed") != 1 {
		t.Fatal("corrupt archive")
	}
}
