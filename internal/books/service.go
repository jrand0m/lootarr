// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package books is the book media kind: authors, their works, editions and
// the wanted units (a work in one format, ebook or audiobook). It is the
// only writer of the book tables; reads never need the metadata provider.
package books

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Deps wires the service.
type Deps struct {
	Repo        store.Books
	Files       store.Library
	Cache       store.Metadata
	Pub         Publisher
	Metadata    func() (plugin.BookMetadata, bool)                                        // first running book metadata plugin
	RefreshDays func() int                                                                // the provider's refresh cadence; nil = 30
	RootFolders func() []string                                                           // book root folders from config
	Naming      func() naming.Scheme                                                      // book naming; nil = built-in
	Modes       domain.Modes                                                              // media-kind modes; nil = all active
	Storage     domain.Storage                                                            // holds file deletions back while the library is away; nil = always there
	Art         domain.ArtLink                                                            // artwork addresses in answers; nil = unchanged
	Import      func(ctx context.Context, downloadID int64) (domain.ImportOutcome, error) // runs one import; nil = none
	Now         func() time.Time
	Log         *slog.Logger
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Jobs owned by the books module.
const (
	RefreshJob      = "books.refresh"
	RefreshInterval = time.Hour
	ReleaseJob      = "books.released"
	ReleaseInterval = time.Hour
	defaultRefresh  = 30
	refreshBatch    = 20  // authors refreshed per run
	maxEditions     = 200 // editions fetched for one work
	cacheSource     = "books"
)

// Service is the books module.
type Service struct {
	d   Deps
	mu  sync.Mutex
	ctx context.Context
	wg  sync.WaitGroup
}

// New returns the service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.RefreshDays == nil {
		d.RefreshDays = func() int { return defaultRefresh }
	}
	if d.Naming == nil {
		d.Naming = naming.DefaultBook
	}
	return &Service{d: d, ctx: context.Background()}
}

// Errors the API maps to statuses.
var (
	ErrNotFound   = errors.New("author, work, unit or edition not found")
	ErrNoMetadata = errors.New("no book metadata source is configured: add Open Library in Settings › Metadata")
)

// FieldError is a validation failure on one input field.
type FieldError = domain.FieldError

// ConflictError refuses a change the library's state does not allow.
type ConflictError struct{ Msg string }

func (e ConflictError) Error() string { return e.Msg }

// Start lets background fetches run until Stop.
func (s *Service) Start(ctx context.Context) { guard.Do(&s.mu, func() { s.ctx = ctx }) }

// Stop waits for background fetches.
func (s *Service) Stop() { s.wg.Wait() }

// background runs fn with the service context, tracked by Stop.
func (s *Service) background(fn func(ctx context.Context)) {
	s.mu.Lock()
	ctx := s.ctx
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		fn(ctx)
	}()
}

func (s *Service) logErr(msg string, err error, args ...any) { Warn(s.d.Log, msg, err, args...) }

// Warn logs a failed book step with its attributes; a nil error logs nothing.
func Warn(log *slog.Logger, msg string, err error, args ...any) {
	if err != nil {
		log.Warn("books: "+msg, append(args, "err", err)...)
	}
}

func (s *Service) publish(ctx context.Context, t domain.EventType, actor string, items []domain.EventItem, d domain.ItemEventData) {
	_, _ = s.d.Pub.Publish(domain.ItemEvent(ctx, t, domain.KindBook, actor, items, d))
}

func (s *Service) metadata() (plugin.BookMetadata, error) {
	if s.d.Metadata != nil {
		if md, ok := s.d.Metadata(); ok {
			return md, nil
		}
	}
	return nil, ErrNoMetadata
}

// found turns a repository answer into ErrNotFound when absent.
func found[T any](v T, ok bool, err error) (T, error) {
	if err == nil && !ok {
		err = ErrNotFound
	}
	return v, err
}

// rootFolder checks a book root folder (the first one when empty).
func (s *Service) rootFolder(want string) (string, error) {
	var roots []string
	if s.d.RootFolders != nil {
		roots = s.d.RootFolders()
	}
	if want == "" && len(roots) > 0 {
		want = roots[0]
	}
	if !slices.Contains(roots, want) {
		return "", FieldError{Field: "rootFolder", Msg: want + " is not a book root folder"}
	}
	if diskcall.Dir(want) != nil {
		return "", FieldError{Field: "rootFolder", Msg: want + " is not an accessible directory"}
	}
	return want, nil
}

// cached reads one provider record from the metadata cache.
func (s *Service) cached(ctx context.Context, key string, into any) bool {
	e, ok, err := s.d.Cache.Get(ctx, cacheSource, domain.KindBook, key)
	return err == nil && ok && json.Unmarshal([]byte(e.Record), into) == nil
}

// remember stores one provider record in the metadata cache.
func (s *Service) remember(ctx context.Context, key, title string, rec any) {
	body, err := json.Marshal(rec)
	if err == nil {
		now := s.d.Now()
		err = s.d.Cache.Put(ctx, store.MetadataEntry{Source: cacheSource, Kind: domain.KindBook, ExternalID: key, Title: title,
			Record: string(body), FetchedAt: now, NextRefresh: now.Add(s.cadence())})
	}
	s.logErr("cache provider record", err, "key", key)
}

// cadence is how often an author's books are refreshed.
func (s *Service) cadence() time.Duration {
	return time.Duration(max(s.d.RefreshDays(), 1)) * 24 * time.Hour
}

// nextRefresh staggers authors over a day so refreshes spread out.
func (s *Service) nextRefresh(id int64, now time.Time) time.Time {
	return now.Add(s.cadence() + time.Duration(id%24)*time.Hour)
}
