// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type pagerIndexer struct {
	plugin.Indexer
	err error
}

func (p pagerIndexer) SearchAll(context.Context, domain.SearchRequest) ([]domain.Release, bool, error) {
	return []domain.Release{{ID: "r"}}, true, p.err
}

func TestReportedKeepsPaging(t *testing.T) {
	ref := domain.IntegrationRef{Type: "indexer", Key: "p"}
	reg := health.New(nil, nil, nil)
	r := reporting{Indexer: everything{}, ref: ref, health: reg}
	if _, ok := reported(everything{}, r).(plugin.Pager); ok {
		t.Error("an indexer that cannot page gained paging")
	}
	paged, ok := reported(pagerIndexer{Indexer: everything{}, err: plugin.Errorf(plugin.ClassParse, "garbled")}, reporting{Indexer: everything{}, ref: ref, health: reg}).(plugin.Pager)
	if !ok {
		t.Fatal("paging lost")
	}
	rels, complete, err := paged.SearchAll(context.Background(), domain.SearchRequest{})
	if len(rels) != 1 || !complete || err == nil {
		t.Errorf("%v %v %v", rels, complete, err)
	}
	if h, ok := reg.Get(ref); !ok || h.ConsecutiveFailures == 0 {
		t.Errorf("the failure was not reported: %+v", h)
	}
}

func TestNiceWiring(t *testing.T) {
	cfg := &config.Config{NiceIndexing: config.NiceIndexing{Enabled: true, QuietFor: time.Second, WaitAtMost: time.Minute,
		KeepResults: time.Hour, RefreshSwarmAfter: 2 * time.Hour, MaxResults: 7, SeriesResults: 50}}
	a := &App{d: Deps{Store: testkit.Store(t), Config: func() *config.Config { return cfg }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	want := nice.Settings{Enabled: true, QuietFor: time.Second, WaitAtMost: time.Minute, KeepResults: time.Hour, MaxResults: 7,
		SeriesResults: 50, RefreshSwarmAfter: 2 * time.Hour}
	if got := a.niceSettings(); got != want {
		t.Fatalf("settings %+v", got)
	}
	public := a.cached(instances.Running{Key: "kn", PluginID: "knaben"}, everything{})
	other := a.cached(instances.Running{Key: "tz", PluginID: "torznab"}, pagerIndexer{Indexer: everything{}})
	if public.Swarm == nil || other.Swarm != nil || public.Key != "kn" || public.Vouches() || !other.Vouches() {
		t.Errorf("public %+v other %+v", public, other)
	}
	if _, err := other.Search(context.Background(), domain.SearchRequest{Kind: domain.KindTV}); err != nil {
		t.Fatal(err)
	}
	if !other.Answers(context.Background(), domain.SearchRequest{Kind: domain.KindTV}) {
		t.Error("the answer was not kept in the database")
	}
}
