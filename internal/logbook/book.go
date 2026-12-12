// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"maps"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"
)

// Options configure a Book.
type Options struct {
	Stderr      io.Writer  // the process log stream
	Dir         string     // the logs folder
	Level       slog.Level // lines below it are not logged anywhere
	RecentLines int        // lines kept in memory
	FileSize    int64      // size at which the log file starts over
	Files       int        // files kept, the current one included; 0 writes none
}

// Book formats every line once and writes it to stderr and the log file,
// keeps the recent ones and hands new ones to live tails.
type Book struct {
	level slog.Level
	pcs   sync.Map // call site → module

	mu      sync.Mutex
	out     io.Writer
	file    *rotator
	ring    *ring
	modules map[string]struct{}
	buf     bytes.Buffer
	json    slog.Handler

	tails tails

	problemMu sync.Mutex
	problem   func(error)
	fileErr   error
	reported  bool
}

// New opens the log file (a failure keeps the other sinks and is reported
// through OnFileProblem).
func New(o Options) *Book {
	b := &Book{level: o.Level, out: o.Stderr, ring: newRing(o.RecentLines, RecentBytes), modules: map[string]struct{}{},
		file: openRotator(o.Dir, o.FileSize, o.Files)}
	b.json = slog.NewJSONHandler(&b.buf, &slog.HandlerOptions{Level: slog.Level(-100)})
	b.fileErr = b.file.err
	return b
}

// Logger is a logger writing through the book.
func (b *Book) Logger() *slog.Logger { return slog.New(&handler{b: b}) }

// Read returns recent lines (see ring.read).
func (b *Book) Read(f Filter) (lines []*Line, dropped, next uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ring.read(f)
}

// Modules lists the modules that logged since start, sorted.
func (b *Book) Modules() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Sorted(maps.Keys(b.modules))
}

// Subscribe opens a live tail of the lines f matches.
func (b *Book) Subscribe(f Filter) (*Sub, error) { return b.tails.subscribe(f) }

// File is the current log file and its size; false while no file is written.
func (b *Book) File() (path string, size int64, ok bool) {
	b.mu.Lock()
	path, ok = b.file.path()
	b.mu.Unlock()
	if !ok {
		return "", 0, false
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", 0, false
	}
	return path, st.Size(), true
}

// OnFileProblem calls fn once when the log file stops, at once when it
// already has.
func (b *Book) OnFileProblem(fn func(error)) {
	b.problemMu.Lock()
	b.problem = fn
	b.problemMu.Unlock()
	b.report(nil)
}

// Close closes the log file.
func (b *Book) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.file.close()
}

// report hands the file's failure to the problem callback once; it runs
// outside the book's lock, so the callback may log.
func (b *Book) report(err error) {
	b.problemMu.Lock()
	if err != nil && b.fileErr == nil {
		b.fileErr = err
	}
	fire := b.problem != nil && b.fileErr != nil && !b.reported
	b.reported = b.reported || fire
	fn, failed := b.problem, b.fileErr
	b.problemMu.Unlock()
	if fire {
		fn(failed)
	}
}

func (b *Book) moduleOf(pc uintptr) string {
	if m, ok := b.pcs.Load(pc); ok {
		return m.(string)
	}
	f, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	m := ModuleOf(f.Function)
	b.pcs.Store(pc, m)
	return m
}

// emit writes a line to every sink; a file rotation first writes the
// notice that starts the new file. It returns the file's first failure.
func (b *Book) emit(at time.Time, level slog.Level, l *Line) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	data := b.format(at, level, l)
	rotated, removed, err := b.file.prepare(len(data))
	if rotated {
		notice := &Line{At: at, Level: Info, Module: "logbook", Message: "log file rotated", Fields: []Field{{"removed", removed}}}
		err = b.write(b.format(at, slog.LevelInfo, notice), notice)
	}
	return firstErr(err, b.write(data, l))
}

func (b *Book) write(data []byte, l *Line) error {
	_, _ = b.out.Write(data)
	err := b.file.write(data)
	b.ring.append(l)
	b.modules[l.Module] = struct{}{}
	b.tails.publish(l)
	return err
}

func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// format renders the line as the JSON written to stderr and the file.
func (b *Book) format(at time.Time, level slog.Level, l *Line) []byte {
	r := slog.NewRecord(at, level, l.Message, 0)
	r.AddAttrs(slog.String("module", l.Module))
	for _, f := range l.Fields {
		r.AddAttrs(slog.Any(f.Key, f.Value))
	}
	if l.Truncated {
		r.AddAttrs(slog.Bool("truncated", true))
	}
	b.buf.Reset()
	_ = b.json.Handle(context.Background(), r) // writes to a buffer
	return bytes.Clone(b.buf.Bytes())
}
