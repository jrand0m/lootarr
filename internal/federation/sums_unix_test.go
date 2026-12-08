// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build unix

package federation

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fifoBeingHashed queues a named pipe for hashing and returns once the
// hashing goroutine holds it open; it reads until w is closed.
func fifoBeingHashed(t *testing.T, s *Service, id int64) (path string, w *os.File) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Skip("no named pipes here:", err)
	}
	if _, ready, err := s.fileSum(bg, id, path); err != nil || ready {
		t.Fatalf("queue: %v %v", ready, err)
	}
	w, err := os.OpenFile(path, os.O_WRONLY, 0) // returns once the reader has opened it
	if err != nil {
		t.Fatal(err)
	}
	return path, w
}

func TestChecksumOfAFileRemovedWhileHashedIsNotStored(t *testing.T) {
	var logs bytes.Buffer
	s, d := started(t, nodeConfig("sa"), func(d *Deps) { d.Log = slog.New(slog.NewTextHandler(&logs, nil)) })
	path, w := fifoBeingHashed(t, s, 3)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	s.Settle()
	if _, ok, _ := d.Store.FileSum(bg, 3); ok {
		t.Fatal("a checksum of a file that vanished was stored")
	}
	if !strings.Contains(logs.String(), "checksum") {
		t.Fatalf("the failure was not logged: %q", logs.String())
	}
}

func TestChecksumOfAFileReplacedWhileHashedIsNotStored(t *testing.T) {
	s, d := started(t, nodeConfig("sa"), nil)
	path, w := fifoBeingHashed(t, s, 4)
	_ = os.Remove(path)
	writeFile(t, path, nil, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)) // same size, other time
	_ = w.Close()
	s.Settle()
	if _, ok, _ := d.Store.FileSum(bg, 4); ok {
		t.Fatal("a checksum of a file that changed while it was read was stored")
	}
}
