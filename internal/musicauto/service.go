// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package musicauto is the music side of automation: the wanted index over
// albums, searches on add and on release, re-search after failures,
// interactive album search and manual grabs. It reuses the kind-neutral
// pieces of the automation package and the music module's adapter.
package musicauto

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/logx"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/nice"
)

// Music is the music module surface automation reads.
type Music interface {
	Artist(ctx context.Context, id int64) (domain.Artist, error)
	Album(ctx context.Context, id int64) (domain.Album, error)
	Albums(ctx context.Context, artistID int64) ([]domain.Album, error)
	Track(ctx context.Context, id int64) (domain.Track, error)
	AlbumFiles(ctx context.Context, albumID int64) ([]domain.LibraryFile, error)
	EachArtist(ctx context.Context, fn func(domain.Artist) error) error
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
	Music     Music
	Queue     automation.Queue
	Blocklist Blocklist
	Indexers  func() []automation.Indexer
	Pub       Publisher
	Payload   decide.PayloadPolicy
	Modes     domain.Modes            // nil = all active
	Storage   domain.Storage          // holds searches and feeds back while the storage is away; nil = always there
	Recent    automation.RecentStore  // nil = in memory
	Searches  automation.SearchStates // nil = search results are not kept, no backlog
	Nice      func() nice.Settings    // nil = monitoring starts no search
	Now       func() time.Time
	Log       *slog.Logger
}

// Service is the music automation module.
type Service struct {
	d       Deps
	index   *Index
	recent  automation.Recent
	mu      sync.Mutex // one automatic search at a time
	bundles *nice.Bundler[int64]
}

// New returns the service with an empty index (call Rebuild at start).
func New(d Deps) *Service {
	return automation.Defaulted(&d.Now, &d.Log, func() *Service { return newService(d) })
}

func newService(d Deps) *Service {
	return &Service{d: d, index: NewIndex(), recent: automation.NewRecent(d.Recent, d.Now), bundles: nice.NewBundler[int64](d.Nice, d.Now)}
}

// Index exposes the wanted index (read-only use).
func (s *Service) Index() *Index { return s.index }

func (s *Service) warn(msg string, err error, args ...any) { logx.WarnIf(s.d.Log, msg, err, args...) }

func (s *Service) publish(t domain.EventType, actor string, items []domain.EventItem, data any) {
	_, _ = s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Kind: domain.KindMusic, Items: items, Data: data})
}

// searchable refuses automatic searches for a disabled kind, and while its
// storage is away; shadow searches run. Reading what the indexers have by
// hand goes on: only the grab waits.
func (s *Service) searchable() error {
	return domain.MaySearch(domain.KindMusic, s.d.Modes, s.d.Storage)
}

// readable refuses reading releases for a disabled kind.
func (s *Service) readable() error { return s.d.Modes.Usable(domain.KindMusic) }

// ops is the shared search core wired to the music side.
func (s *Service) ops() automation.KindOps[scope] {
	return automation.KindOps[scope]{Kind: domain.KindMusic, Modes: s.d.Modes, Storage: s.d.Storage, Log: s.d.Log, Now: s.d.Now, Indexers: s.d.Indexers, Recent: s.recent, Lock: &s.mu, Item: "album", Warn: s.warn, Scope: s.scopeOf, Decide: s.decideOne, Grab: s.grab, Run: s.run, Request: s.request, Blocklist: s.d.Blocklist, Queue: s.d.Queue, Payload: s.d.Payload, SearchWanted: s.searchWanted, Publish: s.publish}
}

// WantedReason is the pure rule: the artist and the album are monitored, the
// album is out, and some of its tracks lack a file or its files are below
// the profile's cutoff.
func WantedReason(ar domain.Artist, al domain.Album, files []domain.LibraryFile, now time.Time) automation.Reason {
	if !ar.Monitored || !al.Monitored || !music.IsReleased(al, now) {
		return automation.ReasonNotWanted
	}
	if len(files) == 0 || len(files) < al.TrackCount {
		return automation.ReasonMissing
	}
	p := music.ProfileOrDefault(ar.ProfileKey)
	if cur := music.Current(p, files); cur != nil && automation.BelowCutoff(p, *cur) {
		return automation.ReasonCutoffUnmet
	}
	return automation.ReasonNotWanted
}

// Entry is one wanted album.
type Entry struct {
	Album   domain.Album           `json:"album"`
	Artist  music.ArtistRef        `json:"artist"`
	Reason  automation.Reason      `json:"reason"`
	Files   int                    `json:"files"`
	Cur     *decide.CurrentFile    `json:"current,omitempty"`
	Search  *domain.SearchState    `json:"search,omitempty"` // set by the wanted lists, never stored
	Upgrade *automation.UpgradeGap `json:"upgrade,omitempty"`
}

// Index is the in-memory wanted index of albums, grouped by artist.
type Index struct {
	*automation.Grouped[Entry]
}

// NewIndex returns an empty index.
func NewIndex() *Index {
	return &Index{automation.NewGrouped(func(e Entry) automation.Slot {
		return automation.Slot{Group: e.Album.ArtistID, ID: e.Album.ID, Reason: e.Reason}
	})}
}

// PutArtist replaces an artist's wanted albums.
func (x *Index) PutArtist(artistID int64, wanted []Entry) { x.PutGroup(artistID, wanted) }

// PutAlbum files one album (dropping it when not wanted).
func (x *Index) PutAlbum(e Entry) { x.Put(e) }

// RemoveArtist drops an artist's albums.
func (x *Index) RemoveArtist(id int64) { x.RemoveGroup(id) }

// OfArtist lists an artist's wanted album ids, ascending.
func (x *Index) OfArtist(id int64) []int64 { return x.Of(id) }

// entry derives one album's index entry.
func (s *Service) entry(ctx context.Context, ar domain.Artist, al domain.Album) Entry {
	files, err := s.d.Music.AlbumFiles(ctx, al.ID)
	s.warn("album files", err, "album", al.ID)
	p := music.ProfileOrDefault(ar.ProfileKey)
	r, cur := WantedReason(ar, al, files, s.d.Now()), music.Current(p, files)
	return Entry{Album: al, Artist: music.RefOf(ar), Reason: r, Files: len(files), Cur: cur, Upgrade: automation.GapOf(p, cur, r)}
}

// Rebuild fills the index from every artist (start-up).
func (s *Service) Rebuild(ctx context.Context) error {
	return s.d.Music.EachArtist(ctx, func(ar domain.Artist) error { return s.loadArtist(ctx, ar) })
}

func (s *Service) loadArtist(ctx context.Context, ar domain.Artist) error {
	albums, err := s.d.Music.Albums(ctx, ar.ID)
	if err != nil {
		return err
	}
	entries := make([]Entry, len(albums))
	for i, al := range albums {
		entries[i] = s.entry(ctx, ar, al)
	}
	s.index.PutArtist(ar.ID, entries)
	return nil
}

// refreshArtist re-derives an artist's albums (or drops them when gone).
func (s *Service) refreshArtist(ctx context.Context, id int64) {
	ar, err := s.d.Music.Artist(ctx, id)
	if err != nil {
		s.index.RemoveArtist(id)
		return
	}
	s.warn("index artist", s.loadArtist(ctx, ar), "artist", id)
}

// refreshAlbum re-derives one album's entry.
func (s *Service) refreshAlbum(ctx context.Context, id int64) {
	al, err := s.d.Music.Album(ctx, id)
	if err != nil {
		return // gone with its artist; the artist event drops it
	}
	if ar, err := s.d.Music.Artist(ctx, al.ArtistID); err == nil {
		s.index.PutAlbum(s.entry(ctx, ar, al))
	}
}
