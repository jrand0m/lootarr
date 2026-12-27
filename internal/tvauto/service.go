// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/logx"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/tv"
)

// RSSJob is the TV RSS sync job name; RSSInterval its default cadence.
const (
	RSSJob      = "tvauto.rss"
	RSSInterval = 15 * time.Minute
)

// DefaultPackThreshold is the share of a fully aired season's monitored
// episodes that must be missing before a season pack is searched first.
const DefaultPackThreshold = 0.5

// TV is the tv module surface automation reads.
type TV interface {
	Series(ctx context.Context, id int64) (domain.Series, error)
	Episode(ctx context.Context, id int64) (domain.Episode, error)
	Episodes(ctx context.Context, seriesID int64) ([]domain.Episode, error)
	EachSeries(ctx context.Context, fn func(domain.Series) error) error
}

// Blocklist answers the blocklist lookup (store.Blocklist).
type Blocklist interface {
	Has(ctx context.Context, item domain.ItemRef, id domain.ReleaseIdentity) (bool, error)
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wires the service.
type Deps struct {
	TV            TV
	Files         automation.Files
	Queue         automation.Queue
	Blocklist     Blocklist
	Cursors       automation.Cursors
	Indexers      func() []automation.Indexer
	Pub           Publisher
	Payload       decide.PayloadPolicy
	Modes         domain.Modes            // nil = all active
	Storage       domain.Storage          // holds searches and feeds back while the storage is away; nil = always there
	Recent        automation.RecentStore  // nil = in memory
	PackThreshold float64                 // 0 = DefaultPackThreshold
	Searches      automation.SearchStates // nil = search results are not kept, no backlog
	Art           domain.ArtLink          // artwork addresses in API answers; nil = unchanged
	// Nice are the nice-indexing settings; nil = off (monitoring starts no
	// search, no series-level search).
	Nice func() nice.Settings
	Now  func() time.Time
	Log  *slog.Logger
}

// Service is the TV automation module.
type Service struct {
	d       Deps
	index   *Index
	recent  automation.Recent
	mu      sync.Mutex // one automatic search or RSS batch at a time
	bundles *nice.Bundler[int64]
}

// New returns the service with an empty index (call Rebuild at start).
func New(d Deps) *Service {
	if d.PackThreshold <= 0 {
		d.PackThreshold = DefaultPackThreshold
	}
	return automation.Defaulted(&d.Now, &d.Log, func() *Service { return newService(d) })
}

func newService(d Deps) *Service {
	return &Service{d: d, index: NewIndex(), recent: automation.NewRecent(d.Recent, d.Now), bundles: nice.NewBundler[int64](d.Nice, d.Now)}
}

// Index exposes the wanted index (read-only use).
func (s *Service) Index() *Index { return s.index }

func (s *Service) warn(msg string, err error, args ...any) { logx.WarnIf(s.d.Log, msg, err, args...) }

func (s *Service) publish(t domain.EventType, actor string, items []domain.EventItem, data any) {
	_, _ = s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Kind: domain.KindTV, Items: items, Data: data})
}

// current is an episode's library file as the decision engine sees it.
func (s *Service) current(ctx context.Context, e domain.Episode) *decide.CurrentFile {
	if e.FileID == 0 {
		return nil
	}
	f, ok, err := s.d.Files.File(ctx, e.FileID)
	if err != nil || !ok {
		return nil
	}
	c := decide.CurrentOf(f)
	return &c
}

func (s *Service) entry(ctx context.Context, ser domain.Series, e domain.Episode) Entry {
	cur, now := s.current(ctx, e), s.d.Now()
	r := WantedReason(ser, e, cur, now)
	p, _ := tv.ProfileByKey(ser.ProfileKey)
	return Entry{Episode: tv.EpisodeView{Episode: e, Status: tv.Status(e, now)}, Series: tv.RefOf(ser),
		Reason: r, Available: tv.IsAvailable(e, now), Current: cur, Upgrade: automation.GapOf(p, cur, r)}
}

// Rebuild fills the index from every series (start-up).
func (s *Service) Rebuild(ctx context.Context) error {
	return s.d.TV.EachSeries(ctx, func(ser domain.Series) error {
		return s.loadSeries(ctx, ser)
	})
}

func (s *Service) loadSeries(ctx context.Context, ser domain.Series) error {
	eps, err := s.d.TV.Episodes(ctx, ser.ID)
	if err != nil {
		return err
	}
	entries := make([]Entry, len(eps))
	for i, e := range eps {
		entries[i] = s.entry(ctx, ser, e)
	}
	s.index.PutSeries(ser, entries)
	return nil
}

// refreshSeries re-derives a series and its episodes (or drops it when gone).
func (s *Service) refreshSeries(ctx context.Context, id int64) {
	ser, err := s.d.TV.Series(ctx, id)
	if err != nil {
		s.index.RemoveSeries(id)
		return
	}
	s.warn("index series", s.loadSeries(ctx, ser), "series", id)
}

// refreshEpisode re-derives one episode's entry.
func (s *Service) refreshEpisode(ctx context.Context, id int64) {
	e, err := s.d.TV.Episode(ctx, id)
	if err != nil {
		return // gone with its series; the series event drops it
	}
	ser, err := s.d.TV.Series(ctx, e.SeriesID)
	if err == nil {
		s.index.PutEpisode(s.entry(ctx, ser, e))
	}
}

// searchable refuses automatic searches for a disabled kind, and while its
// storage is away; shadow searches run. Reading what the indexers have by
// hand goes on: only the grab waits.
func (s *Service) searchable() error { return domain.MaySearch(domain.KindTV, s.d.Modes, s.d.Storage) }

// readable refuses reading releases for a disabled kind.
func (s *Service) readable() error { return s.d.Modes.Usable(domain.KindTV) }

// ops is the shared search core wired to the TV side.
func (s *Service) ops() automation.KindOps[scope] {
	return automation.KindOps[scope]{Kind: domain.KindTV, Modes: s.d.Modes, Storage: s.d.Storage, Log: s.d.Log, Now: s.d.Now, Indexers: s.d.Indexers, Recent: s.recent, Lock: &s.mu, Item: "episode", Warn: s.warn, Scope: s.scopeOf, Decide: s.decideOne, Grab: s.grab}
}
