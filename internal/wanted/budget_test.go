// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wanted_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/calendar"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

const (
	budgetItems     = 5000
	calendarEntries = 1000
	heldBudget      = 512 << 10 // bytes the upgrade gaps of 5 000 items may hold
	requestBudget   = 2 << 20   // bytes one page, calendar read or feed may allocate
)

// heapInUse is the live heap after a collection.
func heapInUse() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// allocated is the heap fn allocates, live or not.
func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func skipBudget(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("seeds thousands of items")
	}
	if raceDetector {
		t.Skip("the race detector inflates memory; the budget is measured without it")
	}
}

// cutoffIndex holds budgetItems movies below their cutoff, with their
// upgrade gaps when withGaps is set.
func cutoffIndex(withGaps bool) *automation.Index {
	x := automation.NewIndex()
	for id := int64(1); id <= budgetItems; id++ {
		e := automation.Entry{Movie: domain.Movie{ID: id, Title: "Movie", Monitored: true}, Reason: automation.ReasonCutoffUnmet,
			Current: &decide.CurrentFile{Quality: "webdl-720p"}, Available: true}
		if withGaps {
			e.Upgrade = &automation.UpgradeGap{CurrentQuality: "webdl-720p", CutoffQuality: "webdl-1080p"}
		}
		x.Put(e)
	}
	return x
}

type searchStates map[int64]domain.SearchState

func (s searchStates) States(context.Context, domain.MediaKind) (map[int64]domain.SearchState, error) {
	return s, nil
}

// everySearched is a search state for each of the budget items.
func everySearched() searchStates {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := searchStates{}
	for id := int64(1); id <= budgetItems; id++ {
		s[id] = domain.SearchState{Item: domain.ItemRef{Kind: domain.KindMovie, ID: id}, LastSearched: &at, LastResult: &domain.SearchEventData{Releases: 3}}
	}
	return s
}

func cutoffHandler(x *automation.Index, states automation.StateLister) http.HandlerFunc {
	return automation.WantedPage[automation.Entry]{Kind: domain.KindMovie, States: states, Page: x.Page,
		Fill: func(e *automation.Entry, s map[int64]domain.SearchState) {
			e.Search = automation.StateOf(s, e.Movie.ID)
		}}.
		Handler(automation.ReasonCutoffUnmet)
}

// discard is a response writer that keeps the status and counts the body,
// so a measurement holds only what the server allocates.
type discard struct {
	header http.Header
	code   int
	size   int
}

func (d *discard) Header() http.Header { return d.header }

func (d *discard) WriteHeader(code int) { d.code = code }

func (d *discard) Write(b []byte) (int, error) {
	if d.code == 0 {
		d.code = http.StatusOK
	}
	d.size += len(b)
	return len(b), nil
}

func serve(h http.Handler, target string) *discard {
	w := &discard{header: http.Header{}}
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

// The upgrade gaps of 5 000 items below cutoff stay within half a MiB of
// live heap, and a page of the largest size allocates at most 2 MiB.
func TestCutoffListStaysWithinTheBudget(t *testing.T) {
	skipBudget(t)
	base := heapInUse()
	plain := cutoffIndex(false)
	withoutGaps := heapInUse() - base
	runtime.KeepAlive(plain)
	plain = nil
	base = heapInUse()
	gapped := cutoffIndex(true)
	withGaps := heapInUse() - base
	if withGaps > withoutGaps && withGaps-withoutGaps > heldBudget {
		t.Fatalf("upgrade gaps hold %d bytes for %d items (budget %d)", withGaps-withoutGaps, budgetItems, heldBudget)
	}
	h := cutoffHandler(gapped, everySearched())
	var w *discard
	n := allocated(func() { w = serve(h, "/?limit=200") })
	if w.code != http.StatusOK || n > requestBudget {
		t.Fatalf("a page answered %d and allocated %d bytes (budget %d)", w.code, n, requestBudget)
	}
	t.Logf("gaps hold %d bytes; a page of 200 allocates %d bytes", int64(withGaps)-int64(withoutGaps), n)
}

// BenchmarkCutoffPage serves the first default page of 5 000 movies below
// their cutoff, each searched before.
func BenchmarkCutoffPage(b *testing.B) {
	h := cutoffHandler(cutoffIndex(true), everySearched())
	b.ReportAllocs()
	for b.Loop() {
		if w := serve(h, "/"); w.code != http.StatusOK {
			b.Fatal(w.code)
		}
	}
}

type upcoming []tv.CalendarItem

func (u upcoming) Upcoming(context.Context, time.Time, time.Time) ([]tv.CalendarItem, error) {
	return u, nil
}

type releasing []domain.Movie

func (r releasing) ReleasingBetween(_ context.Context, _, _ time.Time, fn func(domain.Movie) error) error {
	for _, m := range r {
		if err := fn(m); err != nil {
			return err
		}
	}
	return nil
}

type noneLive struct{}

func (noneLive) LiveItems(context.Context, domain.MediaKind) (map[int64]bool, error) {
	return map[int64]bool{}, nil
}

// busyCalendar has calendarEntries entries spread over the 62 days from
// start: half episodes, half movie releases.
func busyCalendar(start time.Time) calendar.Deps {
	var eps upcoming
	var mvs releasing
	for i := range calendarEntries / 2 {
		at := start.Add(time.Duration(i) * 62 * 24 * time.Hour / (calendarEntries / 2))
		eps = append(eps, tv.CalendarItem{Episode: tv.EpisodeView{Episode: domain.Episode{ID: int64(i + 1), SeriesID: 1, Season: 1, Number: i + 1,
			Title: "Episode", AirAt: &at, Monitored: true, RuntimeMin: 45}}, Series: tv.SeriesRef{ID: 1, Title: "Series"}})
		mvs = append(mvs, domain.Movie{ID: int64(i + 1), Title: "Movie", Monitored: true, Digital: &at})
	}
	return calendar.Deps{TV: eps, Movies: mvs, Queue: noneLive{},
		Modes: func(domain.MediaKind) domain.KindMode { return domain.ModeActive }, Now: func() time.Time { return start }}
}

type routes struct{ *http.ServeMux }

func (m routes) Handle(p string, h http.HandlerFunc) { m.HandleFunc(p, h) }

func (m routes) HandleFeed(p string, h, _ http.HandlerFunc) { m.HandleFunc(p, h) }

// A 62-day calendar of 1 000 entries and the feed of the same entries each
// allocate at most 2 MiB.
func TestCalendarAndFeedStayWithinTheBudget(t *testing.T) {
	skipBudget(t)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d := busyCalendar(start)
	m := routes{http.NewServeMux()}
	d.Mount(m)
	d.MountFeed(m)
	for _, target := range []string{"/api/v1/calendar?from=2026-12-01&to=2027-02-01", "/feed/calendar.ics"} {
		var w *discard
		n := allocated(func() { w = serve(m, target) })
		if w.code != http.StatusOK || w.size == 0 || n > requestBudget {
			t.Fatalf("%s answered %d and allocated %d bytes (budget %d)", target, w.code, n, requestBudget)
		}
		t.Logf("%s: %d bytes allocated for a %d-byte body", target, n, w.size)
	}
}
