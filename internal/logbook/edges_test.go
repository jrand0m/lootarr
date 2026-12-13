// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFileIsUnavailableWithoutAFileOrOnceItVanished(t *testing.T) {
	none, _ := newBook(t, Options{Files: 0})
	if p, n, ok := none.File(); p != "" || n != 0 || ok {
		t.Fatalf("no file: %q %d %v", p, n, ok)
	}
	b, _ := newBook(t, Options{Files: 3})
	b.Logger().Info("written")
	path, n, ok := b.File()
	if !ok || n == 0 {
		t.Fatalf("file: %q %d %v", path, n, ok)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if p, n, ok := b.File(); p != "" || n != 0 || ok {
		t.Fatalf("vanished: %q %d %v", p, n, ok)
	}
}

func TestAFileProblemReportsTheFirstFailureOnce(t *testing.T) {
	first, later := errors.New("first"), errors.New("later")

	b, _ := newBook(t, Options{Files: 0})
	b.report(first)
	b.report(later)
	var calls []error
	b.OnFileProblem(func(err error) { calls = append(calls, err) })
	b.report(later)
	b.OnFileProblem(func(err error) { calls = append(calls, err) })
	if len(calls) != 1 || calls[0] != first {
		t.Fatalf("registered after: %v", calls)
	}

	b2, _ := newBook(t, Options{Files: 0})
	calls = nil
	b2.OnFileProblem(func(err error) { calls = append(calls, err) })
	b2.report(first)
	b2.report(later)
	if len(calls) != 1 || calls[0] != first {
		t.Fatalf("registered before: %v", calls)
	}
}

func TestALineLongerThanTheCapInAnEmptyFileDoesNotRotate(t *testing.T) {
	dir := t.TempDir()
	r := openRotator(dir, 10, 3)
	defer r.close()
	if rotated, _, err := r.prepare(50); rotated || err != nil {
		t.Fatalf("rotated %v err %v", rotated, err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName+".1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a rotated file exists: %v", err)
	}
}

func TestRotationLeavesFilesBeyondTheCountAlone(t *testing.T) {
	dir := t.TempDir()
	r := openRotator(dir, 10, 3)
	defer r.close()
	stray := filepath.Join(dir, FileName+".3")
	if err := os.WriteFile(stray, []byte("stray"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.write([]byte("0123456789")); err != nil {
		t.Fatal(err)
	}
	if rotated, _, err := r.prepare(5); !rotated || err != nil {
		t.Fatalf("rotated %v err %v", rotated, err)
	}
	if got := readFile(t, stray); got != "stray" {
		t.Fatalf("stray file now %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName+".4")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file beyond the count was shifted: %v", err)
	}
}

func TestAFailureClosesTheFile(t *testing.T) {
	r := openRotator(t.TempDir(), 1<<20, 3)
	f := r.f
	_ = r.fail(errors.New("disk full"))
	if err := f.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("file still open: %v", err)
	}
}

func TestCloseStopsTheFile(t *testing.T) {
	r := openRotator(t.TempDir(), 1<<20, 3)
	f := r.f
	r.close()
	if err := f.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("file still open: %v", err)
	}
	if _, ok := r.path(); ok {
		t.Fatal("a closed file is still reported")
	}
	if err := r.write([]byte("late")); err != nil {
		t.Fatalf("a write after close failed: %v", err)
	}
	r.close()
}

type countFlusher struct{ n atomic.Int64 }

func (c *countFlusher) Flush() { c.n.Add(1) }

// runPump runs the live tail's writer until stop returns, then ends it.
func runPump(t *testing.T, b *Book, rt routes, stop func(out *syncBuf, fl *countFlusher)) (*syncBuf, *countFlusher) {
	t.Helper()
	sub, err := b.Subscribe(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	var out syncBuf
	var fl countFlusher
	done := make(chan struct{})
	go func() { rt.pump(req, &out, &fl, sub); close(done) }()
	stop(&out, &fl)
	cancel()
	<-done
	return &out, &fl
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTheTailFlushesOnlyAfterNewLines(t *testing.T) {
	b, _ := newBook(t, Options{})
	rt := routes{b: b, ping: time.Hour, flush: time.Millisecond}
	_, fl := runPump(t, b, rt, func(out *syncBuf, fl *countFlusher) {
		time.Sleep(20 * time.Millisecond) // idle ticks flush nothing
		b.Logger().Info("one line")
		eventually(t, func() bool { return strings.Contains(out.String(), "one line") && fl.n.Load() > 0 })
		time.Sleep(20 * time.Millisecond) // later ticks have nothing new
	})
	if n := fl.n.Load(); n != 1 {
		t.Fatalf("%d flushes for one line", n)
	}
}

func TestAHeartbeatFlushesItselfAndNothingMore(t *testing.T) {
	b, _ := newBook(t, Options{})
	rt := routes{b: b, ping: 5 * time.Millisecond, flush: time.Millisecond}
	out, fl := runPump(t, b, rt, func(out *syncBuf, _ *countFlusher) {
		eventually(t, func() bool { return strings.Count(out.String(), ": ping") >= 3 })
	})
	if pings, n := strings.Count(out.String(), ": ping"), fl.n.Load(); int64(pings) != n {
		t.Fatalf("%d pings, %d flushes", pings, n)
	}
}

func TestAGapEventComesOnlyAfterMissedLines(t *testing.T) {
	l := &Line{Seq: 7, Module: "m", Message: "x"}
	if got := string(appendEvent(nil, 0, l)); !strings.HasPrefix(got, "event: line\n") {
		t.Fatalf("nothing missed: %q", got)
	}
	if got := string(appendEvent(nil, 1, l)); !strings.HasPrefix(got, "event: gap\ndata: {\"dropped\":1}\n\nevent: line\n") {
		t.Fatalf("one missed: %q", got)
	}
}

func TestTruncateKeepsStringsAtTheShortenableEdgeWhole(t *testing.T) {
	edge := strings.Repeat("e", 2*len(TruncMark))
	msg, fields, cut := Truncate("short", []Field{{"edge", edge}, {"big", strings.Repeat("b", 2*MaxLineBytes)}})
	if !cut || msg != "short" || fields[0].Value != edge {
		t.Fatalf("cut %v msg %q edge %v", cut, msg, fields[0].Value)
	}
	if s := fields[1].Value.(string); !strings.HasSuffix(s, TruncMark) || len(s) >= 2*MaxLineBytes {
		t.Fatalf("big not shortened: %d bytes", len(s))
	}
}

func TestTruncateKeepsNothingOfAStringWhenTheRestFillsTheLine(t *testing.T) {
	var fields []Field
	for i := 0; lineSize("", fields) <= MaxLineBytes; i++ {
		fields = append(fields, Field{"k", strings.Repeat("s", 2*len(TruncMark))})
	}
	fields = append(fields, Field{"long", strings.Repeat("l", 1000)})
	_, out, cut := Truncate("", fields)
	if !cut || out[len(out)-1].Value != TruncMark {
		t.Fatalf("cut %v last %v", cut, out[len(out)-1].Value)
	}
}

func TestShortenEndsOnARuneBoundary(t *testing.T) {
	s := "\x80" + strings.Repeat("a", 100)
	if got := shorten(s, 0, len(s)); got != TruncMark {
		t.Fatalf("no budget: %q", got)
	}
	s = "é" + strings.Repeat("a", 100)
	if got := shorten(s, 1+len(TruncMark), len(s)); got != TruncMark {
		t.Fatalf("one byte into a rune: %q", got)
	}
}

func TestUnsignedValuesStayNumbersWhileTheyFit(t *testing.T) {
	f := AppendFields(nil, "", []slog.Attr{slog.Uint64("max", math.MaxInt64), slog.Uint64("over", math.MaxInt64+1)})
	if f[0].Value != int64(math.MaxInt64) || f[1].Value != "9223372036854775808" {
		t.Fatalf("%#v", f)
	}
}

func TestStringEncodingOfNonASCIIBytes(t *testing.T) {
	if got := string(appendString(nil, "\x80")); got != `"\ufffd"` {
		t.Fatalf("lone continuation byte: %q", got)
	}
	if got := string(appendString(nil, "\uFFFD")); got != "\"\uFFFD\"" {
		t.Fatalf("replacement character: %q", got)
	}
}

func TestRingKeepsTheNewestLineEvenOverItsCaps(t *testing.T) {
	r := newRing(10, 10)
	r.append(&Line{Message: strings.Repeat("x", 100)})
	if lines, _, _ := r.read(Filter{}); len(lines) != 1 {
		t.Fatalf("%d lines", len(lines))
	}
}

func TestRingCompactsOnlyWhenMostSlotsAreFree(t *testing.T) {
	r := newRing(1, RecentBytes)
	r.append(&Line{Message: "a"})
	r.append(&Line{Message: "b"})
	if len(r.buf) != 2 || r.start != 1 {
		t.Fatalf("half free: len %d start %d", len(r.buf), r.start)
	}
	r.append(&Line{Message: "c"})
	if len(r.buf) != 1 || r.start != 0 || r.buf[0].Message != "c" {
		t.Fatalf("most free: len %d start %d", len(r.buf), r.start)
	}
}

func TestRingHoldsExactlyItsLineAndByteCaps(t *testing.T) {
	r := newRing(2, RecentBytes)
	r.append(&Line{Message: "a"})
	r.append(&Line{Message: "b"})
	if r.len() != 2 {
		t.Fatalf("two lines fit a cap of two: %d", r.len())
	}
	one := &Line{Message: "a"}
	r = newRing(10, 2*Cost(one))
	r.append(&Line{Message: "a"})
	r.append(&Line{Message: "b"})
	if r.len() != 2 {
		t.Fatalf("two lines fit their exact bytes: %d", r.len())
	}
}
