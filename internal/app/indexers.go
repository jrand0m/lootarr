// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/indexers"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/declarative"
)

// newIndexerAdmin builds the indexer settings service over the store and the
// definition catalogue, and loads the owner definitions and UI instances.
func (a *App) newIndexerAdmin(ctx context.Context) error {
	d, st := a.d, a.d.Store
	plain, _ := d.HTTP.(plugin.HTTPDoer)
	a.IndexerAdmin = indexers.New(indexers.Deps{
		Repo: st.Indexers(), Catalog: declarative.Default, Plugins: d.Plugins,
		UserDir: filepath.Join(st.Dir(), declarative.UserDir), Config: d.Config,
		Running: func() []instances.Running { return a.Instances.All(plugin.KindIndexer) },
		HTTP:    d.HTTP, Plain: plain, Health: d.Health, Queries: st.Searches(), KV: st.Settings(),
		Apply: func() { a.applyInstances(a.d.Config()) }, Log: d.Log,
		BasePath: func() string { return a.d.Config().Server.BasePath },
	})
	return a.IndexerAdmin.Load(ctx)
}

// applyInstances runs the config's instances plus the integrations and
// indexers added in the UI, then hands each definition's request spacing to
// the shared client.
func (a *App) applyInstances(cfg *config.Config) {
	if a.Integrations != nil {
		cfg = a.Integrations.Merged(cfg)
	}
	if a.IndexerAdmin != nil {
		cfg = a.IndexerAdmin.Merged(cfg)
	}
	a.Instances.Apply(cfg)
	if limiter, ok := a.d.HTTP.(rateShaper); ok {
		shapeServices(limiter, a.Instances.All)
	}
}

// shapeServices hands every running instance's limits to the shared client:
// indexers' spacing and caps, the limits other services document, and chat
// bots, which answer a person, kept out of learning.
func shapeServices(limiter rateShaper, all func(plugin.Kind) []instances.Running) {
	for _, r := range all(plugin.KindIndexer) {
		shapeIndexer(limiter, r)
	}
	for _, k := range []plugin.Kind{plugin.KindMetadata, plugin.KindSource, plugin.KindNotifier} {
		for _, r := range all(k) {
			declare(limiter, r)
		}
	}
	for _, r := range all(plugin.KindChatbot) {
		limiter.Unpaced(r.Ref())
	}
}

// rateShaper is the shared client's limit and learning controls.
type rateShaper interface {
	SetLimits(string, httpx.Limits)
	SetProbe(domain.IntegrationRef, httpx.ProbeMode)
	Cap(domain.IntegrationRef, time.Duration, float64)
	Declare(domain.IntegrationRef, time.Duration, float64)
	Unpaced(domain.IntegrationRef)
}

// shapeIndexer hands an indexer's limits to the shared client: a scraped
// site's request spacing caps its host and its limit is never checked (login
// and anti-bot pages punish harder); an API indexer is checked gently; the
// owner's query limit caps whatever is learned.
func shapeIndexer(limiter rateShaper, r instances.Running) {
	ref := r.Ref()
	limiter.SetProbe(ref, httpx.ProbeGentle)
	if p, ok := r.Impl.(interface {
		MinInterval() (string, time.Duration)
	}); ok {
		limiter.SetProbe(ref, httpx.ProbeOff)
		if host, every := p.MinInterval(); every > 0 {
			limiter.SetLimits(host, httpx.Limits{Rate: float64(time.Second) / float64(every), Burst: 1})
		}
	}
	if n := r.Settings.Int("queryLimit", 0); n > 0 {
		per := 24 * time.Hour
		if first(r.Settings.Strings("queryLimitPer")) == "hour" {
			per = time.Hour
		}
		limiter.Cap(ref, per, float64(n))
	}
	declare(limiter, r)
}

// declare passes on a limit the plugin knows its service documents.
func declare(limiter rateShaper, r instances.Running) {
	if p, ok := r.Impl.(interface {
		DeclaredLimit() (time.Duration, int)
	}); ok {
		if per, n := p.DeclaredLimit(); per > 0 && n > 0 {
			limiter.Declare(r.Ref(), per, float64(n))
		}
	}
}

// reporting records failures the shared client cannot see (a results page
// that could not be parsed, an expired session) in the indexer's health.
type reporting struct {
	plugin.Indexer
	ref      domain.IntegrationRef
	health   *health.Registry
	throttle func(domain.IntegrationRef, time.Duration) // tells the shared client the indexer said "slow down"
}

func (r reporting) Search(ctx context.Context, req domain.SearchRequest) ([]domain.Release, error) {
	rels, err := r.Indexer.Search(ctx, req)
	r.note(err)
	return rels, err
}

func (r reporting) Feed(ctx context.Context, kind domain.MediaKind, cursor string) ([]domain.Release, string, error) {
	rels, next, err := r.Indexer.Feed(ctx, kind, cursor)
	r.note(err)
	return rels, next, err
}

func (r reporting) note(err error) {
	indexers.ReportUnseen(r.health, r.ref, err)
	if plugin.ClassOf(err) == plugin.ClassRateLimited && !plugin.KeptBack(err) && r.throttle != nil {
		r.throttle(r.ref, 0)
	}
}
