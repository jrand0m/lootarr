// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func newBook(t *testing.T, o Options) (*Book, *syncBuf) {
	t.Helper()
	var out syncBuf
	o.Stderr = &out
	if o.Dir == "" {
		o.Dir = t.TempDir()
	}
	if o.RecentLines == 0 {
		o.RecentLines = 1000
	}
	if o.FileSize == 0 {
		o.FileSize = 1 << 20
	}
	b := New(o)
	t.Cleanup(b.Close)
	return b, &out
}

func TestEveryLineGoesToStderrTheFileAndTheRing(t *testing.T) {
	b, out := newBook(t, Options{Files: 3})
	log := b.Logger()
	log.Info("hello", "n", 3, slog.Group("g", slog.String("k", "v")))
	log.With("svc", "x").WithGroup("req").Warn("slow", "ms", 1.5)
	path, size, ok := b.File()
	if !ok || filepath.Base(path) != FileName || size != int64(len(out.String())) {
		t.Fatalf("file %s %d %v", path, size, ok)
	}
	if got, _ := os.ReadFile(path); string(got) != out.String() {
		t.Fatalf("file and stderr differ:\n%s\n%s", got, out.String())
	}
	first := strings.SplitN(out.String(), "\n", 2)[0]
	var m map[string]any
	if err := json.Unmarshal([]byte(first), &m); err != nil || m["module"] != "logbook" || m["msg"] != "hello" || m["g.k"] != "v" {
		t.Fatalf("%s %v", first, err)
	}
	lines, _, next := b.Read(Filter{})
	if len(lines) != 2 || next != 2 {
		t.Fatalf("%d lines", len(lines))
	}
	if l := lines[0]; l.Level != Info || l.Module != "logbook" || l.Fields[0] != (Field{"n", int64(3)}) || l.Fields[1] != (Field{"g.k", "v"}) {
		t.Fatalf("%+v", l)
	}
	if l := lines[1]; l.Level != Warn || l.Fields[0] != (Field{"svc", "x"}) || l.Fields[1] != (Field{"req.ms", 1.5}) {
		t.Fatalf("%+v", l)
	}
	if m := b.Modules(); len(m) != 1 || m[0] != "logbook" {
		t.Fatal(m)
	}
}

func TestAnExplicitModuleWins(t *testing.T) {
	b, out := newBook(t, Options{})
	b.Logger().With("module", "indexers").Info("a")
	b.Logger().Info("b", "module", "queue")
	b.Logger().With("module", "x").Info("c", "module", "y")
	b.Logger().WithGroup("g").Info("d", "module", "z")
	lines, _, _ := b.Read(Filter{})
	got := []string{lines[0].Module, lines[1].Module, lines[2].Module, lines[3].Module}
	if strings.Join(got, ",") != "indexers,queue,y,logbook" || len(lines[0].Fields) != 0 || len(lines[1].Fields) != 0 {
		t.Fatalf("%v %+v", got, lines[3].Fields)
	}
	if strings.Count(out.String(), `"module"`) != 4 {
		t.Fatal(out.String())
	}
	if b.Logger().WithGroup("") == nil {
		t.Fatal("empty group")
	}
}

func TestRecordsBelowTheLevelReachNoSink(t *testing.T) {
	b, out := newBook(t, Options{Level: slog.LevelWarn, Files: 1})
	b.Logger().Info("quiet")
	b.Logger().Debug("quieter")
	if out.String() != "" {
		t.Fatal(out.String())
	}
	if lines, _, _ := b.Read(Filter{}); len(lines) != 0 {
		t.Fatal("ring")
	}
	if _, size, _ := b.File(); size != 0 {
		t.Fatal("file")
	}
	b.Logger().Warn("loud")
	if lines, _, _ := b.Read(Filter{}); len(lines) != 1 {
		t.Fatal("warn missing")
	}
}

func TestALongLineIsTruncatedTheSameEverywhere(t *testing.T) {
	b, out := newBook(t, Options{Files: 1})
	b.Logger().Info(strings.Repeat("m", 100<<10))
	lines, _, _ := b.Read(Filter{})
	if !lines[0].Truncated || len(lines[0].Message) > MaxLineBytes {
		t.Fatal("ring line not truncated")
	}
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(out.String())), &m); err != nil {
		t.Fatal(err)
	}
	if m["msg"] != lines[0].Message || m["truncated"] != true {
		t.Fatal("stderr differs from the ring")
	}
}

func TestRotationLogsANotice(t *testing.T) {
	dir := t.TempDir()
	b, _ := newBook(t, Options{Dir: dir, Files: 2, FileSize: 300})
	log := b.Logger()
	for range 6 {
		log.Info(strings.Repeat("z", 100))
	}
	cur, _ := os.ReadFile(filepath.Join(dir, FileName))
	if !strings.Contains(strings.SplitN(string(cur), "\n", 2)[0], `"msg":"log file rotated"`) {
		t.Fatalf("new file starts with %s", cur)
	}
	lines, _, _ := b.Read(Filter{Text: "rotated"})
	if len(lines) == 0 || lines[len(lines)-1].Fields[0].Key != "removed" {
		t.Fatal("notice not in the ring")
	}
	if !strings.HasSuffix(lines[len(lines)-1].Fields[0].Value.(string), FileName+".1") {
		t.Fatalf("removed %v", lines[len(lines)-1].Fields)
	}
}

func TestFileProblemIsReportedOnceAndStderrKeepsLogging(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissions")
	}
	parent := t.TempDir()
	_ = os.WriteFile(filepath.Join(parent, "logs"), nil, 0o600)
	b, out := newBook(t, Options{Dir: filepath.Join(parent, "logs"), Files: 3})
	var calls []error
	b.Logger().Info("before")
	b.OnFileProblem(func(err error) { calls = append(calls, err) })
	b.Logger().Info("after")
	if len(calls) != 1 || calls[0] == nil {
		t.Fatalf("%v", calls)
	}
	if !strings.Contains(out.String(), "after") {
		t.Fatal("stderr stopped")
	}
	if _, _, ok := b.File(); ok {
		t.Fatal("file reported")
	}
}

func TestAWriteFailureIsReportedOnce(t *testing.T) {
	b, out := newBook(t, Options{Files: 3})
	var calls []error
	b.OnFileProblem(func(err error) { calls = append(calls, err) })
	if len(calls) != 0 {
		t.Fatal("reported without a problem")
	}
	_ = b.file.f.Close()
	b.Logger().Info("one")
	b.Logger().Info("two")
	if len(calls) != 1 || !errors.Is(calls[0], os.ErrClosed) {
		t.Fatalf("%v", calls)
	}
	if !strings.Contains(out.String(), "two") {
		t.Fatal("stderr stopped")
	}
}

func TestLinesFromOneCallSiteShareTheModuleLookup(t *testing.T) {
	b, _ := newBook(t, Options{})
	for range 3 {
		b.Logger().Info("x")
	}
	n := 0
	b.pcs.Range(func(any, any) bool { n++; return true })
	if n != 1 {
		t.Fatalf("%d cached call sites", n)
	}
	if b.moduleOf(0) != "server" {
		t.Fatal("no caller")
	}
}
