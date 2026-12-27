// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/scrape"
	"github.com/jrand0m/lootarr/internal/store"
)

// The queue rotation: lootarr orders the torrent client's queue so its
// download slots go to torrents that deliver.

func (a *App) newRotator() *rotator.Service {
	st := a.d.Store
	return rotator.New(rotator.Deps{
		Active: func(ctx context.Context) ([]store.StoredDownload, error) {
			return st.Queue().Downloads(ctx, domain.StateQueued, domain.StateDownloading, domain.StateStalled)
		},
		Downloader: a.downloaderOf, Store: st.Rotation(), Settings: a.rotationSettings, Modes: domain.Modes(a.mode),
		Scraper: &scrape.Scraper{}, Remove: a.giveUp, Fallback: a.peerFallback, Rescued: a.rescued, Pub: a.d.Bus,
		Storage: a.away, ReturnedAt: a.Storage.ReturnedAt, Log: a.d.Log})
}

// unmark drops a download's downplay mark when the user moves it in its
// client queue (the rotator is built after the queue).
func (a *App) unmark(ctx context.Context, id int64) { a.Rotator.Unmark(ctx, id) }

func (a *App) rotationSettings() rotator.Settings {
	r := a.d.Config().Rotation
	return rotator.Settings{Mode: r.Mode, Band: r.Band, ProbeShare: r.ProbeShare}
}

func (a *App) downloaderOf(key domain.ObjectKey) (plugin.Downloader, bool) {
	for _, d := range (plugins{a}).Downloaders() {
		if d.Key == key {
			return d.Impl, true
		}
	}
	return nil, false
}

// giveUp removes a dead download with its files; automation blocklists its
// release and searches again.
func (a *App) giveUp(ctx context.Context, id int64, reason string) error {
	return a.Queue.RemoveAs(ctx, id, domain.ActorAutomation, reason, automation.CauseDeadRelease,
		queue.RemoveOptions{DeleteFiles: true, Blocklist: true, Research: true})
}

// peerFallback is the running federation, or nil (never a typed nil).
func (a *App) peerFallback() rotator.Fallback { return orNil[rotator.Fallback](a.fed.current()) }

func (a *App) rotationJobs() []scheduler.Job {
	return []scheduler.Job{
		{Name: rotator.TickJob, Interval: rotator.TickInterval, Run: a.Rotator.Tick},
		{Name: rotator.ScrapeJob, Interval: rotator.ScrapeInterval, Run: a.Rotator.Scrape},
		{Name: rotator.DeadJob, Interval: rotator.DeadInterval, Run: func(ctx context.Context) error {
			_, err := a.Rules.Run(ctx, rotator.RuleDeadRelease)
			return err
		}},
	}
}
