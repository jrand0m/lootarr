// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestChecksumOfAMissingFileIsNotReady(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	if sum, ready, err := s.fileSum(bg, 1, filepath.Join(t.TempDir(), "gone")); err == nil || ready || sum != "" {
		t.Fatalf("missing file: %q %v %v", sum, ready, err)
	}
}

func TestChecksumFailsWhenTheCacheCannotBeRead(t *testing.T) {
	st := testkit.Store(t)
	s, _ := started(t, nodeConfig("sa"), func(d *Deps) { d.Store = st.Federation() })
	s.Settle()
	path := filepath.Join(t.TempDir(), "a")
	writeFile(t, path, []byte("body"), time.Now())
	_ = st.Close()
	if sum, ready, err := s.fileSum(bg, 1, path); err == nil || ready || sum != "" {
		t.Fatalf("unreadable cache: %q %v %v", sum, ready, err)
	}
}

func TestChecksumsAskedBeforeStartAreHashedOnceItRuns(t *testing.T) {
	_, deps := started(t, nodeConfig("sa"), nil)
	s := New(*deps) // a second, not yet started service on the same store
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	writeFile(t, first, []byte("one"), time.Now())
	writeFile(t, second, []byte("two"), time.Now())
	for range 2 {
		if _, ready, _ := s.fileSum(bg, 1, first); ready {
			t.Fatal("ready before it was hashed")
		}
	}
	s.files.sums.mu.Lock()
	queued := len(s.files.sums.queue)
	s.files.sums.mu.Unlock()
	if queued != 1 {
		t.Fatalf("a file asked twice is queued %d times", queued)
	}
	if err := s.Start(bg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	_, _, _ = s.fileSum(bg, 2, second)
	s.Settle()
	for id, path := range map[int64]string{1: first, 2: second} {
		if _, ready, _ := s.fileSum(bg, id, path); !ready {
			t.Fatalf("file %d not hashed after the service started", id)
		}
	}
}

func TestChecksumOfAQuietSuccessLogsNothing(t *testing.T) {
	var logs bytes.Buffer
	s, d := started(t, nodeConfig("sa"), func(d *Deps) { d.Log = slog.New(slog.NewTextHandler(&logs, nil)) })
	path := filepath.Join(t.TempDir(), "a")
	writeFile(t, path, []byte("body"), time.Now())
	_, _, _ = s.fileSum(bg, 5, path)
	s.Settle()
	if _, ok, _ := d.Store.FileSum(bg, 5); !ok {
		t.Fatal("not hashed")
	}
	if strings.Contains(logs.String(), "checksum") {
		t.Fatalf("a successful hash logged a failure: %q", logs.String())
	}
}
