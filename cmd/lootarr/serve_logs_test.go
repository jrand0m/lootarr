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
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// served is a running serve for a test.
type served struct {
	addr   string
	stderr *lockedBuf
	stop   func() int
}

// serveDir starts serve on dir with args and waits until it is ready.
func serveDir(t *testing.T, dir string, args ...string) *served {
	t.Helper()
	s := &served{stderr: &lockedBuf{}}
	args = append([]string{"--data.dir=" + dir, "--server.address=127.0.0.1:0"}, args...)
	c := parse(args, []string{"HOME=" + t.TempDir(), "GOMEMLIMIT=200MiB"}, &bytes.Buffer{}, s.stderr)
	ctx, cancel := context.WithCancel(context.Background())
	addrc, done := make(chan string, 1), make(chan int, 1)
	go func() { done <- c.serve(ctx, func(a string) { addrc <- a }) }()
	select {
	case s.addr = <-addrc:
	case code := <-done:
		cancel()
		t.Fatalf("serve exited %d: %s", code, s.stderr.String())
	case <-time.After(20 * time.Second):
		cancel()
		t.Fatalf("not ready: %s", s.stderr.String())
	}
	var once sync.Once
	code := 0
	s.stop = func() int {
		once.Do(func() { cancel(); code = <-done })
		return code
	}
	t.Cleanup(func() { s.stop() })
	return s
}

func TestServeWritesTheLogFile(t *testing.T) {
	dir := t.TempDir()
	s := serveDir(t, dir)
	for path, want := range map[string]int{"/api/v1/system/logs": http.StatusUnauthorized, "/api/v1/system/none": http.StatusNotFound} {
		if resp, err := http.Get("http://" + s.addr + path); err != nil || resp.StatusCode != want {
			t.Fatalf("%s: %v %v, want %d", path, resp, err, want)
		} else {
			resp.Body.Close()
		}
	}
	if s.stop() != 0 || strings.Contains(s.stderr.String(), "restore outcome not recorded") {
		t.Fatal(s.stderr.String())
	}
	file, err := os.ReadFile(filepath.Join(dir, "logs", "lootarr.log"))
	if err != nil {
		t.Fatal(err)
	}
	if string(file) != s.stderr.String() || !strings.Contains(string(file), `"msg":"lootarr listening","module":"server"`) {
		t.Fatalf("file:\n%s\nstderr:\n%s", file, s.stderr.String())
	}
}

func TestServeWithoutLogFiles(t *testing.T) {
	dir := t.TempDir()
	s := serveDir(t, dir, "--log.files=0")
	s.stop()
	if _, err := os.Stat(filepath.Join(dir, "logs")); !os.IsNotExist(err) {
		t.Fatal("logs dir created")
	}
	if !strings.Contains(s.stderr.String(), "lootarr ready") {
		t.Fatal("stderr")
	}
}

func TestServeStartsWhenTheLogFileCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "logs"), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := serveDir(t, dir)
	s.stop()
	logs := s.stderr.String()
	if strings.Count(logs, "log file stopped") != 1 || !strings.Contains(logs, "lootarr ready") {
		t.Fatalf("%s", logs)
	}
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	list, _ := st.Health().List(context.Background())
	for _, h := range list {
		if h.Ref == (domain.IntegrationRef{Type: "log", Key: "file"}) {
			if h.Status == domain.HealthOK || h.LastErrorClass != "path" {
				t.Fatalf("%+v", h)
			}
			return
		}
	}
	t.Fatalf("no log file health in %+v", list)
}
