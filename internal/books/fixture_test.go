// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// fakeMeta is an in-memory book metadata provider with one author.
type fakeMeta struct {
	mu       sync.Mutex
	author   plugin.BookAuthorRecord
	works    []plugin.BookWorkRecord
	editions map[string][]plugin.BookEditionRecord
	err      error
	pageSize int
	calls    int
	onAuthor func() // runs before each author fetch
}

func (f *fakeMeta) Test(context.Context) error { return f.err }

func (f *fakeMeta) SearchAuthors(context.Context, string) ([]plugin.BookAuthorRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []plugin.BookAuthorRecord{f.author, {ID: "OL99A", Name: "Someone Else"}}, f.err
}

func (f *fakeMeta) SearchWorks(context.Context, plugin.BookQuery) ([]plugin.BookWorkRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.works, f.err
}

func (f *fakeMeta) Author(_ context.Context, id string) (plugin.BookAuthorRecord, error) {
	if f.onAuthor != nil {
		f.onAuthor()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return plugin.BookAuthorRecord{}, f.err
	}
	if id != f.author.ID {
		return plugin.BookAuthorRecord{}, plugin.ErrNotFound
	}
	return f.author, nil
}

func (f *fakeMeta) AuthorWorks(_ context.Context, _ string, cursor string) ([]plugin.BookWorkRecord, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	start, _ := strconv.Atoi(cursor)
	size := f.pageSize
	if size == 0 {
		size = len(f.works) + 1
	}
	end := min(start+size, len(f.works))
	next := ""
	if end < len(f.works) {
		next = strconv.Itoa(end)
	}
	return f.works[start:end], next, f.err
}

func (f *fakeMeta) Work(_ context.Context, id string) (plugin.BookWorkRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.works {
		if w.ID == id {
			return w, nil
		}
	}
	return plugin.BookWorkRecord{}, plugin.ErrNotFound
}

func (f *fakeMeta) Editions(_ context.Context, id string, limit int) ([]plugin.BookEditionRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	eds := f.editions[id]
	return eds[:min(limit, len(eds))], f.err
}

func (f *fakeMeta) EditionByISBN(_ context.Context, isbn string) (plugin.BookEditionRecord, plugin.BookWorkRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, eds := range f.editions {
		for _, e := range eds {
			if len(e.ISBN13) > 0 && e.ISBN13[0] == isbn {
				for _, w := range f.works {
					if w.ID == e.WorkID {
						return e, w, nil
					}
				}
			}
		}
	}
	return plugin.BookEditionRecord{}, plugin.BookWorkRecord{}, plugin.ErrNotFound
}

func (f *fakeMeta) CoverURL(id string) string {
	if id == "" {
		return ""
	}
	return "https://covers.example/" + id + ".jpg"
}

func (f *fakeMeta) set(fn func(*fakeMeta)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

type recorder struct {
	mu  sync.Mutex
	evs []domain.Event
}

func (r *recorder) Publish(ev domain.Event) (domain.Event, error) {
	r.mu.Lock()
	r.evs = append(r.evs, ev)
	r.mu.Unlock()
	return ev, nil
}

func (r *recorder) of(t domain.EventType) []domain.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Event
	for _, ev := range r.evs {
		if ev.Type == t {
			out = append(out, ev)
		}
	}
	return out
}

type fixture struct {
	svc   *Service
	meta  *fakeMeta
	pub   *recorder
	st    *store.Store
	root  string
	mode  domain.KindMode
	now   time.Time
	noMD  bool
	clock sync.Mutex
	logs  *syncBuf
}

// syncBuf is a log sink tests read.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuf) count(msg string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Count(b.b.String(), "msg=\""+msg+"\"")
}

var (
	isbnGlass = "9780306406157"
	pubDate   = time.Date(2001, 3, 1, 0, 0, 0, 0, time.UTC)
	nextDate  = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := &fixture{st: st, pub: &recorder{}, root: t.TempDir(), mode: domain.ModeActive, now: day0, logs: &syncBuf{}, meta: &fakeMeta{
		author: plugin.BookAuthorRecord{ID: "OL1A", Name: "Ada Quill", SortName: "Quill, Ada"},
		works: []plugin.BookWorkRecord{
			{ID: "OL1W", Title: "Glass Rivers", FirstYear: 2001, FirstPublished: &pubDate, AuthorIDs: []string{"OL1A"}, AuthorNames: []string{"Ada Quill"},
				CoverID: "11", Languages: []string{"eng"}, PagesMedian: 320},
			{ID: "OL2W", Title: "The Glass Rivers Omnibus", FirstYear: 2010, AuthorIDs: []string{"OL1A"}},
			{ID: "OL3W", Title: "Salt Engines", FirstYear: 2026, FirstPublished: &nextDate, AuthorIDs: []string{"OL1A"}},
		},
		editions: map[string][]plugin.BookEditionRecord{"OL1W": {
			{ID: "OL1M", WorkID: "OL1W", Title: "Glass Rivers", ISBN13: []string{isbnGlass}, Format: "ebook", Languages: []string{"eng"}},
			{ID: "OL2M", WorkID: "OL1W", Title: "Glass Rivers", Format: "audiobook", DurationSec: 36000, Narrators: []string{"Rae Moss"}},
		}}}}
	f.svc = New(Deps{Repo: st.Books(), Files: st.Library(), Cache: st.Metadata(), Pub: f.pub,
		Metadata: func() (plugin.BookMetadata, bool) {
			if f.noMD {
				return nil, false
			}
			return f.meta, true
		},
		RootFolders: func() []string { return []string{f.root} }, Modes: func(domain.MediaKind) domain.KindMode { return f.mode },
		Now: func() time.Time { f.clock.Lock(); defer f.clock.Unlock(); return f.now }, Log: slog.New(slog.NewTextHandler(f.logs, nil))})
	return f
}

func (f *fixture) advance(d time.Duration) {
	f.clock.Lock()
	f.now = f.now.Add(d)
	f.clock.Unlock()
}

func (f *fixture) add(t *testing.T, req AddAuthorRequest) domain.Author {
	t.Helper()
	if req.OLID == "" {
		req.OLID = "OL1A"
	}
	if req.Formats == nil {
		req.Formats = []string{"ebook"}
	}
	a, created, err := f.svc.AddAuthor(context.Background(), req)
	if err != nil || !created {
		t.Fatalf("add: %v %v", created, err)
	}
	f.svc.Stop()
	return a
}

// unitsByTitle maps "title/format" to the unit.
func (f *fixture) unitsByTitle(t *testing.T, authorID int64) map[string]domain.BookUnit {
	t.Helper()
	ctx := context.Background()
	works, err := f.st.Books().Works(ctx, authorID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]domain.BookUnit{}
	for _, w := range works {
		us, err := f.st.Books().Units(ctx, w.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range us {
			out[w.Title+"/"+string(u.Format)] = u
		}
	}
	return out
}

// sideSQL runs statements on a second connection to the fixture's
// database, outside the store, to break it in a chosen place.
func (f *fixture) sideSQL(t *testing.T, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Dir(), store.DBFile)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// refuse makes the store's op ("INSERT", "UPDATE" or "DELETE") on table fail.
func (f *fixture) refuse(t *testing.T, op, table string) {
	t.Helper()
	f.sideSQL(t, "CREATE TRIGGER refuse_"+op+"_"+table+" BEFORE "+op+" ON "+table+" BEGIN SELECT RAISE(ABORT, 'refused'); END")
}
