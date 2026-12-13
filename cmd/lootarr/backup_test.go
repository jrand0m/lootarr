// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/backup"
	"github.com/jrand0m/lootarr/internal/store"
)

func setSetting(t *testing.T, dir, v string) {
	t.Helper()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.Settings().Set(context.Background(), "probe", v)
}

func getSetting(t *testing.T, dir string) string {
	t.Helper()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v, _, _ := st.Settings().Get(context.Background(), "probe")
	return v
}

func backups(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(dir, store.BackupsDir))
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestBackupCommand(t *testing.T) {
	dir := t.TempDir()
	setSetting(t, dir, "one")
	code, out, errs := cliRun(t, nil, "backup", "--data.dir="+dir)
	list := backups(t, dir)
	if code != 0 || len(list) != 1 || !strings.HasSuffix(list[0], "-manual.tar.gz") || !strings.Contains(out, list[0]) || !strings.Contains(out, " bytes") {
		t.Fatalf("%d %q %q %v", code, out, errs, list)
	}
	m, err := backup.ReadManifest(filepath.Join(dir, store.BackupsDir, list[0]))
	if err != nil || m.RequestedBy != backup.ByCLI || m.Kind != backup.Manual {
		t.Fatalf("%+v %v", m, err)
	}
	if !strings.Contains(errs, `"msg":"backup written"`) {
		t.Fatal(errs)
	}
}

func TestBackupCommandBesideARunningServer(t *testing.T) {
	dir := t.TempDir()
	s := serveDir(t, dir)
	if code, out, errs := cliRun(t, nil, "backup", "--data.dir="+dir); code != 0 || out == "" {
		t.Fatalf("%d %s", code, errs)
	}
	resp, err := http.Get("http://" + s.addr + "/api/v1/health")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("server stopped answering: %v", err)
	}
	resp.Body.Close()
	if n := len(backups(t, dir)); n != 1 {
		t.Fatalf("%d archives", n)
	}
}

func TestBackupCommandWithoutADatabase(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := cliRun(t, nil, "backup", "--data.dir="+dir)
	if code != 1 || !strings.Contains(errs, "no lootarr database") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, _ := cliRun(t, nil, "backup", "--log.level=loud"); code != 2 {
		t.Fatal("invalid config")
	}
}

func TestRestoreCommand(t *testing.T) {
	dir := t.TempDir()
	setSetting(t, dir, "one")
	_, out, _ := cliRun(t, nil, "backup", "--data.dir="+dir)
	name := filepath.Base(strings.Fields(out)[0])
	setSetting(t, dir, "two")
	code, out, errs := cliRun(t, nil, "restore", name, "--data.dir="+dir)
	if code != 0 || !strings.Contains(out, "restored "+name) || !strings.Contains(out, "-pre-restore.tar.gz") || !strings.Contains(out, "schema version") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	if getSetting(t, dir) != "one" {
		t.Fatal("not restored")
	}
	if rec, ok, _ := backup.ReadRecord(dir); !ok || rec.State != backup.Done {
		t.Fatalf("the next start has no outcome to report: %+v %v", rec, ok)
	}
	elsewhere := filepath.Join(t.TempDir(), "copy.tar.gz")
	raw, _ := os.ReadFile(filepath.Join(dir, store.BackupsDir, name))
	_ = os.WriteFile(elsewhere, raw, 0o600)
	setSetting(t, dir, "three")
	if code, _, errs := cliRun(t, nil, "restore", elsewhere, "--data.dir="+dir); code != 0 || getSetting(t, dir) != "one" {
		t.Fatalf("a path outside the backups folder: %d %s", code, errs)
	}
}

func TestRestoreCommandRefusals(t *testing.T) {
	dir := t.TempDir()
	setSetting(t, dir, "one")
	_, out, _ := cliRun(t, nil, "backup", "--data.dir="+dir)
	name := filepath.Base(strings.Fields(out)[0])
	if code, _, errs := cliRun(t, nil, "restore", "--data.dir="+dir); code != 2 || !strings.Contains(errs, "usage") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, errs := cliRun(t, nil, "restore", "lootarr-pre-v430-20261201T101500.db", "--data.dir="+dir); code != 1 || !strings.Contains(errs, "not a backup archive") {
		t.Fatalf("%d %s", code, errs)
	}
	broken := filepath.Join(t.TempDir(), "broken.tar.gz")
	_ = os.WriteFile(broken, []byte("junk"), 0o600)
	setSetting(t, dir, "two")
	if code, _, errs := cliRun(t, nil, "restore", broken, "--data.dir="+dir); code != 1 || !strings.Contains(errs, "invalid") {
		t.Fatalf("%d %s", code, errs)
	}
	if getSetting(t, dir) != "two" || len(backups(t, dir)) != 1 {
		t.Fatal("an invalid archive changed something")
	}
	if _, ok, _ := backup.ReadRecord(dir); ok {
		t.Fatal("a failed command-line restore left a record")
	}
	serveDir(t, dir)
	code, _, errs := cliRun(t, nil, "restore", name, "--data.dir="+dir)
	if code != 1 || !strings.Contains(errs, "lootarr is running on "+dir+"; use Restore on next start in System › Backups") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, _ := cliRun(t, nil, "restore", name, "--log.level=loud"); code != 2 {
		t.Fatal("invalid config")
	}
}

func TestUnknownCommandListsBackupAndRestore(t *testing.T) {
	var errb bytes.Buffer
	run(context.Background(), []string{"nope"}, nil, &bytes.Buffer{}, &errb)
	if !strings.Contains(errb.String(), "backup | restore <archive>") {
		t.Fatal(errb.String())
	}
}
