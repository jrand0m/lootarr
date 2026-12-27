// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package keeper looks after the torrents in the download clients: it
// archives every torrent a client lists (magnet, trackers, files and the
// .torrent bytes), and removes the torrents lootarr is done with, deleting a
// torrent's files only where the library holds its own copy. The rules are
// the pure functions of package lifecycle; the keeper does the I/O around
// them and keeps nothing between runs but a small health note per client.
package keeper

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wake"
)

// SyncJob is the scheduler job of the lifecycle sync.
const SyncJob = "torrents.sync"

// MinInterval is the shortest interval between two syncs.
const MinInterval = 5 * time.Minute

// Defaults of the file comparison.
const (
	DefaultBlockSize = 1 << 20 // bytes per sampled block
	DefaultBlocks    = 8       // sampled blocks per file
)

// Errors the API maps to statuses.
var (
	ErrNotFound     = errors.New("torrent not found")
	ErrConflict     = errors.New("the torrent is still in its client or being removed")
	ErrNoMagnet     = errors.New("no magnet link is stored for this torrent")
	ErrUnavailable  = errors.New("the download client cannot do this")
	ErrUnknownGroup = errors.New("unknown cleanup group")
	ErrOfferClosed  = errors.New("the offer is already answered")
)

// Archive is the torrent archive (store.Torrents implements it).
type Archive interface {
	Upsert(ctx context.Context, client string, seen []store.TorrentSeen, now time.Time) (map[string]int64, error)
	MarkGone(ctx context.Context, client string, listed []string, before time.Time) (int, error)
	Link(ctx context.Context, id, downloadID int64) error
	ByClient(ctx context.Context, client string) ([]store.TorrentRecord, error)
	Get(ctx context.Context, id int64) (store.TorrentRecord, bool, error)
	ByDownload(ctx context.Context, downloadID int64) (store.TorrentRecord, bool, error)
	ByHash(ctx context.Context, hash string) ([]store.TorrentRecord, error)
	MissingMetadata(ctx context.Context, client string, limit int) ([]store.TorrentRecord, error)
	PutMetadata(ctx context.Context, id int64, b []byte, private bool, now time.Time) error
	SetMetadataState(ctx context.Context, id int64, st store.MetadataState) error
	SetFiles(ctx context.Context, id int64, files []lifecycle.File) error
	SetVerdict(ctx context.Context, id int64, v lifecycle.Verdict, files []lifecycle.FileVerdict, at time.Time) error
	SetPlan(ctx context.Context, id int64, plan []byte) error
	Pending(ctx context.Context) ([]store.TorrentRecord, error)
	MarkRemoved(ctx context.Context, id int64, rm store.TorrentRemoval) error
	RecordRemoval(ctx context.Context, id int64, rm store.TorrentRemoval) error
	Page(ctx context.Context, f store.TorrentFilter, cursor string, limit int) ([]store.TorrentRecord, string, error)
	Metadata(ctx context.Context, id int64) ([]byte, bool, error)
	Forget(ctx context.Context, id int64) error
	PutOffer(ctx context.Context, o store.TorrentOffer) (int64, bool, error)
	Offers(ctx context.Context, state string) ([]store.TorrentOffer, error)
	Offer(ctx context.Context, id int64) (store.TorrentOffer, bool, error)
	CloseOffer(ctx context.Context, id int64, state string, at time.Time) error
}

// Library is the library lookups the identity check needs (store.Library
// implements it).
type Library interface {
	File(ctx context.Context, id int64) (domain.LibraryFile, bool, error)
	FilesBySize(ctx context.Context, size int64) ([]domain.LibraryFile, error)
	ImportsOfDownload(ctx context.Context, downloadID int64) ([]store.ImportRecord, error)
	ImportsOfDest(ctx context.Context, dest string) ([]store.ImportRecord, error)
}

// Downloads reads lootarr's downloads (store.Queue implements it).
type Downloads interface {
	Download(ctx context.Context, id int64) (store.StoredDownload, bool, error)
	Downloads(ctx context.Context, states ...domain.DownloadState) ([]store.StoredDownload, error)
	Grab(ctx context.Context, id int64) (domain.Grab, bool, error)
}

// Queue is the part of the queue the keeper drives (queue.Service
// implements it): the queue stays the only writer of downloads.
type Queue interface {
	RemoveAs(ctx context.Context, id int64, actor domain.Actor, reason, cause string, o queue.RemoveOptions) error
	RemoveUntracked(ctx context.Context, client domain.ObjectKey, clientID string, deleteFiles bool) error
	Grab(ctx context.Context, req queue.GrabRequest) (domain.Grab, error)
}

// Shelf answers whether the library already holds what a torrent carries:
// items are the grabbed download's linked items, or none for a torrent
// lootarr did not grab (the shelf then matches the title). files are the
// torrent's files relative to its save path.
type Shelf interface {
	Cover(ctx context.Context, kind domain.MediaKind, title string, files []lifecycle.File, items []domain.ItemRef) lifecycle.Coverage
}

// Refresher is a shelf that reads the library once per sync.
type Refresher interface {
	Refresh(ctx context.Context) error
}

// Jobs is the part of the scheduler the keeper needs.
type Jobs interface {
	RunNow(name string) error
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wire the keeper.
type Deps struct {
	Torrents  Archive
	Library   Library
	Downloads Downloads
	Queue     Queue
	// Clients are the usable download clients; nil = none.
	Clients func() []queue.Downloader
	// Config is the live lifecycle configuration; nil = the defaults.
	Config func() config.TorrentLifecycle
	// Roots are the library root folders; nil = none.
	Roots func() []string
	// Modes are the media-kind modes; nil = every kind active.
	Modes domain.Modes
	// Importable reports a file lootarr imports (video, audio, book); nil =
	// every file, so nothing counts as an extra.
	Importable func(rel string, size, largest int64) bool
	// Shelf answers for repeat downloads; nil = none is ever removed.
	Shelf Shelf
	// FS is the file system; nil = the local one.
	FS FS
	// Limiter paces file comparisons; nil = Config().CompareRate.
	Limiter Limiter
	// BlockSize and Blocks shape the sampled comparison pass.
	BlockSize int64
	Blocks    int
	// MissingGrace is how long a torrent the client stopped listing stays
	// in it; 0 = the queue's grace.
	MissingGrace time.Duration
	// Storage holds the rules and the removals back while the folders they
	// compare are away; nil = always there.
	Storage domain.Storage
	// Paused reports a torrent lootarr itself paused for its storage: it
	// looks stopped, and is not done seeding. nil = none.
	Paused func(client domain.ObjectKey, hash string) bool
	Jobs   Jobs
	Pub    Publisher
	Now    func() time.Time
	Log    *slog.Logger
}

// Service is the torrent keeper.
type Service struct {
	d      Deps
	mu     sync.Mutex // one sync at a time
	health healthBook
}

// New returns the keeper with defaults filled in.
func New(d Deps) *Service {
	fillCore(&d)
	fillEdges(&d)
	return &Service{d: d, health: healthBook{m: map[domain.ObjectKey]clientHealth{}}}
}

// waits is the reason nothing may be judged or removed for a torrent now:
// its own folder or a library it is compared with is away.
func (s *Service) waits(savePaths ...string) error {
	return s.d.Storage.Check("", append(savePaths, s.d.Roots()...)...)
}

// fillCore fills the clock, log, config and comparison defaults.
func fillCore(d *Deps) {
	d.Now = or(d.Now, time.Now)
	d.Log = or(d.Log, slog.Default())
	d.Config = or(d.Config, DefaultConfig)
	d.FS = or[FS](d.FS, OS{})
	cfg := d.Config
	d.Limiter = or[Limiter](d.Limiter, &Pacer{Rate: func() int64 { return cfg().CompareRate }, Now: d.Now, Sleep: wake.Sleep})
	d.BlockSize = or(d.BlockSize, DefaultBlockSize)
	d.Blocks = or(d.Blocks, DefaultBlocks)
	d.MissingGrace = or(d.MissingGrace, queue.MissingGrace)
}

// fillEdges fills the optional edges with harmless stand-ins.
func fillEdges(d *Deps) {
	d.Clients = or(d.Clients, func() []queue.Downloader { return nil })
	d.Roots = or(d.Roots, func() []string { return nil })
	d.Importable = or(d.Importable, func(string, int64, int64) bool { return true })
	d.Paused = or(d.Paused, func(domain.ObjectKey, string) bool { return false })
	d.Jobs = or[Jobs](d.Jobs, noJobs{})
	d.Pub = or[Publisher](d.Pub, noPub{})
}

// or returns v, or def when v is the zero value (a nil func or interface
// included).
func or[T any](v, def T) T {
	if reflect.ValueOf(&v).Elem().IsZero() {
		return def
	}
	return v
}

// DefaultConfig is the lifecycle configuration of a fresh install.
func DefaultConfig() config.TorrentLifecycle {
	return config.TorrentLifecycle{Interval: 15 * time.Minute, CompareRate: 64 << 20, CompareBudget: 32 << 30, ExportsPerRun: 100}
}

// Interval is the sync interval a configuration asks for, never below
// MinInterval.
func Interval(c config.TorrentLifecycle) time.Duration {
	return max(c.Interval, MinInterval)
}

type noJobs struct{}

func (noJobs) RunNow(string) error { return nil }

type noPub struct{}

func (noPub) Publish(ev domain.Event) (domain.Event, error) { return ev, nil }

// client returns a usable download client by key: false unless it has the
// lifecycle capabilities.
func (s *Service) client(key domain.ObjectKey) (queue.Downloader, bool) {
	for _, c := range s.d.Clients() {
		if c.Key == key {
			return c, archives(c)
		}
	}
	return queue.Downloader{}, false
}
