// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package librarian keeps the list of media files that sit in root folders
// while no item holds them: a periodic scan finds them and guesses their
// items from their names, and the user adopts them in place or ignores them.
package librarian

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/filecheck"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// ScanJob is the scheduler job that scans the root folders.
const ScanJob = "library.scan"

// ScanReason is the reason a scan states in history.
const ScanReason = "periodic scan for files no item holds"

// Root is one configured root folder.
type Root struct {
	Path string
	Kind domain.MediaKind
}

// Adopter links a file in place (the importer).
type Adopter interface {
	Adopt(ctx context.Context, req importer.AdoptRequest) importer.AdoptResult
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps are the librarian's collaborators.
type Deps struct {
	Entries   store.Unmapped
	Tracked   func(ctx context.Context, fn func(path string)) error // every library file path
	Roots     func() []Root
	Catalog   func(ctx context.Context) (unmapped.Catalog, error)
	Downloads func(ctx context.Context) ([]string, error) // content paths of queued downloads
	Importer  Adopter
	Pub       Publisher
	Log       *slog.Logger
	Job       func() (domain.JobState, bool) // the scan job's state
	Probe     func(root string) error        // default filecheck.ProbeRoot
	Now       func() time.Time               // default time.Now
}

// Service owns the unmapped list; its mutex makes it the one writer.
type Service struct {
	d       Deps
	mu      sync.Mutex
	changed atomic.Bool // the library changed since the last scan
}

// New builds the librarian. The first scan recomputes every suggestion.
func New(d Deps) *Service {
	if d.Probe == nil {
		d.Probe = filecheck.ProbeRoot
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	s := &Service{d: d}
	s.changed.Store(true)
	return s
}

// rootOf is the configured root folder holding path.
func (s *Service) rootOf(path string) (Root, bool) {
	byPath := map[string]Root{}
	var paths []string
	for _, r := range s.d.Roots() {
		byPath[r.Path], paths = r, append(paths, r.Path)
	}
	p, ok := filecheck.RootOf(paths, path)
	return byPath[p], ok
}

// index builds the suggestion index over the library as it is now.
func (s *Service) index(ctx context.Context) (*unmapped.Index, error) {
	c, err := s.d.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	return unmapped.NewIndex(c), nil
}

// write runs one change of the stored list under the writer lock.
func (s *Service) write(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}

func (s *Service) publish(t domain.EventType, actor string, items []domain.EventItem, data any) {
	if s.d.Pub != nil {
		_, _ = s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Items: items, Data: data})
	}
}
