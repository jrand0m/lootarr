// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/testkit"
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

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type bookApp struct {
	a    *App
	cfg  atomic.Pointer[config.Config]
	jobs *scheduler.Scheduler
	bus  *events.Bus
	srv  *httptest.Server
	logs *lockedBuf
}

func startBookApp(t *testing.T, mode domain.KindMode) *bookApp {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f := &bookApp{bus: events.New(), jobs: scheduler.New(scheduler.Options{}), logs: &lockedBuf{}}
	t.Cleanup(f.bus.Close)
	cfg := testConfig(t.TempDir())
	cfg.MediaKinds = map[domain.MediaKind]domain.KindMode{domain.KindBook: mode}
	f.cfg.Store(cfg)
	a, err := New(ctx, Deps{Config: f.cfg.Load, Store: testkit.Store(t), Bus: f.bus, Health: health.New(f.bus, nil, nil), Jobs: f.jobs,
		HTTP: httpFor{}, Plugins: registry(), UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(f.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	f.a = a
	f.jobs.Start(ctx)
	t.Cleanup(func() { _ = f.jobs.Stop(context.Background()) })
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	mux := scopedMux{http.NewServeMux()}
	for _, mount := range a.Mounts() {
		mount(mux)
	}
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *bookApp) setMode(m domain.KindMode) {
	next := *f.cfg.Load()
	next.MediaKinds = map[domain.MediaKind]domain.KindMode{domain.KindBook: m}
	f.cfg.Store(&next)
	f.a.OnConfig(&next)
}

func (f *bookApp) status(t *testing.T, path string) int {
	t.Helper()
	res, err := f.srv.Client().Get(f.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

// bookJobStates are the book jobs the scheduler knows, by enabled state.
func (f *bookApp) bookJobStates() map[string]bool {
	out := map[string]bool{}
	for _, j := range f.jobs.List() {
		if strings.HasPrefix(j.Name, "books.") {
			out[j.Name] = j.Enabled
		}
	}
	return out
}

func TestDisabledBooksCostNothing(t *testing.T) {
	off := startBookApp(t, domain.ModeDisabled)
	on := startBookApp(t, domain.ModeActive)
	if off.a.books.current() != nil || len(off.bookJobStates()) != 0 {
		t.Fatal("disabled books build a service or register jobs")
	}
	// other listeners settle on their own time; the books add exactly one
	testkit.Eventually(t, 2*time.Second, "disabled books open no subscription", func() bool {
		return off.bus.Subscribers() == on.bus.Subscribers()-1
	})
	if st := off.status(t, "/api/v1/books/authors"); st != http.StatusConflict {
		t.Fatalf("disabled: %d", st)
	}
	if st := on.status(t, "/api/v1/books/authors"); st != http.StatusOK {
		t.Fatalf("active: %d", st)
	}
	if jobs := on.bookJobStates(); !jobs[books.RefreshJob] || !jobs[books.ReleaseJob] {
		t.Fatalf("active books run their jobs: %v", jobs)
	}
}

func TestBooksStartAndStopWithTheirMode(t *testing.T) {
	f := startBookApp(t, domain.ModeDisabled)
	f.setMode(domain.ModeActive)
	if f.a.books.current() == nil || !strings.Contains(f.logs.String(), `msg="books: started" from=disabled to=active`) {
		t.Fatalf("not started: %s", f.logs.String())
	}
	if st := f.status(t, "/api/v1/books/profiles"); st != http.StatusOK {
		t.Fatal(st)
	}
	f.setMode(domain.ModeShadow)
	if f.a.books.current() == nil {
		t.Fatal("shadow keeps books running")
	}
	subs := f.bus.Subscribers()
	f.setMode(domain.ModeDisabled)
	if f.a.books.current() != nil || !strings.Contains(f.logs.String(), `msg="books: stopped" from=shadow to=disabled`) {
		t.Fatal("not stopped")
	}
	testkit.Eventually(t, 2*time.Second, "the subscription closes", func() bool { return f.bus.Subscribers() == subs-1 })
	if f.a.bookWanted() != nil || f.status(t, "/api/v1/books/units/1/releases") != http.StatusConflict {
		t.Fatal("stopped books keep no index and refuse searches")
	}
	f.a.searchBooks(context.Background(), []int64{1})
	if f.a.mcpBooks() != nil {
		t.Fatal("stopped books are out of the assistant's reach")
	}
	port := bookPort{f.a}
	_, err1 := port.ImportTarget(context.Background(), 1, "x")
	_, assigned, err2 := port.Assignment(context.Background(), 1)
	if !errors.Is(err1, errBooksOff) || !errors.Is(err2, errBooksOff) || assigned || port.Block(context.Background(), 1, 1, books.Match{}) == nil ||
		port.FileUnit(context.Background(), 1, 1, nil) == nil {
		t.Fatal("the importer is told books are disabled")
	}
	if jobs := f.bookJobStates(); len(jobs) != 2 || jobs[books.RefreshJob] || jobs[books.ReleaseJob] {
		t.Fatalf("jobs stay registered and turn off: %v", jobs)
	}
	if st := f.status(t, "/api/v1/books/authors"); st != http.StatusConflict {
		t.Fatal(st)
	}
	f.setMode(domain.ModeActive)
	if jobs := f.bookJobStates(); !jobs[books.RefreshJob] {
		t.Fatalf("jobs on again: %v", jobs)
	}
	for _, j := range f.a.bookJobs() {
		if err := j.Run(context.Background()); err != nil {
			t.Fatalf("%s: %v", j.Name, err)
		}
		if j.Heavy != (j.Name == books.RefreshJob) {
			t.Fatalf("only the metadata refresh is heavy: %s heavy=%v", j.Name, j.Heavy)
		}
	}
	if f.a.mcpBooks() == nil {
		t.Fatal("the assistant reaches running books")
	}
	port = bookPort{f.a}
	ctx := context.Background()
	if _, err := port.ImportTarget(ctx, 1, "x"); !errors.Is(err, books.ErrNotFound) {
		t.Fatalf("running books answer the importer: %v", err)
	}
	if _, ok, err := port.Assignment(ctx, 1); ok || err != nil || port.Block(ctx, 1, 1, books.Match{}) != nil || port.FileUnit(ctx, 1, 1, nil) != nil {
		t.Fatal("the port reaches the running module")
	}
	if p := port.FilePath(books.ImportTarget{Author: domain.Author{Name: "A", Path: "/b/A"}, Work: domain.Work{Title: "T"}}, 0, 1, ".epub", ""); p != "/b/A/T/A - T.epub" {
		t.Fatal(p)
	}
	if f.status(t, "/api/v1/books/units/1/releases") != http.StatusNotFound || len(f.a.bookWanted()) != 0 {
		t.Fatal("running books search their units")
	}
	if err := f.a.backlog(context.Background()); err != nil {
		t.Fatal(err)
	}
	ref := domain.ItemRef{Kind: domain.KindBook, ID: 7, Variant: "ebook"}
	if got := f.a.itemTitles(context.Background(), []domain.ItemRef{ref}); got[0].Ref != ref {
		t.Fatalf("%+v", got)
	}
	f.setMode(domain.ModeDisabled)
	if got := f.a.bookItem(context.Background(), ref); got.Ref != ref || got.Title != "" {
		t.Fatalf("%+v", got)
	}
	for _, j := range f.a.bookJobs() {
		if err := j.Run(context.Background()); err != nil {
			t.Fatal("a job of stopped books does nothing")
		}
	}
	if !slices.Contains(f.a.bookRoots(), "") && len(f.a.bookRoots()) != 0 {
		t.Fatal("no book roots configured")
	}
	if _, ok := f.a.bookMetadata(); ok || f.a.bookRefreshDays() != 30 {
		t.Fatal("no book metadata configured")
	}
}
