// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rootfolders"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/storage"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tvauto"
)

// The storage watch's wiring: it watches the root folders, the folders the
// download clients save to and the peer staging folder, and what waited for
// them goes on when they are back.

const (
	// firstLook is how long the start waits for the storage to answer.
	firstLook = 5 * time.Second
	// setupEvery is how often a client is asked where it saves.
	setupEvery = 10 * time.Minute
	// setupLimit bounds that question.
	setupLimit = 10 * time.Second
	// sampleFiles is how many files of a folder are looked for.
	sampleFiles = 5
)

func (a *App) newStorage(ctx context.Context) error {
	w, err := storage.New(ctx, storage.Deps{Repo: a.d.Store.Storage(), Health: a.d.Health, Pub: a.d.Bus, Needs: a.neededFolders,
		Samples: a.folderSamples, Clients: a.storageClients, Own: a.ownDownloads, Active: domain.Modes(a.mode).Active,
		Returned: a.storageReturned, Calls: a.d.Options.DiskCalls, Read: a.d.Options.ReadFolder, Now: a.d.Options.StorageNow, Log: a.d.Log})
	a.Storage = w
	return err
}

// away is the storage watch as the modules ask it.
func (a *App) away(kind domain.MediaKind, paths ...string) error {
	return a.Storage.Away(kind, paths...)
}

func (a *App) storageJobs() []scheduler.Job {
	return []scheduler.Job{{Name: storage.Job, Interval: storage.CheckEvery, Run: a.Storage.Check}}
}

// neededFolders lists what must be there for lootarr to work; nothing while
// waiting for storage is off.
func (a *App) neededFolders(ctx context.Context) []storage.Need {
	cfg := a.d.Config()
	if !cfg.Import.WaitForStorage {
		return nil
	}
	var out []storage.Need
	for _, r := range cfg.RootFolders {
		if a.mode(r.Kind) != domain.ModeDisabled {
			out = append(out, storage.Need{Path: r.Path, Kind: r.Kind})
		}
	}
	if cfg.Federation.Enabled {
		out = append(out, storage.Need{Path: cfg.Federation.Transfers.StagingDir})
	}
	live, err := a.d.Store.Queue().Downloads(ctx, liveStates...)
	a.warn("list downloads for the storage watch", err)
	for _, n := range instances.Of[plugin.Downloader](a.Instances, plugin.KindDownloader) {
		out = append(out, a.saves.needs(ctx, n, live)...)
	}
	return out
}

// liveStates are the downloads whose files a client or lootarr still needs.
var liveStates = []domain.DownloadState{domain.StateQueued, domain.StateDownloading, domain.StateStalled,
	domain.StateCompleted, domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked}

// saveFolders remembers where the clients save, so that they are not asked
// at every check.
type saveFolders struct {
	mu    sync.Mutex
	ask   bool // the start is over: clients may be asked
	known map[domain.ObjectKey]savedTo
}

type savedTo struct {
	paths []string
	at    time.Time
}

// open lets the watch ask the clients from now on, each of them anew.
func (s *saveFolders) open() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ask, s.known = true, map[domain.ObjectKey]savedTo{}
}

// needs lists the folders a client saves to: as it says itself, else those
// of its downloads.
func (s *saveFolders) needs(ctx context.Context, n instances.Named[plugin.Downloader], live []store.StoredDownload) []storage.Need {
	sr, ok := plugin.As[plugin.SetupReader](n.Impl)
	if !ok {
		return needsOf(n.Key, savePathsOf(n.Key, live))
	}
	cur, due := s.of(n.Key)
	if due {
		limited, cancel := context.WithTimeout(ctx, setupLimit)
		defer cancel()
		if cs, err := sr.Setup(limited); err == nil {
			cur = savedTo{paths: cs.SavePaths, at: time.Now()}
			s.keep(n.Key, cur)
		}
	}
	if cur.at.IsZero() {
		return []storage.Need{{Client: n.Key, Unread: true}}
	}
	return needsOf(n.Key, cur.paths)
}

// of is where a client was last known to save, and whether to ask it now.
func (s *saveFolders) of(client domain.ObjectKey) (cur savedTo, due bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur = s.known[client]
	return cur, s.ask && time.Since(cur.at) >= setupEvery
}

func (s *saveFolders) keep(client domain.ObjectKey, cur savedTo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known[client] = cur
}

func needsOf(client domain.ObjectKey, paths []string) []storage.Need {
	out := make([]storage.Need, 0, len(paths))
	for _, p := range paths {
		out = append(out, storage.Need{Path: p, Client: client})
	}
	return out
}

func savePathsOf(client domain.ObjectKey, live []store.StoredDownload) []string {
	var out []string
	for _, d := range live {
		if d.Downloader == client && d.SavePath != "" && !slices.Contains(out, d.SavePath) {
			out = append(out, d.SavePath)
		}
	}
	return out
}

// folderSamples names files that show a folder is the right one: a library's
// files on record must be there, downloads merely may be.
func (a *App) folderSamples(ctx context.Context, n storage.Need) ([]string, bool) {
	if n.Kind != "" {
		files, err := a.d.Store.Library().SampleFiles(ctx, n.Path, sampleFiles)
		a.warn("list library files for the storage watch", err)
		return files, true
	}
	paths, err := a.downloadPaths(ctx)
	a.warn("list downloads for the storage watch", err)
	inside := slices.DeleteFunc(paths, func(p string) bool { return !storage.Within(n.Path, p) })
	return inside[:min(len(inside), sampleFiles)], false
}

func (a *App) storageClients() []storage.Client {
	named := instances.Of[plugin.Downloader](a.Instances, plugin.KindDownloader)
	out := make([]storage.Client, len(named))
	for i, n := range named {
		out[i] = storage.Client{Key: n.Key, Impl: n.Impl}
	}
	return out
}

// ownDownloads maps the downloads lootarr sent; ones held for another reason
// are left out.
func (a *App) ownDownloads(ctx context.Context) (map[domain.ObjectKey]map[string]storage.Own, error) {
	list, err := a.d.Store.Queue().Downloads(ctx, append(slices.Clone(liveStates), domain.StateImported, domain.StateFailed)...)
	out := map[domain.ObjectKey]map[string]storage.Own{}
	for _, d := range list {
		if d.OnHold() || d.DownloadID == "" {
			continue
		}
		if out[d.Downloader] == nil {
			out[d.Downloader] = map[string]storage.Own{}
		}
		out[d.Downloader][strings.ToLower(d.DownloadID)] = storage.Own{Kind: d.Kind, Unfinished: slices.Contains(unfinished, d.State)}
	}
	return out, err
}

var unfinished = []domain.DownloadState{domain.StateQueued, domain.StateDownloading, domain.StateStalled}

// storageReturned goes on with what waited for the storage.
func (a *App) storageReturned(ctx context.Context) {
	list, err := a.d.Store.Queue().Downloads(ctx, domain.StateCompleted, domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked)
	a.warn("list waiting imports", err)
	for _, d := range list {
		if d.State != domain.StateImportBlocked || d.StatusReason == importer.ReasonStorage {
			a.Importer.Enqueue(ctx, d.ID)
		}
	}
	a.Queue.Wake()
	var errs []error
	for _, job := range []string{rootfolders.CheckJob, automation.RSSJob, tvauto.RSSJob, automation.BacklogJob, keeper.SyncJob} {
		errs = append(errs, a.d.Jobs.RunNow(job))
	}
	a.warn("run the jobs that waited for storage", errors.Join(errs...))
}

// recheckStorage looks at the folders now, asking the clients anew.
func (a *App) recheckStorage() {
	a.saves.open()
	a.warn("check the storage", a.d.Jobs.RunNow(storage.Job))
}
