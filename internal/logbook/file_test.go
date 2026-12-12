// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFileRotatesBeforeALineWouldPassTheCap(t *testing.T) {
	dir := t.TempDir()
	r := openRotator(dir, 10, 3)
	defer r.close()
	write := func(s string) string {
		t.Helper()
		rotated, removed, err := r.prepare(len(s))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.write([]byte(s)); err != nil {
			t.Fatal(err)
		}
		if !rotated {
			return "-"
		}
		return removed
	}
	if got := write("aaaa\n"); got != "-" {
		t.Fatal("rotated an empty file")
	}
	if got := write("bbbbb\n"); got != "" { // 5 + 6 > 10
		t.Fatalf("first rotation removed %q", got)
	}
	if got := write("ccccc\n"); got != "" {
		t.Fatalf("second rotation removed %q", got)
	}
	if got := write("ddddd\n"); got != filepath.Join(dir, "lootarr.log.2") {
		t.Fatalf("third rotation removed %q", got)
	}
	if readFile(t, filepath.Join(dir, "lootarr.log")) != "ddddd\n" || readFile(t, filepath.Join(dir, "lootarr.log.1")) != "ccccc\n" ||
		readFile(t, filepath.Join(dir, "lootarr.log.2")) != "bbbbb\n" {
		t.Fatal("files out of order")
	}
	if _, err := os.Stat(filepath.Join(dir, "lootarr.log.3")); err == nil {
		t.Fatal("more files than allowed")
	}
	if p, ok := r.path(); !ok || p != filepath.Join(dir, "lootarr.log") {
		t.Fatal(p)
	}
}

func TestFileAppendsToTheExistingFile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "lootarr.log"), []byte("old\n"), 0o600)
	r := openRotator(dir, 10, 2)
	defer r.close()
	if rotated, _, _ := r.prepare(6); rotated {
		t.Fatal("a line that fits exactly rotated")
	}
	if rotated, _, _ := r.prepare(7); !rotated {
		t.Fatal("the size of the existing file was not counted")
	}
	_ = r.write([]byte("new\n"))
	if readFile(t, filepath.Join(dir, "lootarr.log.1")) != "old\n" || readFile(t, filepath.Join(dir, "lootarr.log")) != "new\n" {
		t.Fatal("contents")
	}
}

func TestOneFileStartsOver(t *testing.T) {
	dir := t.TempDir()
	r := openRotator(dir, 10, 1)
	defer r.close()
	_, _, _ = r.prepare(8)
	_ = r.write([]byte("1234567\n"))
	rotated, removed, err := r.prepare(8)
	if !rotated || err != nil || removed != filepath.Join(dir, "lootarr.log") {
		t.Fatalf("%v %q %v", rotated, removed, err)
	}
	_ = r.write([]byte("abcdefg\n"))
	if readFile(t, filepath.Join(dir, "lootarr.log")) != "abcdefg\n" {
		t.Fatal("not started over")
	}
}

func TestNoFilesWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	r := openRotator(dir, 10, 0)
	if rotated, _, err := r.prepare(5); rotated || err != nil || r.write([]byte("x")) != nil {
		t.Fatal("off file acted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("logs dir created")
	}
	if _, ok := r.path(); ok {
		t.Fatal("off file has a path")
	}
	r.close()
}

func TestUnwritableDirFailsOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions")
	}
	parent := t.TempDir()
	_ = os.WriteFile(filepath.Join(parent, "logs"), []byte("a file"), 0o600)
	r := openRotator(filepath.Join(parent, "logs"), 10, 3)
	if r.err == nil {
		t.Fatal("open over a file succeeded")
	}
	if _, ok := r.path(); ok {
		t.Fatal("failed file has a path")
	}
	if _, _, err := r.prepare(5); err != nil || r.write([]byte("x")) != nil {
		t.Fatal("a failed file reports to the caller")
	}
}

func TestWriteFailureStopsTheFile(t *testing.T) {
	dir := t.TempDir()
	r := openRotator(dir, 1<<20, 3)
	_ = r.f.Close() // the next write fails
	if err := r.write([]byte("x\n")); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("first failure: %v", err)
	}
	if err := r.write([]byte("y\n")); err != nil {
		t.Fatal("reported twice")
	}
	if !errors.Is(r.err, os.ErrClosed) {
		t.Fatal(r.err)
	}
}

func TestRotationFailureStopsTheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions")
	}
	dir := t.TempDir()
	r := openRotator(dir, 5, 2)
	defer r.close()
	_ = r.write([]byte("abc\n"))
	_ = os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if _, _, err := r.prepare(4); err == nil {
		t.Fatal("rotation in a read-only dir succeeded")
	}
	if _, _, err := r.prepare(4); err != nil {
		t.Fatal("reported twice")
	}
}
