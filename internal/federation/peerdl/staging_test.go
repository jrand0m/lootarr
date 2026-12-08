// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, s Staging, name, text string) {
	t.Helper()
	w, err := s.Append(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func readAll(t *testing.T, s Staging, name string) string {
	t.Helper()
	r, err := s.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

func TestDirStagingPartialThenCommit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "stage")
	s := NewDirStaging(root)
	if n, done, err := s.Size("CD1/a.flac"); err != nil || n != 0 || done {
		t.Fatalf("empty: %d %v %v", n, done, err)
	}
	write(t, s, "CD1/a.flac", "abc")
	write(t, s, "CD1/a.flac", "def") // appends
	if n, done, _ := s.Size("CD1/a.flac"); n != 6 || done {
		t.Fatalf("partial: %d %v", n, done)
	}
	if _, err := os.Stat(filepath.Join(root, "CD1", "a.flac.partial")); err != nil {
		t.Fatal("the partial file must carry the .partial suffix")
	}
	if readAll(t, s, "CD1/a.flac") != "abcdef" {
		t.Fatal("reads the partial")
	}
	if err := s.Commit("CD1/a.flac"); err != nil {
		t.Fatal(err)
	}
	if n, done, _ := s.Size("CD1/a.flac"); n != 6 || !done {
		t.Fatalf("committed: %d %v", n, done)
	}
	if readAll(t, s, "CD1/a.flac") != "abcdef" {
		t.Fatal("reads the committed file")
	}
	if _, err := os.Stat(filepath.Join(root, "CD1", "a.flac.partial")); !os.IsNotExist(err) {
		t.Fatal("commit must move the partial")
	}
}

func TestDirStagingDiscardAndClear(t *testing.T) {
	root := filepath.Join(t.TempDir(), "stage")
	s := NewDirStaging(root)
	write(t, s, "a", "x")
	write(t, s, "b", "y")
	_ = s.Commit("b")
	if err := s.Discard("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Discard("b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Discard("never-existed"); err != nil {
		t.Fatal("discarding nothing is fine:", err)
	}
	write(t, s, "c/d", "z")
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("clear removes the folder")
	}
}

func TestDirStagingRefusesNamesOutsideItsFolder(t *testing.T) {
	parent := t.TempDir()
	s := NewDirStaging(filepath.Join(parent, "stage"))
	for _, name := range []string{"../x", "/abs/x", "a/../../x", "", ".", `..\x`} {
		if _, err := s.Append(name); err == nil {
			t.Errorf("%q must be refused", name)
		}
		if n, done, err := s.Size(name); err == nil || n != 0 || done {
			t.Errorf("size %q must be refused with nothing staged, got %d %v %v", name, n, done, err)
		}
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 0 {
		t.Fatalf("refused names created %v", entries)
	}
}

func TestDirStagingSizeBelowAFileFails(t *testing.T) {
	s := NewDirStaging(filepath.Join(t.TempDir(), "stage"))
	write(t, s, "a", "x")
	if err := s.Commit("a"); err != nil {
		t.Fatal(err)
	}
	if n, done, err := s.Size("a/b"); err == nil || n != 0 || done {
		t.Fatalf("a name below a file must fail with nothing staged, got %d %v %v", n, done, err)
	}
}
