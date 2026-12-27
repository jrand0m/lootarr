// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package rotator runs the queue rotation against the download clients:
// every tick it reads each client's queue, updates the rotation records,
// plans with package rotation and moves lootarr's torrents to the top (or,
// after a failed trial, to the bottom) of the client queue. A slower job asks
// the torrents' trackers how big their swarms are, and the dead-release rule
// gives up on releases proven to have no seeders.
package rotator

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/scrape"
	"github.com/jrand0m/lootarr/internal/store"
)

// Modes of the rotation.
const (
	ModeOff    = "off"
	ModeDryRun = "dry-run"
	ModeLive   = "live"
)

// Job names and intervals.
const (
	TickJob        = "queue.rotate"
	TickInterval   = time.Minute
	ScrapeJob      = "queue.scrape"
	ScrapeInterval = 30 * time.Minute
	DeadJob        = "queue.deadrelease"
	DeadInterval   = time.Hour
)

// Settings are the configured rotation.
type Settings struct {
	Mode       string
	Band       int
	ProbeShare float64
}

// Store persists the rotation records (store.Rotation).
type Store interface {
	All(ctx context.Context) (map[int64]rotation.Record, error)
	Save(ctx context.Context, recs []rotation.Record) error
	Delete(ctx context.Context, ids []int64) error
}

// Scraper asks trackers for swarm counts (scrape.Scraper).
type Scraper interface {
	Counts(ctx context.Context, byTracker map[string][]string) map[string]scrape.Count
}

// Fallback is offered a dead download before it is given up (the federation
// peer fallback); Replacing reports a peer transfer already standing in.
type Fallback interface {
	automation.StallFallback
	Replacing(ctx context.Context, download int64) bool
}

// Publisher sends domain events (the event bus).
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wires the rotator.
type Deps struct {
	Active     func(ctx context.Context) ([]store.StoredDownload, error)
	Downloader func(key domain.ObjectKey) (plugin.Downloader, bool)
	Store      Store
	Settings   func() Settings
	Modes      domain.Modes
	Scraper    Scraper
	// Remove gives up a download: removed with its files, its release
	// blocklisted and its items searched again.
	Remove   func(ctx context.Context, id int64, reason string) error
	Fallback func() Fallback // nil or returning nil: no peer fallback
	Pub      Publisher       // nil: events are dropped
	// Rescued are the downloads a rescue looks after (nil: none): the
	// pinned lead every rotation and are never downplayed; pinned and kept
	// ones are never given up as dead.
	Rescued func() map[int64]Mark
	// Storage: downloads whose storage is away are neither moved nor judged,
	// and the time without it does not count against them.
	Storage    domain.Storage
	ReturnedAt domain.StorageReturn
	Now        func() time.Time
	Log        *slog.Logger
}

// Service is the rotator.
type Service struct {
	d         Deps
	mu        sync.Mutex // one tick or record update at a time
	announces sync.Map   // client id → []string, never persisted
}

// New fills defaults.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Fallback == nil {
		d.Fallback = func() Fallback { return nil }
	}
	if d.Pub == nil {
		d.Pub = dropEvents{}
	}
	return &Service{d: d}
}

// clientView is one client's listing matched to lootarr's downloads.
type clientView struct {
	dl    plugin.Downloader
	snaps map[string]plugin.Snapshot // by lower-case client id
	group []store.StoredDownload
}

// eligible are the active torrent downloads of active kinds that are not held.
func (s *Service) eligible(ctx context.Context) ([]store.StoredDownload, error) {
	all, err := s.d.Active(ctx)
	var out []store.StoredDownload
	for _, d := range all {
		if d.Protocol == domain.ProtoTorrent && !d.OnHold() && s.d.Modes.Of(d.Kind) == domain.ModeActive {
			out = append(out, d)
		}
	}
	return out, err
}

// present leaves out the downloads whose storage is away.
func (s *Service) present(list []store.StoredDownload) []store.StoredDownload {
	return slices.DeleteFunc(slices.Clone(list), func(d store.StoredDownload) bool {
		return s.d.Storage.Check(d.Kind, d.SavePath) != nil
	})
}

// views lists every client once for its downloads; clients without a queue
// (no snapshot has a queue position) or that fail to list are left out.
func (s *Service) views(ctx context.Context, list []store.StoredDownload) []clientView {
	groups := map[domain.ObjectKey][]store.StoredDownload{}
	for _, d := range list {
		groups[d.Downloader] = append(groups[d.Downloader], d)
	}
	var out []clientView
	for key, group := range groups {
		if v, ok := s.view(ctx, key, group); ok {
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) view(ctx context.Context, key domain.ObjectKey, group []store.StoredDownload) (clientView, bool) {
	v, why := s.probe(ctx, key, group)
	return v, why == ""
}

// Reasons a client is left out.
const (
	SkipUnreachable = "unreachable" // gone from the configuration, or listing failed
	SkipNoQueue     = "no queue"    // no download has a queue position
)

// probe lists one client for its downloads, or says why it is left out.
func (s *Service) probe(ctx context.Context, key domain.ObjectKey, group []store.StoredDownload) (clientView, string) {
	dl, ok := s.d.Downloader(key)
	if !ok {
		return clientView{}, SkipUnreachable
	}
	snaps, err := dl.List(ctx, categoriesOf(group))
	if err != nil {
		s.d.Log.Warn("rotation: list failed", "downloader", key, "err", err)
		return clientView{}, SkipUnreachable
	}
	v := clientView{dl: dl, snaps: map[string]plugin.Snapshot{}, group: group}
	queued := false
	for _, sn := range snaps {
		v.snaps[lower(sn.DownloadID)] = sn
		queued = queued || sn.QueuePos > 0
	}
	if !queued {
		return v, SkipNoQueue
	}
	return v, ""
}

func categoriesOf(list []store.StoredDownload) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range list {
		if !seen[d.Category] {
			seen[d.Category] = true
			out = append(out, d.Category)
		}
	}
	return out
}

func (v clientView) snapshot(d store.StoredDownload) (plugin.Snapshot, bool) {
	sn, ok := v.snaps[lower(d.DownloadID)]
	return sn, ok && !sn.Paused && sn.Error == ""
}

// staleIDs are the records of downloads no longer eligible.
func staleIDs(recs map[int64]rotation.Record, list []store.StoredDownload) []int64 {
	keep := map[int64]bool{}
	for _, d := range list {
		keep[d.ID] = true
	}
	var out []int64
	for id := range recs {
		if !keep[id] {
			out = append(out, id)
		}
	}
	return out
}

func recordOf(recs map[int64]rotation.Record, id int64) rotation.Record {
	if r, ok := recs[id]; ok {
		return r
	}
	return rotation.Record{DownloadID: id, Phase: rotation.Waiting}
}

func lower(s string) string { return strings.ToLower(s) }
