// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/torznab"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

const stallCaps = `<?xml version="1.0" encoding="UTF-8"?>
<caps><server title="Fake"/><limits max="100" default="50"/>
<searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,imdbid,tmdbid"/></searching>
<categories><category id="2000" name="Movies"/></categories></caps>`

const stallResults = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
<item><title>Example.Movie.2021.1080p.WEB-DL.x264-%s</title><guid>%s</guid><link>http://example.org/dl/%s</link>
<size>4000000000</size><pubDate>Mon, 01 Jan 2024 00:00:00 +0000</pubDate>
<torznab:attr name="seeders" value="10"/><torznab:attr name="infohash" value="%s"/></item>
</channel></rss>`

// fakeTorznab answers caps and searches and counts the search queries it got.
type fakeTorznab struct {
	srv      *httptest.Server
	mu       sync.Mutex
	searches int
}

func newFakeTorznab(t *testing.T, name string) *fakeTorznab {
	f := &fakeTorznab{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = io.WriteString(w, stallCaps)
			return
		}
		f.mu.Lock()
		f.searches++
		f.mu.Unlock()
		_, _ = io.WriteString(w, strings.NewReplacer("%s", name).Replace(stallResults))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTorznab) got() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.searches
}

func torznabIndexer(t *testing.T, client *httpx.Client, key string, f *fakeTorznab) Indexer {
	t.Helper()
	ref := domain.IntegrationRef{Type: string(plugin.KindIndexer), Key: domain.ObjectKey(key)}
	impl, err := torznab.New(plugin.Instance{Key: domain.ObjectKey(key), Name: key, PluginID: torznab.ID,
		Settings: plugin.Settings{"url": f.srv.URL, "apiKey": "k"}, Env: testEnvOf(client.For(ref))})
	if err != nil {
		t.Fatal(err)
	}
	return Indexer{Key: domain.ObjectKey(key), Impl: impl.(plugin.Indexer)}
}

type testEnv struct{ h plugin.HTTPDoer }

func testEnvOf(h plugin.HTTPDoer) plugin.Env { return testEnv{h} }
func (e testEnv) HTTP() plugin.HTTPDoer      { return e.h }
func (testEnv) Now() time.Time               { return time.Now() }

// bufferingProxy forwards a request and sends nothing back until the whole
// upstream response has arrived, like a reverse proxy that buffers.
func bufferingProxy(t *testing.T, upstream string) *httptest.Server {
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, upstream+r.URL.Path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
	}))
	t.Cleanup(p.Close)
	return p
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// An indexer whose next rate-limit slot is far away used to hold the whole
// interactive search: the search slept for the slot with no deadline, the
// indexers after it were never asked and the stream never ended. Every
// indexer must now end within the search budget, the far slot shows as
// queued with its time, and the cause is logged at info.
func TestInteractiveSearchEndsWhenAnIndexerWaitsForARateLimitSlot(t *testing.T) {
	client := httpx.New(httpx.Options{MaxRetries: -1, Learning: httpx.Learning{Enabled: true}})
	far, near, a, b := newFakeTorznab(t, "FAR"), newFakeTorznab(t, "NEAR"), newFakeTorznab(t, "A"), newFakeTorznab(t, "B")
	// one request an hour: the caps request takes the slot, the search waits an hour
	client.Declare(domain.IntegrationRef{Type: "indexer", Key: "far"}, time.Hour, 1)
	// about one request a second: the search queues for a moment, then runs
	client.Declare(domain.IntegrationRef{Type: "indexer", Key: "near"}, time.Minute, 60)
	ixs := []Indexer{torznabIndexer(t, client, "far", far), torznabIndexer(t, client, "near", near),
		torznabIndexer(t, client, "a", a), torznabIndexer(t, client, "b", b)}

	e := newEnv(t)
	var logs syncBuf
	e.svc.d.Log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	e.svc.d.Indexers = func() []Indexer { return ixs }
	e.svc.d.SearchBudget = 4 * time.Second
	proxy := bufferingProxy(t, testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) }).URL)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", proxy.URL+"/api/v1/movies/1/releases", nil)
	started := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the search never ended: %v", err)
	}
	defer resp.Body.Close()
	if took := time.Since(started); took > e.svc.d.SearchBudget+2*time.Second {
		t.Fatalf("took %v, past the search budget", took)
	}

	final, queuedLive := map[string]SourceProgress{}, map[string]bool{}
	var summary map[string]any
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var line struct {
			Source  *SourceProgress `json:"source"`
			Summary map[string]any  `json:"summary"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if line.Source != nil {
			if line.Source.State == SourceQueued && !line.Source.Final {
				queuedLive[string(line.Source.Source)] = true
			}
			final[string(line.Source.Source)] = *line.Source
		}
		if line.Summary != nil {
			summary = line.Summary
		}
	}
	if summary == nil {
		t.Fatal("no summary line")
	}
	if summary["failed"] != 0.0 || summary["queued"] != 1.0 {
		t.Errorf("a queued indexer is counted as queued, not failed: %v", summary)
	}
	for _, k := range []string{"near", "a", "b"} {
		if final[k].State != SourceOK || final[k].Count != 1 || !final[k].Final {
			t.Errorf("%s: %+v", k, final[k])
		}
	}
	if !queuedLive["near"] || final["near"].Until != nil {
		t.Errorf("near: a short wait shows as queued, then answered: %v %+v", queuedLive, final["near"])
	}
	if f := final["far"]; f.State != SourceQueued || !f.Final || f.Until == nil || f.Until.Before(started.Add(30*time.Minute)) {
		t.Errorf("far: %+v", f)
	}
	if far.got() != 0 || near.got() != 1 || a.got() != 1 || b.got() != 1 {
		t.Errorf("searches far %d near %d a %d b %d", far.got(), near.got(), a.got(), b.got())
	}
	if l := logs.String(); !strings.Contains(l, "level=INFO") || !strings.Contains(l, "indexer=far") || !strings.Contains(l, "rate-limit slot") {
		t.Errorf("cause not logged at info:\n%s", l)
	}
}

// An indexer that never answers ends as timed out at the budget, and the
// others are not held up by it.
func TestInteractiveSearchTimesOutAnIndexerThatNeverAnswers(t *testing.T) {
	e := newEnv(t)
	e.svc.d.SearchBudget = 300 * time.Millisecond
	e.ix.rels = []domain.Release{rel(good, 4e9, 10)}
	stuck := stuckIndexer{fakeIndexer: &fakeIndexer{}, release: make(chan struct{})}
	t.Cleanup(func() { close(stuck.release) })
	e.svc.d.Indexers = func() []Indexer {
		return []Indexer{{Key: "stuck", Impl: stuck}, {Key: "ix", Impl: e.ix}}
	}
	var out progressRows
	sum, err := e.svc.Interactive(ctx, 1, &out)
	if err != nil || sum.Failed != 0 || sum.TimedOut != 1 || sum.Releases != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	if got := out.last("stuck"); got.State != SourceTimeout || !strings.Contains(got.Message, "no answer within") {
		t.Fatalf("stuck: %+v", got)
	}
	if got := out.last("ix"); got.State != SourceOK || got.Count != 1 {
		t.Fatalf("ix: %+v", got)
	}
}

// stuckIndexer never answers and ignores its context, like a broken plugin.
type stuckIndexer struct {
	*fakeIndexer
	release chan struct{}
}

func (s stuckIndexer) Search(context.Context, domain.SearchRequest) ([]domain.Release, error) {
	<-s.release
	return nil, nil
}

type progressRows struct {
	rows
	sources []SourceProgress
	errMsgs map[string]string
}

func (p *progressRows) Error(src string, err error) error {
	if p.errMsgs == nil {
		p.errMsgs = map[string]string{}
	}
	p.errMsgs[src] = err.Error()
	return p.rows.Error(src, err)
}

func (p *progressRows) Source(v any) error {
	p.sources = append(p.sources, v.(SourceProgress))
	return nil
}

func (p *progressRows) last(key string) SourceProgress {
	var out SourceProgress
	for _, s := range p.sources {
		if string(s.Source) == key {
			out = s
		}
	}
	return out
}

// Indexers still waiting for their turn when the whole search runs out of
// time end as timed out too, and a caller that gives up ends nothing as a timeout.
func TestGatherEndsEveryIndexerAtTheSearchDeadline(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	var ixs []Indexer
	for i := range gatherLimit + 2 {
		ixs = append(ixs, Indexer{Key: domain.ObjectKey(fmt.Sprintf("ix%d", i)), Impl: stuckIndexer{fakeIndexer: &fakeIndexer{}, release: release}})
	}
	g := Gatherer{Budget: time.Minute, Deadline: 200 * time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	var out progressRows
	started := time.Now()
	sum := g.Gather(context.Background(), ixs, domain.SearchRequest{}, &out, func(Indexer, []domain.Release) { t.Error("no answers") })
	if took := time.Since(started); took > 2*time.Second || sum.TimedOut != len(ixs) || sum.Failed != 0 || sum.Indexers != len(ixs) {
		t.Fatalf("took %v, %+v", took, sum)
	}
	for _, ix := range ixs {
		if got := out.last(string(ix.Key)); got.State != SourceTimeout || !got.Final {
			t.Fatalf("%s: %+v", ix.Key, got)
		}
	}

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	out = progressRows{}
	g.Gather(gone, ixs[:1], domain.SearchRequest{}, &out, func(Indexer, []domain.Release) {})
	if got := out.last("ix0"); got.State != SourceFailed {
		t.Fatalf("a caller giving up is not the indexer's timeout: %+v", got)
	}
}

// Each way an indexer can end has its own final state and error line: a
// failure keeps its cause, a timeout names the budget, a used-up query limit
// is skipped.
func TestGatherFinalStatesAndErrorLines(t *testing.T) {
	e := newEnv(t)
	e.svc.d.SearchBudget = 200 * time.Millisecond
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	broken := &fakeIndexer{err: errors.New("indexer down")}
	e.svc.d.Indexers = func() []Indexer {
		return []Indexer{{Key: "broken", Impl: broken}, {Key: "stuck", Impl: stuckIndexer{fakeIndexer: &fakeIndexer{}, release: release}},
			{Key: "limited", Impl: &fakeIndexer{}, Limit: Limit{Queries: 1, Per: time.Hour}}}
	}
	_, _ = e.svc.Interactive(ctx, 1, &progressRows{}) // uses the limited indexer's one query
	var out progressRows
	sum, _ := e.svc.Interactive(ctx, 1, &out)
	if sum.Failed != 1 || sum.TimedOut != 1 || sum.Skipped != 1 || sum.Queued != 0 {
		t.Fatalf("%+v", sum)
	}
	if f := DoneFields(sum); f["failed"] != 1 || f["timedOut"] != 1 || f["skipped"] != 1 || f["queued"] != 0 {
		t.Errorf("closing summary %v", f)
	}
	want := map[string]string{"broken": SourceFailed, "stuck": SourceTimeout, "limited": SourceSkipped}
	for k, state := range want {
		if got := out.last(k); got.State != state || !got.Final {
			t.Errorf("%s: %+v", k, got)
		}
	}
	if out.errMsgs["broken"] != "indexer down" || out.errMsgs["stuck"] != "no answer within 200ms" ||
		!strings.Contains(out.errMsgs["limited"], "query limit reached") {
		t.Errorf("error lines %v", out.errMsgs)
	}
}

// Zero bounds take the defaults; any other bound is kept as given.
func TestGatherKeepsTheBoundsItIsGiven(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	stuck := []Indexer{{Key: "stuck", Impl: stuckIndexer{fakeIndexer: &fakeIndexer{}, release: release}}}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for name, g := range map[string]Gatherer{
		"budget":   {Budget: time.Nanosecond, Log: quiet},
		"deadline": {Budget: time.Hour, Deadline: time.Nanosecond, Log: quiet},
	} {
		started := time.Now()
		var out progressRows
		g.Gather(context.Background(), stuck, domain.SearchRequest{}, &out, func(Indexer, []domain.Release) {})
		if took := time.Since(started); took > 2*time.Second || out.last("stuck").State != SourceTimeout {
			t.Errorf("%s: took %v, %+v", name, took, out.last("stuck"))
		}
	}
}

// A plugin left behind at the budget does not leave a goroutine waiting to
// hand over its late answer.
func TestGatherLeavesNothingBehindWhenALateAnswerArrives(t *testing.T) {
	release := make(chan struct{})
	g := Gatherer{Budget: 50 * time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	g.Gather(context.Background(), []Indexer{{Key: "late", Impl: stuckIndexer{fakeIndexer: &fakeIndexer{}, release: release}}},
		domain.SearchRequest{}, NopEmitter, func(Indexer, []domain.Release) {})
	close(release)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		buf := make([]byte, 1<<20)
		if !strings.Contains(string(buf[:runtime.Stack(buf, true)]), "automation.Gatherer.search") {
			return
		}
	}
	t.Fatal("a search goroutine is still waiting after its answer arrived")
}

func TestIdleTimeBeforeTheStorageReturnedDoesNotCount(t *testing.T) {
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	d := store.StoredDownload{Download: domain.Download{State: domain.StateStalled, Protocol: domain.ProtoTorrent, Size: 1, AddedAt: now.Add(-100 * time.Hour)}}
	if _, dead := StallVerdict(d, now, StallLimits{From: now.Add(-47 * time.Hour)}); dead {
		t.Fatal("idle for 47 hours only")
	}
	if f, dead := StallVerdict(d, now, StallLimits{From: now.Add(-48 * time.Hour)}); !dead || !f.Since.Equal(now.Add(-48*time.Hour)) {
		t.Fatalf("%+v %v", f, dead)
	}
}
