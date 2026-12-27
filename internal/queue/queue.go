// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package queue owns grab execution and the Download aggregate.
// It is the only writer of downloads: every state change goes through the
// one transition operation, guarded by domain.CheckTransition, and
// publishes download.* events. Polling is adaptive through the scheduler.
package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/logx"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Job names registered with the scheduler.
const (
	PollJob  = "queue.poll"
	SweepJob = "queue.sweep"
)

// Default polling cadence.
const (
	FastPoll      = 5 * time.Second
	SlowPoll      = 60 * time.Second
	SweepInterval = 6 * time.Hour
	// MissingGrace keeps a just-added download from counting as removed
	// externally before the client lists it.
	MissingGrace = 2 * time.Minute
)

// Repo is the queue persistence (store.Queue implements it).
type Repo interface {
	CreateGrab(ctx context.Context, g domain.Grab, d domain.Download) (domain.Grab, store.StoredDownload, error)
	Download(ctx context.Context, id int64) (store.StoredDownload, bool, error)
	Downloads(ctx context.Context, states ...domain.DownloadState) ([]store.StoredDownload, error)
	AssignHandles(ctx context.Context) (int, error)
	List(ctx context.Context, cursor int64, limit int) ([]store.StoredDownload, int64, error)
	ListFiltered(ctx context.Context, f store.QueueFilter, cursor int64, limit int) ([]store.StoredDownload, int64, error)
	AddTransition(ctx context.Context, downloadID int64, t store.Transition) error
	Transitions(ctx context.Context, downloadID int64) ([]store.Transition, error)
	Save(ctx context.Context, d store.StoredDownload) error
	PayloadChecked(ctx context.Context, id int64) (bool, error)
	SetPayloadChecked(ctx context.Context, id int64) error
	Grab(ctx context.Context, id int64) (domain.Grab, bool, error)
	QueuedQualities(ctx context.Context, item domain.ItemRef) ([]string, error)
	GrabbedBefore(ctx context.Context, item domain.ItemRef, id domain.ReleaseIdentity) (bool, error)
	Reassign(ctx context.Context, id int64, kind domain.MediaKind, category string, links []domain.DownloadLink) error
}

// Downloader is one running downloader instance.
type Downloader struct {
	Key  domain.ObjectKey
	Impl plugin.Downloader
}

// Plugins are the running indexers and downloaders.
type Plugins interface {
	Indexer(key domain.ObjectKey) (plugin.Indexer, bool)
	Downloaders() []Downloader // usable ones, in preference order
}

// Scheduler is the part of the job scheduler polling needs.
type Scheduler interface {
	SetInterval(name string, d time.Duration) error
	SetEnabled(name string, on bool) error
	RunNow(name string) error
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wires the service.
type Deps struct {
	Repo       Repo
	Plugins    Plugins
	Pub        Publisher
	Jobs       Scheduler
	UIClients  func() int // connected SSE clients ("UI connected")
	ItemTitles func(ctx context.Context, refs []domain.ItemRef) []domain.EventItem
	Payload    decide.PayloadPolicy
	Modes      domain.Modes // media-kind modes; nil = all active
	// Clients lists every configured downloader with its health, usable or
	// not; nil = the usable ones from Plugins.
	Clients func() []ClientInfo
	// TestClient self-tests one downloader and records its health; nil = the
	// plugin's own Test.
	TestClient func(ctx context.Context, key domain.ObjectKey) error
	// PayloadExists reports whether a download's payload is still on disk;
	// nil = look at the local file system.
	PayloadExists func(path string) bool
	// AfterPoll, when set, is called at the end of every poll with the
	// downloads still active; it is not called when the poll leaves polling
	// off (nothing active).
	AfterPoll func(ctx context.Context, active []store.StoredDownload)
	// Moved, when set, is told that the user moved a download in its
	// client queue (top, up, down or bottom).
	Moved func(ctx context.Context, id int64)
	// Held reports an item whose downloads keep failing: it gets no
	// automatic grab until a release is picked by hand; nil = none.
	Held func(ctx context.Context, item domain.ItemRef) bool
	// Labels names lootarr's downloads by the library's items for display;
	// nil = by their release names.
	Labels Labeler
	// Disposer decides what a removal with files may delete; nil = the
	// client deletes every file of the download.
	Disposer Disposer
	// TorrentOf names a download's torrent record for its detail; nil or
	// false = none shown.
	TorrentOf func(ctx context.Context, downloadID int64) (TorrentRef, bool)
	// Lifecycle describes a client's torrent lifecycle for its view; nil (or
	// a nil answer) = none shown.
	Lifecycle func(ctx context.Context, client domain.ObjectKey) any
	// Shelf finds the library items a download can be assigned to; nil =
	// none are suggested and picked items are not checked.
	Shelf Shelf
	// Storage holds back what needs folders that are away; nil = they are
	// always there.
	Storage  Storage
	FastPoll time.Duration
	SlowPoll time.Duration
	Now      func() time.Time
	Log      *slog.Logger
}

// Service is the queue module.
type Service struct {
	d  Deps
	mu sync.Mutex // the single writer of the Download aggregate

	pollMu   sync.Mutex
	interval time.Duration
	enabled  bool
	idleRuns int             // consecutive polls in which nothing moved
	cats     map[string]bool // downloader/category pairs ensured once
}

// New returns the service with defaults filled in.
func New(d Deps) *Service {
	if d.FastPoll <= 0 {
		d.FastPoll = FastPoll
	}
	if d.SlowPoll <= 0 {
		d.SlowPoll = SlowPoll
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.UIClients == nil {
		d.UIClients = func() int { return 0 }
	}
	if d.ItemTitles == nil {
		d.ItemTitles = refsOnly
	}
	if d.Storage == nil {
		d.Storage = alwaysThere{}
	}
	if d.PayloadExists == nil {
		d.PayloadExists = diskcall.Exists
	}
	return &Service{d: d, enabled: true, cats: map[string]bool{}}
}

func refsOnly(_ context.Context, refs []domain.ItemRef) []domain.EventItem {
	out := make([]domain.EventItem, len(refs))
	for i, r := range refs {
		out[i] = domain.EventItem{Ref: r}
	}
	return out
}

// Errors the API maps to statuses.
var (
	ErrNotFound     = errors.New("download not found")
	ErrNoDownloader = errors.New("no usable downloader for this protocol")
	ErrHeld         = errors.New("download is on hold: automation leaves it alone")
	ErrItemHeld     = errors.New("its downloads kept failing: automatic grabs stopped until a release is picked by hand")
)

// DefaultCategories is the downloader category per kind.
var DefaultCategories = map[domain.MediaKind]string{domain.KindMovie: "movies", domain.KindTV: "tv", domain.KindMusic: "music", domain.KindBook: "books"}

// CategoryFor asks the downloader for its configured category, else the default.
func CategoryFor(dl plugin.Downloader, kind domain.MediaKind) string {
	if c, ok := dl.(interface{ CategoryFor(domain.MediaKind) string }); ok && c.CategoryFor(kind) != "" {
		return c.CategoryFor(kind)
	}
	return DefaultCategories[kind]
}

func (s *Service) downloader(key domain.ObjectKey) (plugin.Downloader, bool) {
	for _, d := range s.d.Plugins.Downloaders() {
		if d.Key == key {
			return d.Impl, true
		}
	}
	return nil, false
}

// PayloadFiles lists a download's files, relative to its save path, as its
// download client reports them.
func (s *Service) PayloadFiles(ctx context.Context, d store.StoredDownload) ([]string, error) {
	dl, ok := s.downloader(d.Downloader)
	lister, lists := plugin.As[plugin.FileLister](dl)
	if !ok || !lists {
		return nil, ErrNoDownloader
	}
	entries, err := lister.Files(ctx, d.DownloadID)
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Path
	}
	return out, err
}

func (s *Service) pick(rel domain.Release) (Downloader, bool) {
	for _, d := range s.d.Plugins.Downloaders() {
		if handles(d.Impl, rel) {
			return d, true
		}
	}
	return Downloader{}, false
}

// handles reports whether a downloader takes a release: it speaks the
// release's protocol, and a downloader that owns releases (a direct
// source) takes only its own.
func handles(dl plugin.Downloader, rel domain.Release) bool {
	if o, ok := dl.(interface{ Owns(domain.Release) bool }); ok && !o.Owns(rel) {
		return false
	}
	for _, p := range dl.Protocols() {
		if p == rel.Protocol {
			return true
		}
	}
	return false
}

func (s *Service) publish(t domain.EventType, actor string, items []domain.EventItem, data any) {
	_, _ = s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Kind: domain.KindOf(items, domain.KindMovie), Items: items, Data: data})
}

func (s *Service) warn(msg string, err error, args ...any) { logx.WarnIf(s.d.Log, msg, err, args...) }

func lower(s string) string { return strings.ToLower(s) }

func refsOf(links []domain.DownloadLink) []domain.ItemRef {
	out := make([]domain.ItemRef, len(links))
	for i, l := range links {
		out[i] = l.Item
	}
	return out
}

func (s *Service) load(ctx context.Context, id int64) (store.StoredDownload, error) {
	d, ok, err := s.d.Repo.Download(ctx, id)
	if err == nil && !ok {
		err = fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	return d, err
}

// Get returns one download.
func (s *Service) Get(ctx context.Context, id int64) (store.StoredDownload, error) {
	return s.load(ctx, id)
}

// List pages the queue newest first.
func (s *Service) List(ctx context.Context, cursor int64, limit int) ([]store.StoredDownload, int64, error) {
	return s.d.Repo.List(ctx, cursor, limit)
}
