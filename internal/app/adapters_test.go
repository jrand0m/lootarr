// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// askedIndexer counts the searches that reach it and fails when told to.
type askedIndexer struct {
	everything
	mu   *sync.Mutex
	n    *int
	fail *error
}

func (x askedIndexer) Search(context.Context, domain.SearchRequest) ([]domain.Release, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	*x.n++
	return []domain.Release{{ID: "r", Title: "Example.Movie.2021.1080p.WEB-DL.x264-GRP"}}, *x.fail
}

// askedEnv is an app with two indexers that count the searches reaching
// them, under nice indexing.
type askedEnv struct {
	a     *App
	st    *store.Store
	reg   *health.Registry
	jobs  *scheduler.Scheduler
	mu    sync.Mutex
	asked int
	fail  error
}

func newAskedEnv(t *testing.T) *askedEnv {
	t.Helper()
	e := &askedEnv{st: testkit.Store(t), jobs: scheduler.New(scheduler.Options{})}
	bus := events.New()
	t.Cleanup(bus.Close)
	e.reg = health.New(bus, nil, nil)
	plugins := registry()
	plugins.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: "asked", Kind: plugin.KindIndexer, APIVersion: plugin.APIVersion},
		New: func(plugin.Instance) (any, error) { return askedIndexer{mu: &e.mu, n: &e.asked, fail: &e.fail}, nil }})
	cfg := testConfig(t.TempDir())
	cfg.NiceIndexing = config.NiceIndexing{Enabled: true, KeepResults: time.Hour, MaxResults: 100, SeriesResults: 100}
	cfg.Instances["indexers"] = map[domain.ObjectKey]config.Instance{
		"one": {Section: "indexers", Key: "one", Type: "asked", Enabled: true, Settings: plugin.Settings{"queryLimit": 5}},
		"two": {Section: "indexers", Key: "two", Type: "asked", Enabled: true},
	}
	a, err := New(context.Background(), Deps{Config: func() *config.Config { return cfg }, Store: e.st, Bus: bus, Health: e.reg, Jobs: e.jobs,
		HTTP: httpFor{}, Plugins: plugins, UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	e.a = a
	return e
}

func TestIndexersWithAndWithoutStoredAnswers(t *testing.T) {
	ctx := context.Background()
	e := newAskedEnv(t)
	a, st, reg := e.a, e.st, e.reg
	asked, fail := &e.asked, &e.fail
	req := domain.SearchRequest{Mode: domain.SearchText, Text: "example", Kind: domain.KindMovie}
	byKey := func(cached bool) map[domain.ObjectKey]plugin.Indexer {
		out := map[domain.ObjectKey]plugin.Indexer{}
		for _, ix := range a.indexersWith(cached) {
			out[ix.Key] = ix.Impl
			if ix.Key == "one" && ix.Limit.Queries != 5 {
				t.Errorf("the query limit is kept: %+v", ix.Limit)
			}
		}
		return out
	}
	searchOn := func(key domain.ObjectKey, cached bool) {
		t.Helper()
		if _, err := byKey(cached)[key].Search(ctx, req); err != nil && *fail == nil {
			t.Fatal(err)
		}
	}
	search := func(cached bool) { t.Helper(); searchOn("one", cached) }
	search(true)
	search(true)
	if *asked != 1 {
		t.Fatalf("a repeated search is answered from the stored answer: asked %d", *asked)
	}
	stored := func() int {
		var n int
		if err := st.R().QueryRowContext(ctx, "SELECT count(*) FROM search_results").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := stored()
	req.Text = "another"
	search(false)
	search(false)
	if *asked != 3 || stored() != before {
		t.Fatalf("searches without stored answers ask every time and keep nothing: asked %d stored %d → %d", *asked, before, stored())
	}
	*fail = plugin.Errorf(plugin.ClassParse, "garbled page")
	for key, cached := range map[domain.ObjectKey]bool{"one": false, "two": true} {
		req.Text = "failing " + string(key)
		searchOn(key, cached)
		if h, ok := reg.Get(instances.RefOf(plugin.KindIndexer, key)); !ok || h.ConsecutiveFailures == 0 {
			t.Fatalf("cached %v: the failure reaches health: %+v", cached, h)
		}
	}
	*fail = nil
	reg.Report(instances.RefOf(plugin.KindIndexer, "one"), health.Observation{Class: string(plugin.ClassAuth), Message: "bad key"})
	for _, cached := range []bool{false, true} {
		if got := byKey(cached); got["one"] != nil || got["two"] == nil {
			t.Fatalf("cached %v: an indexer health blocks is left out: %v", cached, got)
		}
	}
}
