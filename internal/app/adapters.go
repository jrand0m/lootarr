// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/notify"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/declarative"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/rootfolders"
	"github.com/jrand0m/lootarr/internal/store"
)

// usable drops instances whose health needs user action (no blind calls).
func usable[T any](a *App, kind plugin.Kind) []instances.Named[T] {
	var out []instances.Named[T]
	for _, n := range instances.Of[T](a.Instances, kind) {
		if !a.d.Health.Blocked(n.Ref()) {
			out = append(out, n)
		}
	}
	return out
}

// plugins adapts the instance manager to the queue's view.
type plugins struct{ a *App }

func (p plugins) Indexer(key domain.ObjectKey) (plugin.Indexer, bool) {
	n, ok := instances.Get[plugin.Indexer](p.a.Instances, plugin.KindIndexer, key)
	if !ok {
		n, ok = instances.Get[plugin.Indexer](p.a.Instances, plugin.KindSource, key)
	}
	return n.Impl, ok
}

func (p plugins) Downloaders() []queue.Downloader {
	var out []queue.Downloader
	for _, n := range append(usable[plugin.Downloader](p.a, plugin.KindDownloader), sources[plugin.Downloader](p.a)...) {
		out = append(out, queue.Downloader{Key: n.Key, Impl: n.Impl})
	}
	return append(out, p.peerDownloader()...)
}

// downloadClients lists every configured downloader with its health, usable
// or not, for the downloader overview.
func (a *App) downloadClients() []queue.ClientInfo {
	var out []queue.ClientInfo
	for _, n := range instances.Of[plugin.Downloader](a.Instances, plugin.KindDownloader) {
		c := queue.ClientInfo{Key: n.Key, Name: n.Name, Type: n.PluginID, Impl: n.Impl}
		if h, ok := a.d.Health.Get(n.Ref()); ok {
			c.Health = &h
		}
		out = append(out, c)
	}
	return out
}

func (a *App) testDownloader(ctx context.Context, key domain.ObjectKey) error {
	return a.Instances.Test(ctx, plugin.KindDownloader, key)
}

// indexers are the usable indexers for automation: their answers are kept
// and reused under nice indexing.
func (a *App) indexers() []automation.Indexer { return a.indexersWith(true) }

// indexersWith lists the usable indexers, each reporting its failures to
// health and carrying its query limit. With cached false every search asks
// the indexer and leaves the stored answers alone.
func (a *App) indexersWith(cached bool) []automation.Indexer {
	var out []automation.Indexer
	var throttle func(domain.IntegrationRef, time.Duration)
	if t, ok := a.d.HTTP.(interface {
		Throttled(domain.IntegrationRef, time.Duration)
	}); ok {
		throttle = t.Throttled
	}
	for _, n := range append(usable[plugin.Indexer](a, plugin.KindIndexer), sources[plugin.Indexer](a)...) {
		impl := reported(n.Impl, reporting{Indexer: n.Impl, ref: n.Ref(), health: a.d.Health, throttle: throttle})
		if cached {
			impl = a.cached(n.Running, impl)
		}
		out = append(out, automation.Indexer{Key: n.Key, Impl: impl,
			Limit: automation.ParseLimit(n.Settings.Int("queryLimit", 0), first(n.Settings.Strings("queryLimitPer")))})
	}
	return out
}

func (a *App) metadata() (plugin.MovieMetadata, bool) {
	list := usable[plugin.MovieMetadata](a, plugin.KindMetadata)
	if len(list) == 0 {
		return nil, false
	}
	return list[0].Impl, true
}

func (a *App) connections() []notify.Connection {
	var out []notify.Connection
	for _, n := range instances.Of[plugin.Notifier](a.Instances, plugin.KindNotifier) {
		tpl := n.Settings.Map("template")
		title, _ := tpl["title"].(string)
		body, _ := tpl["body"].(string)
		t, err := notify.ParseTemplate(title, body) // validated at config load
		if err != nil {
			a.d.Log.Warn("notification template", "connection", n.Key, "err", err)
		}
		out = append(out, notify.Connection{Key: n.Key, Impl: n.Impl, Toggles: n.Settings.Strings("on"), Template: t})
	}
	return out
}

func (a *App) mediaServers() []notify.MediaServer {
	var out []notify.MediaServer
	for _, n := range instances.Of[plugin.MediaServer](a.Instances, plugin.KindMediaServer) {
		out = append(out, notify.MediaServer{Key: n.Key, Impl: n.Impl})
	}
	return out
}

func (a *App) roots() []rootfolders.Configured {
	var out []rootfolders.Configured
	for _, r := range a.d.Config().RootFolders {
		out = append(out, rootfolders.Configured{Path: r.Path, Kind: r.Kind})
	}
	return out
}

func (a *App) movieRoots() []string {
	var out []string
	for _, r := range a.roots() {
		if r.Kind == domain.KindMovie {
			out = append(out, r.Path)
		}
	}
	return out
}

func first(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[0]
}

// folders hands item-folder moves to the importer (which owns library files).
type folders struct{ a *App }

func (f folders) Move(ctx context.Context, item domain.ItemRef, from, to string) (any, error) {
	plan, err := f.a.Importer.MoveItem(ctx, item, from, to)
	if errors.Is(err, importer.ErrMoveConflict) {
		err = movies.FieldError{Field: "rootFolder", Msg: err.Error()}
	}
	return plan, err
}

func (f folders) Plan(ctx context.Context, item domain.ItemRef, from, to string) (any, error) {
	plan, _, err := f.a.Importer.PlanMove(ctx, item, from, to)
	return plan, err
}

// itemTitles snapshots item titles for queue events.
func (a *App) itemTitles(ctx context.Context, refs []domain.ItemRef) []domain.EventItem {
	out := make([]domain.EventItem, len(refs))
	for i, r := range refs {
		out[i] = domain.EventItem{Ref: r}
		switch r.Kind {
		case domain.KindTV:
			out[i] = a.tvItem(ctx, r)
			continue
		case domain.KindMusic:
			out[i] = a.musicItem(ctx, r)
			continue
		}
		if m, err := a.Movies.Get(ctx, r.ID); err == nil && r.Kind == domain.KindMovie {
			out[i].Title = m.Title
		}
	}
	return out
}

// naming is a kind's folder and file naming from the live config.
func (a *App) naming(k domain.MediaKind) naming.Scheme { return a.d.Config().NamingFor(k) }

// namingOf binds naming to one kind.
func (a *App) namingOf(k domain.MediaKind) func() naming.Scheme {
	return func() naming.Scheme { return a.naming(k) }
}

// fedQueue is the queue as the federation reads it: downloads, the grabs
// that sent them, and removal on behalf of automation.
type fedQueue struct{ a *App }

func (q fedQueue) Get(ctx context.Context, id int64) (store.StoredDownload, error) {
	return q.a.Queue.Get(ctx, id)
}

func (q fedQueue) Grab(ctx context.Context, id int64) (domain.Grab, bool, error) {
	return q.a.d.Store.Queue().Grab(ctx, id)
}

func (q fedQueue) Remove(ctx context.Context, id int64, cause string, deleteFiles, blocklist bool) error {
	return q.a.Queue.RemoveAs(ctx, id, domain.ActorAutomation, "replaced by a copy from a peer", cause,
		queue.RemoveOptions{DeleteFiles: deleteFiles, Blocklist: blocklist})
}

// fedLibrary reads imported files: an album's tracks, else the item's files.
type fedLibrary struct{ a *App }

func (l fedLibrary) FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	if item.Kind == domain.KindMusic {
		return l.a.Music.AlbumFiles(ctx, item.ID)
	}
	return l.a.d.Store.Library().FilesOf(ctx, item)
}

func (l fedLibrary) File(ctx context.Context, id int64) (domain.LibraryFile, bool, error) {
	return l.a.d.Store.Library().File(ctx, id)
}

// fedIndexersOf names the running indexers from the definition catalogue.
func (a *App) fedIndexersOf() fedIndexers {
	return fedIndexers{running: func() []instances.Running { return a.Instances.All(plugin.KindIndexer) },
		definition: declarative.Default.Definition}
}

// peerDownloader is the federation's peer download client while some peer
// allows fetching from it.
func (p plugins) peerDownloader() []queue.Downloader {
	if svc := p.a.fed.current(); svc != nil {
		if dl, ok := svc.Downloader(); ok {
			return []queue.Downloader{{Key: federation.PeerDownloader, Impl: dl}}
		}
	}
	return nil
}

// afterPoll hands the queue's active downloads to the federation.
func (f *fedRuntime) afterPoll(ctx context.Context, active []store.StoredDownload) {
	if svc := f.current(); svc != nil {
		svc.AfterPoll(ctx, active)
	}
}

// kindRoots lists the configured root folders of a kind.
func (a *App) kindRoots(kind domain.MediaKind) []string {
	var out []string
	for _, r := range a.d.Config().RootFolders {
		if r.Kind == kind {
			out = append(out, r.Path)
		}
	}
	return out
}
