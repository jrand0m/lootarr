// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package bookauto is the book side of automation: the wanted index over
// book units (a work in one format), searches on add and on release,
// re-search after failures, interactive unit search and manual grabs. It
// reuses the kind-neutral pieces of the automation package and the books
// module's rules.
package bookauto

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/store"
)

// Library is the book data automation reads (store.Books).
type Library interface {
	Author(ctx context.Context, id int64) (domain.Author, bool, error)
	EachAuthor(ctx context.Context, fn func(domain.Author) error) error
	Works(ctx context.Context, authorID int64) ([]domain.Work, error)
	Work(ctx context.Context, id int64) (domain.Work, bool, error)
	AuthorUnits(ctx context.Context, authorID int64) ([]domain.BookUnit, error)
	Editions(ctx context.Context, workID int64) ([]domain.Edition, error)
	UnitView(ctx context.Context, id int64) (store.UnitView, bool, error)
}

// Files lists the library files of an item (store.Library).
type Files interface {
	FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error)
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
	Books     Library
	Files     Files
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

// Service is the book automation module.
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

func (s *Service) warn(msg string, err error, args ...any) { books.Warn(s.d.Log, msg, err, args...) }

func (s *Service) publish(t domain.EventType, actor string, items []domain.EventItem, data any) {
	_, _ = s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Kind: domain.KindBook, Items: items, Data: data})
}

// searchable refuses automatic searches for a disabled kind, and while its
// storage is away; shadow searches run. Reading what the indexers have by
// hand goes on: only the grab waits.
func (s *Service) searchable() error {
	return domain.MaySearch(domain.KindBook, s.d.Modes, s.d.Storage)
}

// readable refuses reading releases for a disabled kind.
func (s *Service) readable() error { return s.d.Modes.Usable(domain.KindBook) }

// ops is the shared search core wired to the book side.
func (s *Service) ops() automation.KindOps[scope] {
	return automation.KindOps[scope]{Kind: domain.KindBook, Modes: s.d.Modes, Storage: s.d.Storage, Log: s.d.Log, Now: s.d.Now, Indexers: s.d.Indexers, Recent: s.recent, Lock: &s.mu, Item: "unit", Warn: s.warn, Scope: s.scopeOf, Decide: s.decideOne, Grab: s.grab, Run: s.run, Request: s.request, Blocklist: s.d.Blocklist, Queue: s.d.Queue, Payload: s.d.Payload, SearchWanted: s.searchWanted, Publish: s.publish}
}

// WantedReason is the pure rule: the author and the unit are monitored, the
// format is wanted, the work is out, and the unit has no file or its file is
// below the format profile's cutoff.
func WantedReason(a domain.Author, w domain.Work, u domain.BookUnit, files []domain.LibraryFile, p decide.QualityProfile, now time.Time) automation.Reason {
	if !a.Monitored || !u.Monitored || !u.Wanted || !books.IsPublished(w, now) {
		return automation.ReasonNotWanted
	}
	if len(files) == 0 {
		return automation.ReasonMissing
	}
	if cur := music.Current(p, files); cur != nil && automation.BelowCutoff(p, *cur) {
		return automation.ReasonCutoffUnmet
	}
	return automation.ReasonNotWanted
}

// Index is the in-memory wanted index of book units: each author's wanted
// unit ids, ascending, and nothing else. Searches read the rest of a unit
// from the store, so a large library costs a few bytes per wanted unit.
type Index struct {
	mu      sync.RWMutex
	authors map[int64][]int64
}

// NewIndex returns an empty index.
func NewIndex() *Index { return &Index{authors: map[int64][]int64{}} }

// PutAuthor replaces an author's wanted units.
func (x *Index) PutAuthor(authorID int64, units []int64) {
	kept := slices.Clone(units)
	slices.Sort(kept)
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(kept) == 0 {
		delete(x.authors, authorID)
		return
	}
	x.authors[authorID] = kept
}

// OfAuthor lists an author's wanted unit ids, ascending.
func (x *Index) OfAuthor(id int64) []int64 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return slices.Clone(x.authors[id])
}

// Wanted reports whether a unit is wanted, and by which author. It looks
// through the authors: a lookup is followed by a search, so it is rare.
func (x *Index) Wanted(unitID int64) (authorID int64, ok bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	for author, units := range x.authors {
		if _, found := slices.BinarySearch(units, unitID); found {
			return author, true
		}
	}
	return 0, false
}

// Keep returns, in order, the ids still in the index.
func (x *Index) Keep(ids []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { _, ok := x.Wanted(id); return !ok })
}

// IDs lists the wanted ids, ascending.
func (x *Index) IDs() []int64 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	ids := slices.Concat(slices.Collect(maps.Values(x.authors))...)
	slices.Sort(ids)
	return ids
}

// files lists a unit's library files.
func (s *Service) files(ctx context.Context, u domain.BookUnit) []domain.LibraryFile {
	files, err := s.d.Files.FilesOf(ctx, u.Ref())
	s.warn("unit files", err, "unit", u.ID)
	return files
}

// wanted reports whether a unit belongs in the index.
func (s *Service) wanted(ctx context.Context, a domain.Author, w domain.Work, u domain.BookUnit) bool {
	return WantedReason(a, w, u, s.files(ctx, u), books.QualityProfile(a, u.Format), s.d.Now()) != automation.ReasonNotWanted
}

// Rebuild fills the index from every author (start-up).
func (s *Service) Rebuild(ctx context.Context) error {
	return s.d.Books.EachAuthor(ctx, func(a domain.Author) error { return s.loadAuthor(ctx, a) })
}

func (s *Service) loadAuthor(ctx context.Context, a domain.Author) error {
	works, err := s.d.Books.Works(ctx, a.ID)
	if err != nil {
		return err
	}
	units, err := s.d.Books.AuthorUnits(ctx, a.ID)
	if err != nil {
		return err
	}
	byID := make(map[int64]domain.Work, len(works))
	for _, w := range works {
		byID[w.ID] = w
	}
	ids := make([]int64, 0, len(units))
	for _, u := range units {
		if s.wanted(ctx, a, byID[u.WorkID], u) {
			ids = append(ids, u.ID)
		}
	}
	s.index.PutAuthor(a.ID, ids)
	return nil
}

// refreshAuthor re-derives an author's units (or drops them when gone).
func (s *Service) refreshAuthor(ctx context.Context, id int64) {
	a, ok, err := s.d.Books.Author(ctx, id)
	if err != nil || !ok {
		s.index.PutAuthor(id, nil)
		return
	}
	s.warn("index author", s.loadAuthor(ctx, a), "author", id)
}
