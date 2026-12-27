// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
)

// The torrent keeper: every torrent in the download clients is archived
// with its magnet, and the torrents lootarr is done with leave the clients.

func (a *App) newKeeper() *keeper.Service {
	st := a.d.Store
	return keeper.New(keeper.Deps{Torrents: st.Torrents(), Library: st.Library(), Downloads: st.Queue(), Queue: a.Queue,
		Clients: (plugins{a}).Downloaders, Config: a.lifecycleConfig, Roots: a.rootPaths, Modes: domain.Modes(a.mode),
		Importable: importableMedia, Shelf: newCoverage(st), MissingGrace: queue.MissingGrace, Jobs: a.d.Jobs, Pub: a.d.Bus, Storage: a.away, Paused: a.Storage.IsPaused, Log: a.d.Log})
}

func (a *App) lifecycleConfig() config.TorrentLifecycle { return a.d.Config().TorrentLifecycle }

func (a *App) keeperJobs() []scheduler.Job {
	return []scheduler.Job{{Name: keeper.SyncJob, Interval: keeper.Interval(a.lifecycleConfig()), Heavy: true, Run: a.Keeper.Sync}}
}

// keeperOnConfig moves the sync to a changed interval.
func (a *App) keeperOnConfig(cfg *config.Config) {
	want := keeper.Interval(cfg.TorrentLifecycle)
	for _, j := range a.d.Jobs.List() {
		if j.Name == keeper.SyncJob && j.Interval != want {
			a.warn("set the torrent sync interval", a.d.Jobs.SetInterval(keeper.SyncJob, want))
		}
	}
}

// disposer hands the queue's removals with files to the keeper (built after
// the queue).
type disposer struct{ a *App }

func (d disposer) Prepare(ctx context.Context, dl store.StoredDownload, by domain.Actor) (bool, bool, error) {
	return d.a.Keeper.Prepare(ctx, dl, by)
}

func (d disposer) Finish(ctx context.Context, dl store.StoredDownload) (int, int, error) {
	return d.a.Keeper.Finish(ctx, dl)
}

// torrentOf names a download's torrent record for its detail.
func (a *App) torrentOf(ctx context.Context, downloadID int64) (queue.TorrentRef, bool) {
	rec, err := a.Keeper.TorrentOfDownload(ctx, downloadID)
	if err != nil {
		return queue.TorrentRef{}, false
	}
	ref := queue.TorrentRef{ID: rec.ID, MagnetAvailable: rec.Magnet != "", Private: rec.Private}
	if rec.Removal != nil {
		ref.Removal = rec.Removal
	}
	return ref, true
}

// lifecycleOf describes a client's torrent lifecycle for its view.
func (a *App) lifecycleOf(ctx context.Context, client domain.ObjectKey) any {
	return a.Keeper.Lifecycle(ctx, client)
}

// bookExts are e-book files; a PDF is left out: albums carry PDF booklets.
var bookExts = map[string]bool{".epub": true, ".mobi": true, ".azw": true, ".azw3": true}

// importableMedia reports the files lootarr imports: videos (not samples),
// audio and books. Everything else is an extra that goes with its torrent.
func importableMedia(rel string, size, largest int64) bool {
	return importer.Classify(rel, size, largest, decide.PayloadPolicy{}) == importer.ClassVideo || music.IsAudio(rel) ||
		bookExts[strings.ToLower(filepath.Ext(rel))]
}
