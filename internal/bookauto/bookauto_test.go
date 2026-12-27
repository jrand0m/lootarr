// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bookauto

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var (
	ctx = context.Background()
	now = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
)

func at(y int) *time.Time { t := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC); return &t }

type fakeQueue struct {
	mu    sync.Mutex
	grabs []queue.GrabRequest
}

func (q *fakeQueue) Grab(_ context.Context, r queue.GrabRequest) (domain.Grab, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.grabs = append(q.grabs, r)
	return domain.Grab{ID: int64(len(q.grabs)), Release: r.Release}, nil
}

func (q *fakeQueue) GrabbedBefore(context.Context, domain.ItemRef, domain.Release) (bool, error) {
	return false, nil
}

func (q *fakeQueue) QueuedQualities(_ context.Context, item domain.ItemRef) ([]string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, g := range q.grabs {
		if g.Items[0].Ref == item {
			return []string{g.Decision.Quality}, nil
		}
	}
	return nil, nil
}

func (q *fakeQueue) count() int { q.mu.Lock(); defer q.mu.Unlock(); return len(q.grabs) }

// indexer answers a book search with the asked title as EPUB and PDF, and
// a collection of the author's two works.
type indexer struct {
	mu    sync.Mutex
	reqs  []domain.SearchRequest
	fresh []bool // whether each search asked past the cache
}

func (ix *indexer) Test(context.Context) error { return nil }
func (ix *indexer) Caps(context.Context) (plugin.Caps, error) {
	return plugin.Caps{Modes: []domain.SearchMode{domain.SearchBook}}, nil
}
func (ix *indexer) Search(ctx context.Context, req domain.SearchRequest) ([]domain.Release, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.reqs = append(ix.reqs, req)
	ix.fresh = append(ix.fresh, nice.Fresh(ctx))
	base := req.IDs["author"] + " - " + req.IDs["title"]
	return []domain.Release{rel(base + " (2001) [EPUB]"), rel(base + " (2001) [PDF]")}, nil
}
func (ix *indexer) Feed(context.Context, domain.MediaKind, string) ([]domain.Release, string, error) {
	return nil, "", nil
}
func (ix *indexer) Resolve(context.Context, domain.Release) (plugin.Payload, error) {
	return plugin.Payload{}, nil
}
func (ix *indexer) count() int { ix.mu.Lock(); defer ix.mu.Unlock(); return len(ix.reqs) }

func rel(title string) domain.Release {
	return domain.Release{ID: title, Title: title, Protocol: domain.ProtoTorrent, Size: 2e6, Seeders: 30,
		Indexers: []domain.IndexerRef{{Key: "ix"}}, InfoHash: title, Categories: []int{7000}}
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

func (r *recorder) count(t domain.EventType) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, ev := range r.evs {
		if ev.Type == t {
			n++
		}
	}
	return n
}

type fixture struct {
	svc    *Service
	q      *fakeQueue
	ix     *indexer
	pub    *recorder
	st     *store.Store
	mode   domain.KindMode
	author domain.Author
	works  []domain.Work
	logs   *bytes.Buffer
}

// newFixture stores one author with three works: Glass Rivers (out, ebook
// monitored, audiobook wanted but not monitored), Salt Engines (out, ebook
// not monitored) and Far Tides (not out yet, ebook monitored).
func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := &fixture{st: st, q: &fakeQueue{}, ix: &indexer{}, pub: &recorder{}, mode: domain.ModeActive, logs: &bytes.Buffer{}}
	ebook := func(mon bool) domain.BookUnit {
		return domain.BookUnit{Format: domain.FormatEbook, Wanted: true, Monitored: mon}
	}
	f.author, _, err = st.Books().AddAuthor(ctx, domain.Author{OLID: "OL1A", Name: "Ada Quill", RootFolder: "/b", Path: "/b/Ada Quill",
		EbookProfile: "ebook", AudiobookProfile: "audiobook", MetadataProfile: "standard", NewWorks: domain.NewWorksAll, Monitored: true, AddedAt: now},
		[]store.NewWork{
			{Work: domain.Work{OLID: "OL1W", Title: "Glass Rivers", FirstYear: 2001, PublishDate: at(2001)},
				Units: []domain.BookUnit{ebook(true), {Format: domain.FormatAudiobook, Wanted: true}}},
			{Work: domain.Work{OLID: "OL2W", Title: "Salt Engines", FirstYear: 2003, PublishDate: at(2003)}, Units: []domain.BookUnit{ebook(false)}},
			{Work: domain.Work{OLID: "OL3W", Title: "Far Tides", FirstYear: 2030, PublishDate: at(2030)}, Units: []domain.BookUnit{ebook(true)}},
		})
	if err != nil {
		t.Fatal(err)
	}
	f.works, _ = st.Books().Works(ctx, f.author.ID)
	modes := domain.Modes(func(domain.MediaKind) domain.KindMode { return f.mode })
	f.svc = New(Deps{Books: st.Books(), Files: st.Library(), Queue: f.q, Blocklist: st.Blocklist(), Pub: f.pub, Modes: modes,
		Searches: st.Searches(), Now: func() time.Time { return now },
		Indexers: func() []automation.Indexer { return []automation.Indexer{{Key: "ix", Impl: f.ix}} },
		Log:      slog.New(slog.NewTextHandler(f.logs, nil))})
	if err := f.svc.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

// unit is the unit of a work (by title) in a format.
func (f *fixture) unit(t *testing.T, title string, format domain.BookFormat) domain.BookUnit {
	t.Helper()
	for _, w := range f.works {
		units, _ := f.st.Books().Units(ctx, w.ID)
		for _, u := range units {
			if w.Title == title && u.Format == format {
				return u
			}
		}
	}
	t.Fatalf("no %s unit of %s", format, title)
	return domain.BookUnit{}
}

func (f *fixture) file(t *testing.T, u domain.BookUnit, quality string) {
	t.Helper()
	if _, err := f.st.Library().SaveFile(ctx, domain.LibraryFile{Item: u.Ref(), Path: "/b/" + quality + string(u.Format),
		Size: 1, Quality: quality}); err != nil {
		t.Fatal(err)
	}
}

func TestWantedReason(t *testing.T) {
	ebook, _ := books.QualityProfile(domain.Author{}, domain.FormatEbook), 0
	a := domain.Author{Monitored: true}
	w := domain.Work{PublishDate: at(2001)}
	u := domain.BookUnit{Format: domain.FormatEbook, Wanted: true, Monitored: true}
	off := func(fn func(*domain.Author, *domain.Work, *domain.BookUnit)) automation.Reason {
		a2, w2, u2 := a, w, u
		fn(&a2, &w2, &u2)
		return WantedReason(a2, w2, u2, nil, ebook, now)
	}
	cases := map[string]struct {
		got, want automation.Reason
	}{
		"missing":            {WantedReason(a, w, u, nil, ebook, now), automation.ReasonMissing},
		"no date is out":     {off(func(_ *domain.Author, w *domain.Work, _ *domain.BookUnit) { w.PublishDate = nil }), automation.ReasonMissing},
		"author unmonitored": {off(func(a *domain.Author, _ *domain.Work, _ *domain.BookUnit) { a.Monitored = false }), automation.ReasonNotWanted},
		"unit unmonitored":   {off(func(_ *domain.Author, _ *domain.Work, u *domain.BookUnit) { u.Monitored = false }), automation.ReasonNotWanted},
		"format not wanted":  {off(func(_ *domain.Author, _ *domain.Work, u *domain.BookUnit) { u.Wanted = false }), automation.ReasonNotWanted},
		"not out yet":        {off(func(_ *domain.Author, w *domain.Work, _ *domain.BookUnit) { w.PublishDate = at(2030) }), automation.ReasonNotWanted},
		"below cutoff":       {WantedReason(a, w, u, []domain.LibraryFile{{Quality: "ebook-pdf"}}, ebook, now), automation.ReasonCutoffUnmet},
		"at cutoff":          {WantedReason(a, w, u, []domain.LibraryFile{{Quality: "ebook-epub"}}, ebook, now), automation.ReasonNotWanted},
	}
	for name, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", name, c.got, c.want)
		}
	}
}

func TestIndexKeepsUnitIDsPerAuthor(t *testing.T) {
	x := NewIndex()
	given := []int64{9, 3, 5}
	x.PutAuthor(1, given)
	x.PutAuthor(2, []int64{4})
	if got := x.OfAuthor(1); !slices.Equal(got, []int64{3, 5, 9}) || !slices.Equal(given, []int64{9, 3, 5}) {
		t.Fatalf("author 1: %v, caller's slice %v", got, given)
	}
	x.OfAuthor(1)[0] = 77 // the caller's copy
	if got := x.IDs(); !slices.Equal(got, []int64{3, 4, 5, 9}) {
		t.Fatalf("ids: %v", got)
	}
	for unit, author := range map[int64]int64{3: 1, 5: 1, 9: 1, 4: 2, 6: 0} {
		if a, ok := x.Wanted(unit); a != author || ok != (author != 0) {
			t.Errorf("unit %d: author %d, %v", unit, a, ok)
		}
	}
	if got := x.Keep([]int64{9, 6, 4}); !slices.Equal(got, []int64{9, 4}) {
		t.Errorf("keep: %v", got)
	}
	x.PutAuthor(1, []int64{5})
	x.PutAuthor(2, nil)
	if got := x.IDs(); !slices.Equal(got, []int64{5}) || len(x.authors) != 1 || len(x.OfAuthor(2)) != 0 {
		t.Fatalf("after replacing: %v, %d authors", got, len(x.authors))
	}
}

// A large library must stay cheap to keep: about a word per wanted unit.
func TestIndexIsSmallForALargeLibrary(t *testing.T) {
	const authors, perAuthor = 500, 20
	live := func() uint64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := live()
	x := NewIndex()
	for a := range int64(authors) {
		units := make([]int64, 0, 2*perAuthor)
		for u := range int64(perAuthor) {
			units = append(units, a*perAuthor+u+1)
		}
		x.PutAuthor(a+1, units)
	}
	after := live()
	if n := len(x.IDs()); n != authors*perAuthor {
		t.Fatalf("%d ids", n)
	}
	if grown := int64(after) - int64(before); grown > 512<<10 {
		t.Errorf("%d wanted units keep %d KiB, want at most 512", authors*perAuthor, grown>>10)
	}
}

func TestIndexHoldsMonitoredPublishedUnits(t *testing.T) {
	f := newFixture(t)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	if len(f.svc.Index().IDs()) != 1 || len(f.svc.Index().OfAuthor(f.author.ID)) != 1 {
		t.Fatalf("only Glass Rivers' ebook is wanted: %v", f.svc.Index().IDs())
	}
	if a, ok := f.svc.Index().Wanted(glass.ID); !ok || a != f.author.ID {
		t.Fatalf("the wanted unit's author: %d, %v", a, ok)
	}
	// monitoring the audiobook adds it; importing the ebook leaves the audiobook wanted
	audio := f.unit(t, "Glass Rivers", domain.FormatAudiobook)
	if _, err := f.st.Books().SetUnitsMonitored(ctx, []int64{audio.ID}, true, domain.PinOwner); err != nil {
		t.Fatal(err)
	}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{{Ref: audio.Ref()}}})
	f.file(t, glass, "ebook-epub")
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{{Ref: glass.Ref()}}})
	if _, ok := f.svc.Index().Wanted(glass.ID); ok {
		t.Fatal("an imported ebook at the cutoff is no longer wanted")
	}
	if _, ok := f.svc.Index().Wanted(audio.ID); !ok {
		t.Fatal("the audiobook stays wanted")
	}
	// an author event re-reads, a work event finds its author, a deleted author drops out
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{{Ref: f.author.Ref()}, {Ref: f.works[0].Ref()},
		{Ref: domain.ItemRef{Kind: domain.KindTV, ID: 1}}}})
	if err := f.st.Books().DeleteAuthor(ctx, f.author.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemDeleted, Items: []domain.EventItem{{Ref: f.author.Ref()}}})
	if len(f.svc.Index().IDs()) != 0 {
		t.Fatal("a deleted author leaves the index")
	}
}

func TestSearchOnAddSearchesTheWantedUnitByAuthorAndTitle(t *testing.T) {
	f := newFixture(t)
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{f.author.EventItem()}, Data: domain.ItemEventData{}})
	if f.ix.count() != 0 {
		t.Fatal("added without searchNow does not search")
	}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{f.author.EventItem()}, Data: domain.ItemEventData{SearchNow: true}})
	if f.ix.count() != 1 || f.q.count() != 1 {
		t.Fatalf("one search and one grab: %d %d", f.ix.count(), f.q.count())
	}
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	salt := f.unit(t, "Salt Engines", domain.FormatEbook)
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{{Ref: salt.Ref()}, {Ref: glass.Ref()}},
		Data: domain.ItemEventData{SearchNow: true}})
	if f.ix.count() != 2 {
		t.Fatalf("a book added on its own searches its wanted units only: %d", f.ix.count())
	}
	req := f.ix.reqs[0]
	if req.Kind != domain.KindBook || req.Mode != domain.SearchBook || req.IDs["author"] != "Ada Quill" || req.IDs["title"] != "Glass Rivers" {
		t.Fatalf("%+v", req)
	}
	g := f.q.grabs[0]
	if g.Kind != domain.KindBook || !strings.HasSuffix(g.Release.Title, "[EPUB]") || g.Items[0].Title != "Ada Quill - Glass Rivers (ebook)" {
		t.Fatalf("%+v", g)
	}
	if f.pub.count(domain.EvSearchCompleted) != 2 || !strings.Contains(f.logs.String(), `msg="books: search"`) ||
		!strings.Contains(f.logs.String(), "origin=automatic") {
		t.Fatalf("search logged and announced: %s", f.logs.String())
	}
	st, _ := f.st.Searches().State(ctx, domain.ItemRef{Kind: domain.KindBook, ID: g.Items[0].Ref.ID})
	if st.LastSearched.IsZero() {
		t.Fatal("the search state is kept")
	}
	// queued at EPUB: searching again grabs nothing better
	if sum, _ := f.svc.SearchUnit(ctx, g.Items[0].Ref.ID, domain.OriginAutomatic); sum.Grabbed != "" || f.q.count() != 1 {
		t.Fatalf("%+v", sum)
	}
}

func TestReleaseFailureAndBacklogSearch(t *testing.T) {
	f := newFixture(t)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	item := domain.EventItem{Ref: glass.Ref()}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAvailable, Items: []domain.EventItem{item}})
	if f.ix.count() != 1 {
		t.Fatalf("a released unit is searched: %d", f.ix.count())
	}
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{item}, Data: domain.DownloadEventData{Reason: "stalled"}})
	if f.ix.count() != 2 {
		t.Fatalf("a failure searches again: %d", f.ix.count())
	}
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{item}})
	f.svc.SearchWanted(ctx, f.svc.Index().IDs())
	far := f.unit(t, "Far Tides", domain.FormatEbook)
	f.svc.SearchWanted(ctx, []int64{far.ID})
	if f.ix.count() != 3 {
		t.Fatalf("the backlog searches wanted units only: %d", f.ix.count())
	}
	gone := true
	f.svc.d.Storage = testkit.TakeAway(&gone, "/books", domain.KindBook)
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAvailable, Items: []domain.EventItem{item}})
	if _, err := f.svc.SearchUnit(ctx, glass.ID, domain.OriginAutomatic); f.ix.count() != 3 || !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal("searches wait for the storage", err)
	}
	gone = false
	f.mode = domain.ModeDisabled
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAvailable, Items: []domain.EventItem{item}})
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{item}, Data: domain.DownloadEventData{Reason: "stalled"}})
	if f.ix.count() != 3 {
		t.Fatal("disabled books do not search")
	}
	if _, err := f.svc.SearchUnit(ctx, glass.ID, domain.OriginAutomatic); err == nil {
		t.Fatal("disabled: mode error")
	}
}

func TestShadowModeGrabsNothing(t *testing.T) {
	f := newFixture(t)
	f.mode = domain.ModeShadow
	sum, err := f.svc.SearchAuthor(ctx, f.author.ID, domain.OriginAutomatic)
	if err != nil || sum.Searches != 1 || f.q.count() != 0 || f.pub.count(domain.EvDecisionShadowed) != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	if _, err := f.svc.SearchAuthor(ctx, 999, domain.OriginAutomatic); err == nil {
		t.Fatal("unknown author")
	}
	if _, err := f.svc.SearchUnit(ctx, 999, domain.OriginAutomatic); err == nil {
		t.Fatal("unknown unit")
	}
}

func TestCollectionGrabFillsEveryNamedUnit(t *testing.T) {
	f := newFixture(t)
	salt := f.unit(t, "Salt Engines", domain.FormatEbook)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	sc, err := f.svc.scopeOf(ctx, glass.ID)
	if err != nil {
		t.Fatal(err)
	}
	items := f.svc.grabItems(ctx, sc, rel("Ada Quill - Glass Rivers and Salt Engines Omnibus [EPUB]"))
	if len(items) != 2 || items[0].Ref != glass.Ref() || items[1].Ref != salt.Ref() {
		t.Fatalf("%+v", items)
	}
	if items := f.svc.grabItems(ctx, sc, rel("Ada Quill - Glass Rivers [EPUB]")); len(items) != 1 {
		t.Fatalf("one book fills one unit: %+v", items)
	}
}

type emitter struct{ rows []any }

func (e *emitter) Record(v any) error        { e.rows = append(e.rows, v); return nil }
func (e *emitter) Error(string, error) error { return nil }

func TestInteractiveSearchAndManualGrab(t *testing.T) {
	f := newFixture(t)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	em := &emitter{}
	sum, err := f.svc.Interactive(ctx, glass.ID, em)
	if err != nil || sum.Releases != 2 || len(em.rows) != 2 {
		t.Fatalf("%+v %v %d", sum, err, len(em.rows))
	}
	pdf := "Ada Quill - Glass Rivers (2001) [PDF]"
	g, d, err := f.svc.GrabRelease(ctx, glass.ID, pdf, false, "")
	if err != nil || g.Release.Title != pdf || !d.Decision.Accepted {
		t.Fatalf("%+v %+v %v", g, d, err)
	}
	if _, _, err := f.svc.GrabRelease(ctx, glass.ID, "unknown", false, ""); err != automation.ErrUnknownRelease {
		t.Fatal(err)
	}
	// a release of another format needs the owner's confirmation
	audio := f.unit(t, "Glass Rivers", domain.FormatAudiobook)
	if _, _, err := f.svc.GrabRelease(ctx, audio.ID, pdf, false, ""); err == nil {
		t.Fatal("an ebook for an audiobook unit is not grabbed without confirmation")
	}
	f.mode = domain.ModeDisabled
	if _, err := f.svc.Interactive(ctx, glass.ID, em); err == nil {
		t.Fatal("disabled")
	}
}

func TestBundledSearchOfAnAuthorsUnits(t *testing.T) {
	f := newFixture(t)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	f.svc.runBundle(ctx, f.author.ID, []int64{glass.ID, 999})
	if f.pub.count(domain.EvSearchBundled) != 1 || f.ix.count() != 1 || !strings.Contains(f.logs.String(), `msg="books: bundled search" author="Ada Quill" units=1`) {
		t.Fatalf("%d %s", f.ix.count(), f.logs.String())
	}
	f.svc.runBundle(ctx, f.author.ID, []int64{999})
	f.svc.runBundle(ctx, 999, []int64{glass.ID})
	if f.pub.count(domain.EvSearchBundled) != 1 {
		t.Fatal("nothing wanted or no author: no bundle")
	}
}

func TestAnAutomaticSearchGrabsWithoutOverride(t *testing.T) {
	f := newFixture(t)
	glass := f.unit(t, "Glass Rivers", domain.FormatEbook)
	sum, err := f.svc.SearchUnit(ctx, glass.ID, domain.OriginAutomatic)
	if err != nil || sum.Grabbed != "Ada Quill - Glass Rivers (2001) [EPUB]" || f.q.count() != 1 || f.q.grabs[0].Override {
		t.Fatalf("%+v %v %+v", sum, err, f.q.grabs)
	}
}

func TestAGrabRereadsTheAuthor(t *testing.T) {
	f := newFixture(t)
	glass, salt := f.unit(t, "Glass Rivers", domain.FormatEbook), f.unit(t, "Salt Engines", domain.FormatEbook)
	if _, err := f.st.Books().SetUnitsMonitored(ctx, []int64{salt.ID}, true, domain.PinOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Interactive(ctx, glass.ID, &emitter{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.GrabRelease(ctx, glass.ID, "Ada Quill - Glass Rivers (2001) [EPUB]", false, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.svc.Index().Wanted(salt.ID); !ok {
		t.Fatal("the author's units are read again after a grab")
	}
}

func TestAWorkEventRereadsItsAuthor(t *testing.T) {
	f := newFixture(t)
	salt := f.unit(t, "Salt Engines", domain.FormatEbook)
	if _, err := f.st.Books().SetUnitsMonitored(ctx, []int64{salt.ID}, true, domain.PinOwner); err != nil {
		t.Fatal(err)
	}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindBook,
		Variant: domain.VariantWork, ID: salt.WorkID}}}})
	if _, ok := f.svc.Index().Wanted(salt.ID); !ok {
		t.Fatal("a work event re-reads its author")
	}
	gone := domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantWork, ID: 999}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{{Ref: gone}}, Data: domain.ItemEventData{SearchNow: true}})
	if f.ix.count() != 0 || strings.Contains(f.logs.String(), "search on add") {
		t.Fatalf("an unknown work names no author: %d %s", f.ix.count(), f.logs.String())
	}
}

func TestOneBookAddedOnItsOwnSearchesOnlyItsUnit(t *testing.T) {
	f := newFixture(t)
	salt := f.unit(t, "Salt Engines", domain.FormatEbook) // not monitored, so not wanted
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{{Ref: salt.Ref()}}, Data: domain.ItemEventData{SearchNow: true}})
	if f.ix.count() != 0 {
		t.Fatalf("the author's other works were searched: %d", f.ix.count())
	}
}

func TestAFailureSearchesPastTheCache(t *testing.T) {
	f := newFixture(t)
	item := domain.EventItem{Ref: f.unit(t, "Glass Rivers", domain.FormatEbook).Ref()}
	f.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAvailable, Items: []domain.EventItem{item}})
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{item}, Data: domain.DownloadEventData{Reason: "stalled"}})
	if len(f.ix.fresh) != 2 || f.ix.fresh[0] || !f.ix.fresh[1] {
		t.Fatalf("fresh %v", f.ix.fresh)
	}
}
