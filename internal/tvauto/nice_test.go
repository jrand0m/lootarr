// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/tv"
)

// longShow has 30 seasons of three aired episodes each.
func longShow() plugin.SeriesRecord {
	r := plugin.SeriesRecord{IDs: map[string]string{"tmdb": "77", "tvdb": "321"}, Title: "Example Show", Year: 1990, RuntimeMin: 30}
	for s := 1; s <= 30; s++ {
		for n := 1; n <= 3; n++ {
			r.Episodes = append(r.Episodes, plugin.EpisodeRecord{Season: s, Number: n, AirAt: at(-4000 + 100*s + n)})
		}
	}
	return r
}

// trackerIndexer holds every release of the show and answers like a real
// indexer: a season or episode search finds what names it, a search without
// a season finds everything. As a pager it vouches for complete answers.
type trackerIndexer struct {
	mu      sync.Mutex
	titles  []string
	queries []domain.SearchRequest
}

func (f *trackerIndexer) Test(context.Context) error                { return nil }
func (f *trackerIndexer) Caps(context.Context) (plugin.Caps, error) { return plugin.Caps{}, nil }
func (f *trackerIndexer) Feed(context.Context, domain.MediaKind, string) ([]domain.Release, string, error) {
	return nil, "", nil
}
func (f *trackerIndexer) Resolve(context.Context, domain.Release) (plugin.Payload, error) {
	return plugin.Payload{}, nil
}

func (f *trackerIndexer) Search(_ context.Context, r domain.SearchRequest) ([]domain.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, r)
	var out []domain.Release
	for _, t := range f.titles {
		out = append(out, release(t))
	}
	if r.Season > 0 {
		out = nice.Narrow(out, r.Season, r.Episodes)
	}
	return out, nil
}

func (f *trackerIndexer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queries)
}

type vouchingIndexer struct{ *trackerIndexer }

func (v vouchingIndexer) SearchAll(ctx context.Context, r domain.SearchRequest) ([]domain.Release, bool, error) {
	rels, err := v.Search(ctx, r)
	return rels, true, err
}

// the tracker has packs of seasons 19 and 23, and only single episodes of
// season 30.
var trackerTitles = []string{
	"Example.Show.S19.1080p.WEB-DL.x264-GRP", "Example.Show.S23.1080p.WEB-DL.x264-GRP",
	"Example.Show.S30E01.1080p.WEB-DL.x264-GRP", "Example.Show.S30E02.1080p.WEB-DL.x264-GRP", "Example.Show.S30E03.1080p.WEB-DL.x264-GRP",
	"Example.Show.S05.1080p.WEB-DL.x264-GRP",
}

type niceEnv struct {
	*env
	tracker *trackerIndexer
	store   *nice.Memory
	set     nice.Settings
	series  domain.Series
	sent    int // bus events already delivered
}

// newNiceEnv adds the long show with nothing monitored. With on, the
// indexer is wrapped by the caching indexer and nice indexing is on.
func newNiceEnv(t *testing.T, on bool) *niceEnv {
	t.Helper()
	e := newEnv(t)
	n := &niceEnv{env: e, tracker: &trackerIndexer{titles: trackerTitles}, store: &nice.Memory{}, set: nice.Defaults()}
	modes := domain.Modes(func(domain.MediaKind) domain.KindMode { return e.mode })
	now := func() time.Time { return day0 }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.tv = tv.New(tv.Deps{Repo: e.st.TV(), Files: e.st.Library(), Pub: e.pub, Modes: modes, Now: now, Log: log,
		Metadata:    func() (plugin.SeriesMetadata, bool) { return meta{longShow()}, true },
		RootFolders: func() []string { return []string{t.TempDir()} }})
	var impl plugin.Indexer = vouchingIndexer{n.tracker}
	var settings func() nice.Settings
	if on {
		impl = nice.Indexer{Indexer: impl, Key: "ix", Store: n.store, Settings: func() nice.Settings { return n.set }, Now: now}
		settings = func() nice.Settings { return n.set }
	}
	e.svc = New(Deps{TV: e.tv, Files: e.st.Library(), Queue: e.q, Blocklist: e.st.Blocklist(), Cursors: e.cur,
		Indexers: func() []automation.Indexer { return []automation.Indexer{{Key: "ix", Impl: impl}} },
		Pub:      e.pub, Modes: modes, Searches: e.st.Searches(), Now: now, Log: log, Nice: settings})
	s, _, err := e.tv.Add(ctx, tv.AddRequest{TMDBID: 77, Monitor: "none"})
	if err != nil {
		t.Fatal(err)
	}
	n.series = s
	n.deliver()
	return n
}

// deliver feeds the events published since the last call to the automation,
// as the bus does.
func (n *niceEnv) deliver() {
	n.pub.mu.Lock()
	evs := slices.Clone(n.pub.evs[n.sent:])
	n.sent = len(n.pub.evs)
	n.pub.mu.Unlock()
	for _, ev := range evs {
		n.svc.OnEvent(ctx, ev)
	}
}

func (n *niceEnv) monitorSeason(t *testing.T, season int, on bool) {
	t.Helper()
	if err := n.tv.SetSeasonMonitored(ctx, n.series.ID, season, on); err != nil {
		t.Fatal(err)
	}
	n.deliver()
}

// runPending runs the pending bundles as the bundler would once they are due.
func (n *niceEnv) runPending() {
	for _, b := range n.svc.bundles.Pending() {
		n.svc.bundles.Drop(b.Key)
		n.svc.runBundle(ctx, b.Key, b.Items)
	}
}

func (n *niceEnv) bundled(t *testing.T) domain.SearchBundledData {
	t.Helper()
	n.pub.mu.Lock()
	defer n.pub.mu.Unlock()
	for _, ev := range n.pub.evs {
		if ev.Type == domain.EvSearchBundled {
			if len(ev.Items) != 1 || ev.Items[0].Title != "Example Show" || ev.Actor != "automation" {
				t.Errorf("bundle event names %+v by %s", ev.Items, ev.Actor)
			}
			return ev.Data.(domain.SearchBundledData)
		}
	}
	t.Fatal("no search.bundled event")
	return domain.SearchBundledData{}
}

// The owner's case: seasons 23, 19 and 30 monitored within half a minute.
// Without nice indexing the backlog sends 3 season searches. With it, one
// series-level search answers all of them, and the grabs are the same.
func TestThreeSeasonClicksAreOneSearch(t *testing.T) {
	before := newNiceEnv(t, false)
	for _, s := range []int{23, 19, 30} {
		before.monitorSeason(t, s, true)
	}
	if before.tracker.count() != 0 || len(before.svc.bundles.Pending()) != 0 {
		t.Fatal("without nice indexing monitoring searches nothing")
	}
	before.svc.SearchWanted(ctx, before.svc.Index().IDs()) // the hourly backlog
	want := before.q.titles()

	n := newNiceEnv(t, true)
	for _, s := range []int{23, 19, 30} {
		n.monitorSeason(t, s, true)
	}
	pending := n.svc.bundles.Pending()
	if n.tracker.count() != 0 || len(pending) != 1 || pending[0].Key != n.series.ID || len(pending[0].Items) != 9 {
		t.Fatalf("clicks must wait in one bundle: %d queries, %+v", n.tracker.count(), pending)
	}
	n.runPending()
	got := n.q.titles()
	slices.Sort(got)
	slices.Sort(want)
	if before.tracker.count() != 3 || n.tracker.count() != 1 || n.tracker.queries[0].Season != 0 || n.tracker.queries[0].Limit != 300 {
		t.Fatalf("queries: %d without, %d with (%+v)", before.tracker.count(), n.tracker.count(), n.tracker.queries)
	}
	if !slices.Equal(got, want) || len(got) != 3 {
		t.Fatalf("grabs differ:\nwith    %v\nwithout %v", got, want)
	}
	d := n.bundled(t)
	if d.Items != 9 || !slices.Equal(d.Seasons, []int{19, 23, 30}) || d.Searches != 3 || d.Sent != 1 || d.Stored != 3 || d.WithoutStored != 3 || d.Indexers != 1 {
		t.Errorf("bundle event %+v", d)
	}
}

// Coming back within a day asks the indexer nothing.
func TestRepeatWithinADayAsksNothing(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 5, true)
	n.monitorSeason(t, 6, true)
	n.runPending()
	asked := n.tracker.count()
	if asked != 1 {
		t.Fatalf("first bundle: %d queries", asked)
	}
	for _, s := range []int{6, 7} { // season 6 found nothing; 7 is new to this answer too
		if _, err := n.svc.SearchSeason(ctx, n.series.ID, s, domain.OriginAutomatic); err != nil {
			t.Fatal(err)
		}
	}
	if n.tracker.count() != asked {
		t.Errorf("searched again within a day: %d queries", n.tracker.count()-asked)
	}
}

// One season keeps today's season search.
func TestOneSeasonKeepsItsSeasonSearch(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 30, true)
	n.runPending()
	if n.tracker.count() != 1 || n.tracker.queries[0].Season != 30 || len(n.q.titles()) != 1 {
		t.Fatalf("queries %+v grabs %v", n.tracker.queries, n.q.titles())
	}
}

func TestUnmonitoringTakesEpisodesOutOfTheBundle(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 19, true)
	n.monitorSeason(t, 23, true)
	n.monitorSeason(t, 19, false)
	if p := n.svc.bundles.Pending(); len(p) != 1 || len(p[0].Items) != 3 {
		t.Fatalf("pending %+v", p)
	}
	n.monitorSeason(t, 23, false)
	if p := n.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("pending %+v", p)
	}
}

func TestSeriesMonitoringBundlesEveryWantedEpisode(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 2, true)
	if _, err := n.tv.Update(ctx, n.series.ID, tv.Patch{Monitored: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	n.deliver()
	if p := n.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("series unmonitored, still pending %+v", p)
	}
	if _, err := n.tv.Update(ctx, n.series.ID, tv.Patch{Monitored: boolPtr(true)}); err != nil {
		t.Fatal(err)
	}
	n.deliver()
	if p := n.svc.bundles.Pending(); len(p) != 1 || len(p[0].Items) != 3 {
		t.Fatalf("pending %+v", p)
	}
}

func boolPtr(b bool) *bool { return &b }

func TestMonitoringStartsNoSearchWhenOff(t *testing.T) {
	n := newNiceEnv(t, true)
	n.set.Enabled = false
	n.monitorSeason(t, 19, true)
	if p := n.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("pending %+v", p)
	}
	n.set.Enabled = true
	n.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemUpdated, Actor: "system", Items: []domain.EventItem{n.series.EventItem()},
		Data: domain.ItemEventData{Monitored: true, Changed: []string{"monitored"}}})
	n.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemUpdated, Actor: "user", Items: []domain.EventItem{n.series.EventItem()},
		Data: domain.ItemEventData{Monitored: true, Changed: []string{"metadata"}}})
	if p := n.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("only the user's monitoring changes bundle: %+v", p)
	}
}

func TestBundleOfNothingWantedRunsNothing(t *testing.T) {
	n := newNiceEnv(t, true)
	n.svc.runBundle(ctx, n.series.ID, []int64{999})
	n.mode = domain.ModeDisabled
	n.monitorSeason(t, 19, true)
	n.svc.runBundle(ctx, n.series.ID, n.svc.Index().SeriesWanted(n.series.ID))
	if n.tracker.count() != 0 || n.pub.has(domain.EvSearchBundled) {
		t.Errorf("%d queries", n.tracker.count())
	}
}

// The bundler runs a bundle on its own once it is quiet.
func TestBundlesRunInTheBackground(t *testing.T) {
	n := newNiceEnv(t, true)
	n.set.QuietFor = 10 * time.Millisecond
	n.svc.bundles.Now = time.Now
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	n.svc.StartBundles(c)
	n.monitorSeason(t, 30, true)
	n.svc.WaitBundles()
	if n.tracker.count() != 1 || !n.pub.has(domain.EvSearchBundled) {
		t.Errorf("%d queries", n.tracker.count())
	}
}

func TestSeriesSpanningSeasons(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 1, true)
	n.monitorSeason(t, 2, true)
	ids := n.svc.Index().SeriesWanted(n.series.ID)
	if got := seriesSpanningSeasons(n.svc.Index(), ids[:3]); len(got) != 0 {
		t.Errorf("one season: %v", got)
	}
	if got := seriesSpanningSeasons(n.svc.Index(), append([]int64{999}, ids...)); !slices.Equal(got, []int64{n.series.ID}) {
		t.Errorf("two seasons: %v", got)
	}
}

// A season search that grabs nothing falls back to one search per wanted
// episode; a complete season answer answers those without asking again.
func TestEpisodeFallbackIsAnsweredFromTheSeasonAnswer(t *testing.T) {
	counts := map[bool]int{}
	for _, on := range []bool{false, true} {
		n := newNiceEnv(t, on)
		n.monitorSeason(t, 8, true) // the tracker has nothing for season 8
		if _, err := n.svc.SearchSeason(ctx, n.series.ID, 8, domain.OriginAutomatic); err != nil {
			t.Fatal(err)
		}
		counts[on] = n.tracker.count()
	}
	if counts[false] != 4 || counts[true] != 1 {
		t.Errorf("queries without %d, with %d", counts[false], counts[true])
	}
}

// Interactive search answers from stored results, says when they were
// stored, and asks anew with ?fresh=1.
func TestInteractiveSearchUsesStoredResultsUnlessFresh(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 19, true)
	srv := testkit.Serve(t, func(m testkit.Mux) { n.svc.Mount(m) })
	path := fmt.Sprintf("/api/v1/series/%d/seasons/19/releases", n.series.ID)
	for i, c := range []struct {
		query   string
		queries int
		cached  bool
	}{{"", 1, false}, {"", 1, true}, {"?fresh=1", 2, false}} {
		code, body := testkit.Do(t, srv, "GET", path+c.query, "")
		if code != 200 || n.tracker.count() != c.queries || strings.Contains(body, `"cachedAt"`) != c.cached {
			t.Fatalf("search %d: %d, %d queries, body %s", i, code, n.tracker.count(), body)
		}
	}
	ids := n.svc.Index().SeriesWanted(n.series.ID)
	code, _ := testkit.Do(t, srv, "GET", fmt.Sprintf("/api/v1/episodes/%d/releases?fresh=1", ids[0]), "")
	if code != 200 || n.tracker.count() != 3 {
		t.Fatalf("episode fresh: %d, %d queries", code, n.tracker.count())
	}
}

// A failed download's episodes are searched again by asking the indexers
// anew: kept answers hold nothing the first search did not see.
func TestFailureResearchAsksAnew(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 30, true)
	n.runPending()
	ids := n.svc.Index().SeriesWanted(n.series.ID)
	asked := n.tracker.count()
	n.q.grabs = nil // the failed download is no longer in the queue
	n.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{n.tv.EpisodeItem(ctx, ids[0])},
		Data: domain.DownloadEventData{Reason: "stalled"}})
	if n.tracker.count() == asked {
		t.Error("the re-search was answered from kept results")
	}
}

// Only indexers that vouch for complete answers get the series search.
func TestSeriesSearchOnlyOnVouchingIndexers(t *testing.T) {
	n := newNiceEnv(t, true)
	plain := &trackerIndexer{titles: trackerTitles}
	wrapped := &trackerIndexer{titles: trackerTitles}
	n.svc.d.Indexers = func() []automation.Indexer {
		return []automation.Indexer{{Key: "plain", Impl: plain},
			{Key: "wrapped", Impl: nice.Indexer{Indexer: wrapped, Key: "wrapped", Store: n.store, Settings: func() nice.Settings { return n.set }, Now: func() time.Time { return day0 }}}}
	}
	n.monitorSeason(t, 19, true)
	n.monitorSeason(t, 23, true)
	n.runPending()
	for _, ix := range []*trackerIndexer{plain, wrapped} {
		for _, q := range ix.queries {
			if q.Limit > 0 {
				t.Fatalf("a series search went to an indexer that cannot vouch: %+v", q)
			}
		}
		if ix.count() != 2 {
			t.Errorf("%d queries, want the two season searches", ix.count())
		}
	}
}

func TestBundleOfAGoneSeriesRunsNothing(t *testing.T) {
	n := newNiceEnv(t, true)
	n.monitorSeason(t, 19, true)
	n.svc.runBundle(ctx, 999, n.svc.Index().SeriesWanted(n.series.ID))
	if n.tracker.count() != 0 || n.pub.has(domain.EvSearchBundled) {
		t.Errorf("%d queries", n.tracker.count())
	}
}

func TestBundleIsLogged(t *testing.T) {
	n := newNiceEnv(t, true)
	var logged strings.Builder
	n.svc.d.Log = slog.New(slog.NewTextHandler(&logged, nil))
	n.monitorSeason(t, 30, true)
	n.runPending()
	if !strings.Contains(logged.String(), `msg="bundled search" series="Example Show" episodes=3 seasons=[30] searches=1 sent=1 stored=0 withoutStored=1`) {
		t.Errorf("log %q", logged.String())
	}
}

func TestNewFillsDefaults(t *testing.T) {
	s := New(Deps{})
	if s.d.Now == nil || s.d.Log == nil || s.d.PackThreshold != DefaultPackThreshold || s.bundles.Settings().Enabled {
		t.Errorf("defaults %+v", s.d)
	}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	if s := New(Deps{Log: l, PackThreshold: 0.9}); s.d.Log != l || s.d.PackThreshold != 0.9 {
		t.Errorf("given values replaced: %+v", s.d)
	}
}
