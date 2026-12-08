// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/declarative"
	"github.com/jrand0m/lootarr/internal/scrape"
)

// niceSettings are the live nice-indexing settings.
func (a *App) niceSettings() nice.Settings {
	c := a.d.Config().NiceIndexing
	return nice.Settings{Enabled: c.Enabled, QuietFor: c.QuietFor, WaitAtMost: c.WaitAtMost, KeepResults: c.KeepResults,
		MaxResults: c.MaxResults, SeriesResults: c.SeriesResults, RefreshSwarmAfter: c.RefreshSwarmAfter}
}

// cached wraps a running indexer so its answers are kept and reused. The
// indexer's own health-reporting wrapper sits inside, so only real queries
// report. Torrents are scraped for fresh seeder counts only for indexers
// whose definition declares itself public.
func (a *App) cached(n instances.Running, inner plugin.Indexer) nice.Indexer {
	ix := nice.Indexer{Indexer: inner, Key: n.Key, Store: a.d.Store.SearchResults(), Settings: a.niceSettings, Now: time.Now, Log: a.d.Log}
	if d, ok := declarative.Default.Definition(n.PluginID); ok && declaredPublic(d) {
		ix.Swarm = nice.SwarmRefresh(&scrape.Scraper{}, d.MagnetTrackers)
	}
	return ix
}

// pagingReporting is the health-reporting wrapper of an indexer that can
// page and vouch for complete answers.
type pagingReporting struct {
	reporting
	pager plugin.Pager
}

func (r pagingReporting) SearchAll(ctx context.Context, req domain.SearchRequest) ([]domain.Release, bool, error) {
	rels, complete, err := r.pager.SearchAll(ctx, req)
	r.note(err)
	return rels, complete, err
}

// reported wraps an indexer in health reporting, keeping its paging.
func reported(impl plugin.Indexer, r reporting) plugin.Indexer {
	if p, ok := impl.(plugin.Pager); ok {
		return pagingReporting{reporting: r, pager: p}
	}
	return r
}
