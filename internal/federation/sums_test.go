// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func shaOf(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func writeFile(t *testing.T, path string, body []byte, mtime time.Time) {
	t.Helper()
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestChecksumIsComputedOnceAndCached(t *testing.T) {
	s, d := started(t, nodeConfig("sa"), nil)
	path := filepath.Join(t.TempDir(), "a.flac")
	mtime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	writeFile(t, path, []byte("first body"), mtime)

	if sum, ready, err := s.fileSum(bg, 7, path); err != nil || ready || sum != "" {
		t.Fatalf("first ask: %q %v %v, want preparing", sum, ready, err)
	}
	// asking again while it is queued never answers with a wrong checksum
	// (the hash of a small file may already be done: then it is the right one)
	if sum, ready, _ := s.fileSum(bg, 7, path); ready && sum != shaOf([]byte("first body")) {
		t.Fatalf("ready with checksum %q while the hash was being computed", sum)
	}
	s.Settle()
	sum, ready, err := s.fileSum(bg, 7, path)
	if err != nil || !ready || sum != shaOf([]byte("first body")) {
		t.Fatalf("after hashing: %q %v %v", sum, ready, err)
	}
	row, ok, _ := d.Store.FileSum(bg, 7)
	if !ok || row.Size != 10 || row.MTimeNS != mtime.UnixNano() || row.SHA256 != sum {
		t.Fatalf("cached row %+v %v", row, ok)
	}

	// same size, other mtime: recomputed
	writeFile(t, path, []byte("other body"), mtime.Add(time.Second))
	if sum, ready, _ := s.fileSum(bg, 7, path); ready && sum != shaOf([]byte("other body")) {
		t.Fatal("a changed file served its old checksum")
	}
	s.Settle()
	if sum, ready, _ := s.fileSum(bg, 7, path); !ready || sum != shaOf([]byte("other body")) {
		t.Fatalf("recomputed %q %v", sum, ready)
	}
}

func TestChecksumOfAMissingFileFails(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	if _, _, err := s.fileSum(bg, 1, filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Fatal("a missing file has no checksum")
	}
}

func TestChecksumsAreHashedOneAtATime(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	dir := t.TempDir()
	for i := int64(1); i <= 5; i++ {
		p := filepath.Join(dir, string(rune('a'+i)))
		writeFile(t, p, []byte{byte(i)}, time.Now())
		_, _, _ = s.fileSum(bg, i, p)
	}
	s.files.sums.mu.Lock()
	n := s.files.sums.peak
	s.files.sums.mu.Unlock()
	if n > 1 {
		t.Fatalf("%d hashing goroutines ran at once", n)
	}
	s.Settle()
	for i := int64(1); i <= 5; i++ {
		if _, ready, _ := s.fileSum(bg, i, filepath.Join(dir, string(rune('a'+i)))); !ready {
			t.Fatalf("file %d not hashed", i)
		}
	}
}
