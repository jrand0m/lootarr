// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// fakeIndexer answers every search with the releases whose titles it holds
// for the request's season (all of them for season 0), counting queries.
type fakeIndexer struct {
	plugin.Indexer
	mu      sync.Mutex
	titles  []string
	fail    error
	queries []domain.SearchRequest
}

func (f *fakeIndexer) Search(_ context.Context, req domain.SearchRequest) ([]domain.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, req)
	if f.fail != nil {
		return nil, f.fail
	}
	var out []domain.Release
	for _, t := range f.titles {
		out = append(out, domain.Release{ID: t, Title: t, Protocol: domain.ProtoTorrent, Seeders: 1})
	}
	if req.Season > 0 {
		out = Narrow(out, req.Season, req.Episodes)
	}
	return out, nil
}

func (f *fakeIndexer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queries)
}

// pagingIndexer vouches its answers are complete.
type pagingIndexer struct {
	*fakeIndexer
	complete bool
}

func (p pagingIndexer) SearchAll(ctx context.Context, req domain.SearchRequest) ([]domain.Release, bool, error) {
	rels, err := p.Search(ctx, req)
	return rels, p.complete && err == nil, err
}

var showTitles = []string{"The.Show.S01E01.720p-G", "The.Show.S01.1080p-G", "The.Show.S02E01.720p-G", "The.Show.S02E02.720p-G"}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newCaching(inner plugin.Indexer, set Settings) (Indexer, *clock, *Memory) {
	c := &clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	m := &Memory{}
	return Indexer{Indexer: inner, Key: "ix", Store: m, Settings: func() Settings { return set }, Now: c.now}, c, m
}

func search(t *testing.T, ctx context.Context, ix Indexer, req domain.SearchRequest) []string {
	t.Helper()
	rels, err := ix.Search(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return titlesOf(rels)
}

func TestStoredAnswerIsUsedUntilItExpires(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, c, _ := newCaching(f, Defaults())
	first := search(t, context.Background(), ix, tvReq(2))
	ctx, rep := WithReport(context.Background())
	var noticed time.Time
	ctx = WithNotice(ctx, func(at time.Time) { noticed = at })
	c.t = c.t.Add(23 * time.Hour)
	again := search(t, ctx, ix, tvReq(2))
	if f.count() != 1 || !slices.Equal(first, again) || len(again) != 2 {
		t.Fatalf("repeat asked the indexer: %d queries, %v vs %v", f.count(), first, again)
	}
	if want := c.t.Add(-23 * time.Hour); !noticed.Equal(want) {
		t.Errorf("notice %v, want %v", noticed, want)
	}
	if got := rep.Counts(); got != (Counts{Searches: 1, Stored: 1}) {
		t.Errorf("counts %+v", got)
	}
	c.t = c.t.Add(time.Hour + time.Second)
	search(t, context.Background(), ix, tvReq(2))
	if f.count() != 2 {
		t.Errorf("expired answer used: %d queries", f.count())
	}
}

func TestFreshAsksAgainAndReplaces(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	search(t, context.Background(), ix, tvReq(2))
	f.titles = append(f.titles, "The.Show.S02E03.720p-G")
	ctx, rep := WithReport(WithFresh(context.Background(), true))
	if got := search(t, ctx, ix, tvReq(2)); len(got) != 3 || f.count() != 2 {
		t.Fatalf("fresh: %v after %d queries", got, f.count())
	}
	if rep.Counts() != (Counts{Searches: 1, Sent: 1}) {
		t.Errorf("counts %+v", rep.Counts())
	}
	if got := search(t, context.Background(), ix, tvReq(2)); len(got) != 3 || f.count() != 2 {
		t.Errorf("fresh answer not stored: %v", got)
	}
	if WithFresh(context.Background(), false) != context.Background() {
		t.Error("not fresh leaves the context alone")
	}
}

func TestFailuresAreNotStored(t *testing.T) {
	f := &fakeIndexer{fail: errors.New("down")}
	ix, _, m := newCaching(f, Defaults())
	if _, err := ix.Search(context.Background(), tvReq(2)); err == nil {
		t.Fatal("error swallowed")
	}
	if _, ok, _ := m.Exact(context.Background(), "ix", Key(tvReq(2)), time.Time{}); ok {
		t.Error("failure stored")
	}
}

func TestDisabledPassesThrough(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	set := Defaults()
	set.Enabled = false
	ix, _, m := newCaching(f, set)
	ctx, rep := WithReport(context.Background())
	search(t, ctx, ix, tvReq(2))
	search(t, ctx, ix, tvReq(2))
	if f.count() != 2 || rep.Counts() != (Counts{}) || ix.Answers(ctx, tvReq(2)) {
		t.Errorf("disabled: %d queries %+v", f.count(), rep.Counts())
	}
	if _, ok, _ := m.Exact(ctx, "ix", Key(tvReq(2)), time.Time{}); ok {
		t.Error("disabled stored an answer")
	}
}

func seriesReq() domain.SearchRequest {
	r := tvReq(0)
	r.Limit = 300
	return r
}

func TestCompleteSeriesAnswerCoversSeasonsAndEpisodes(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(pagingIndexer{f, true}, Defaults())
	ctx, rep := WithReport(context.Background())
	if got := search(t, ctx, ix, seriesReq()); len(got) != 4 {
		t.Fatalf("series answer %v", got)
	}
	season := search(t, ctx, ix, tvReq(2))
	episode := search(t, ctx, ix, tvReq(1, 1))
	if f.count() != 1 {
		t.Fatalf("covered requests asked the indexer: %d queries", f.count())
	}
	if !slices.Equal(season, []string{"The.Show.S02E01.720p-G", "The.Show.S02E02.720p-G"}) || !slices.Equal(episode, []string{"The.Show.S01E01.720p-G"}) {
		t.Errorf("narrowed answers %v %v", season, episode)
	}
	if rep.Counts() != (Counts{Searches: 2, Sent: 1, Stored: 2}) {
		t.Errorf("counts %+v", rep.Counts())
	}
	other := tvReq(2)
	other.IDs = map[string]string{"tvdb": "999"}
	search(t, ctx, ix, other)
	if f.count() != 2 {
		t.Error("another series was answered from this one")
	}
}

func TestCompleteSeasonAnswerCoversItsEpisodes(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(pagingIndexer{f, true}, Defaults())
	search(t, context.Background(), ix, tvReq(2))
	if got := search(t, context.Background(), ix, tvReq(2, 2)); f.count() != 1 || !slices.Equal(got, []string{"The.Show.S02E02.720p-G"}) {
		t.Errorf("episode from season answer: %v after %d queries", got, f.count())
	}
	search(t, context.Background(), ix, tvReq(1, 1))
	if f.count() != 2 {
		t.Error("season 2's answer stood in for season 1")
	}
}

func TestIncompleteAnswersNeverStandIn(t *testing.T) {
	for name, inner := range map[string]plugin.Indexer{
		"pager, not complete": pagingIndexer{&fakeIndexer{titles: showTitles}, false},
		"no pager":            &fakeIndexer{titles: showTitles},
	} {
		ix, _, _ := newCaching(inner, Defaults())
		search(t, context.Background(), ix, seriesReq())
		search(t, context.Background(), ix, tvReq(2))
		search(t, context.Background(), ix, tvReq(2, 1))
		var n int
		switch x := inner.(type) {
		case pagingIndexer:
			n = x.count()
		case *fakeIndexer:
			n = x.count()
		}
		if n != 3 {
			t.Errorf("%s: %d queries, want 3", name, n)
		}
	}
}

func TestAnswers(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	if ix.Answers(context.Background(), tvReq(2)) {
		t.Error("nothing stored yet")
	}
	search(t, context.Background(), ix, tvReq(2))
	if !ix.Answers(context.Background(), tvReq(2)) || ix.Answers(WithFresh(context.Background(), true), tvReq(2)) {
		t.Error("answers")
	}
}

func TestOldAnswersGetFreshSeederCounts(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, c, m := newCaching(pagingIndexer{f, true}, Defaults())
	calls := 0
	ix.Swarm = func(_ context.Context, rels []domain.Release) ([]domain.Release, bool) {
		calls++
		out := slices.Clone(rels)
		for i := range out {
			out[i].Seeders = 50
		}
		return out, true
	}
	search(t, context.Background(), ix, seriesReq())
	c.t = c.t.Add(59 * time.Minute)
	rels, _ := ix.Search(context.Background(), tvReq(2))
	if calls != 0 || rels[0].Seeders != 1 {
		t.Fatalf("young answer refreshed: %d calls", calls)
	}
	c.t = c.t.Add(time.Minute)
	rels, _ = ix.Search(context.Background(), tvReq(2))
	if calls != 1 || len(rels) != 2 || rels[0].Seeders != 50 {
		t.Fatalf("old answer not refreshed: %d calls %+v", calls, rels)
	}
	e, _, _ := m.Exact(context.Background(), "ix", Key(seriesReq()), time.Time{})
	if e.Releases[0].Seeders != 50 || !e.SwarmAt.Equal(c.t) {
		t.Errorf("fresh counts not stored: %+v", e)
	}
	ix.Search(context.Background(), tvReq(2))
	if calls != 1 {
		t.Error("refreshed again right away")
	}
	ix.Swarm = func(_ context.Context, rels []domain.Release) ([]domain.Release, bool) { calls++; return rels, false }
	c.t = c.t.Add(2 * time.Hour)
	ix.Search(context.Background(), tvReq(2))
	if e2, _, _ := m.Exact(context.Background(), "ix", Key(seriesReq()), time.Time{}); !e2.SwarmAt.Equal(e.SwarmAt) {
		t.Error("an unchanged refresh rewrote the answer")
	}
}

type brokenStore struct{ Memory }

func (b *brokenStore) Exact(context.Context, domain.ObjectKey, string, time.Time) (Entry, bool, error) {
	return Entry{}, false, errors.New("disk gone")
}
func (b *brokenStore) Put(context.Context, Entry, time.Time, int) error {
	return errors.New("disk full")
}

func TestStoreFailuresOnlyCostAQuery(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	ix.Store = &brokenStore{}
	var logged bytes.Buffer
	ix.Log = slog.New(slog.NewTextHandler(&logged, nil))
	for range 2 {
		if got := search(t, context.Background(), ix, tvReq(2)); len(got) != 2 {
			t.Fatalf("answer %v", got)
		}
	}
	if f.count() != 2 || !strings.Contains(logged.String(), "disk gone") || !strings.Contains(logged.String(), "disk full") {
		t.Errorf("%d queries, log %q", f.count(), logged.String())
	}
}

func TestVouches(t *testing.T) {
	off := Defaults()
	off.Enabled = false
	for name, c := range map[string]struct {
		inner plugin.Indexer
		set   Settings
		want  bool
	}{
		"pager":    {pagingIndexer{&fakeIndexer{}, true}, Defaults(), true},
		"no pager": {&fakeIndexer{}, Defaults(), false},
		"disabled": {pagingIndexer{&fakeIndexer{}, true}, off, false},
	} {
		ix, _, _ := newCaching(c.inner, c.set)
		if ix.Vouches() != c.want {
			t.Errorf("%s: %v", name, !c.want)
		}
	}
}

func TestFromRequest(t *testing.T) {
	for url, want := range map[string]bool{"/x?fresh=1": true, "/x": false, "/x?fresh=0": false} {
		if got := Fresh(FromRequest(httptest.NewRequest("GET", url, nil))); got != want {
			t.Errorf("%s: fresh %v", url, got)
		}
	}
}

// Every kept answer stays usable, not only the last one stored.
func TestEveryAnswerIsKept(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	var logged bytes.Buffer
	ix.Log = slog.New(slog.NewTextHandler(&logged, nil))
	for range 2 {
		search(t, context.Background(), ix, tvReq(1))
		search(t, context.Background(), ix, tvReq(2))
	}
	if f.count() != 2 || logged.Len() != 0 {
		t.Errorf("%d queries, log %q", f.count(), logged.String())
	}
}

// An episode's answer never stands in for another episode of its season.
func TestEpisodeAnswersStandInForNothing(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(pagingIndexer{f, true}, Defaults())
	search(t, context.Background(), ix, tvReq(2, 1))
	search(t, context.Background(), ix, tvReq(2, 2))
	if f.count() != 2 {
		t.Errorf("%d queries", f.count())
	}
}

// A search that asks for a release cap is a series-level search: it would
// not run without kept answers, so it is not counted as one.
func TestCappedSearchesAreNotCounted(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	ctx, rep := WithReport(context.Background())
	r := tvReq(0)
	r.Limit = 1
	search(t, ctx, ix, r)
	if rep.Counts() != (Counts{Sent: 1}) {
		t.Errorf("counts %+v", rep.Counts())
	}
}

func TestStoreFailuresWithoutALogDoNotPanic(t *testing.T) {
	f := &fakeIndexer{titles: showTitles}
	ix, _, _ := newCaching(f, Defaults())
	ix.Store = &brokenStore{}
	if got := search(t, context.Background(), ix, tvReq(2)); len(got) != 2 {
		t.Errorf("answer %v", got)
	}
}
