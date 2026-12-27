// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package rescuer runs the rescue of prioritised downloads: it keeps them on
// top of their client queues (through the rotator, the only mover of a
// client queue), watches them every minute while one exists, and climbs the
// ladder of package rescue when one starves: a release with more seeders,
// then a question about a lower quality, then the list of other releases.
// It is the only writer of the priorities, their racing groups and the
// rescue searches.
package rescuer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/store"
)

// Job is the minute watch; it runs only while something is prioritised.
const (
	Job      = "queue.priority"
	Interval = time.Minute
)

// DefaultMax is the limit of priorities when none is set.
const DefaultMax = 3

// Store persists priorities, racing groups and rescue searches
// (store.Priorities).
type Store interface {
	Create(ctx context.Context, download int64, data []byte) (int64, error)
	Save(ctx context.Context, row store.PriorityRow) error
	Delete(ctx context.Context, id int64) error
	All(ctx context.Context) ([]store.PriorityRow, error)
	AddPairs(ctx context.Context, pairs ...store.RescuePair) error
	Pairs(ctx context.Context) ([]store.RescuePair, error)
	DeletePairs(ctx context.Context, downloads []int64) error
	AddSearch(ctx context.Context, s store.RescueSearch) error
	Searches(ctx context.Context, since time.Time) ([]store.RescueSearch, error)
}

// Mover reads and moves downloads in their client queues (rotator.Service).
type Mover interface {
	Look(ctx context.Context, ids []int64) (map[int64]rotator.Seen, error)
	Pin(ctx context.Context, ids []int64) (map[int64]bool, error)
	Bottom(ctx context.Context, id int64) error
	ScrapeNow(ctx context.Context, ids []int64) (map[int64]rotator.Scraped, error)
	Holds(ctx context.Context, key domain.ObjectKey, cats []string, hash string) (string, bool)
}

// Queue reads lootarr's downloads and removes the loser of a race.
type Queue interface {
	Download(ctx context.Context, id int64) (store.StoredDownload, bool, error)
	Unfinished(ctx context.Context) ([]store.StoredDownload, error)
	Level(ctx context.Context, d store.StoredDownload) (rescue.Level, error)
	Supersede(ctx context.Context, id int64, by string) error
}

// Kinds searches and grabs for a rescue unit through each kind's
// automation.
type Kinds interface {
	Unit(ctx context.Context, d store.StoredDownload) (rescue.Unit, domain.EventItem, error)
	Search(ctx context.Context, u rescue.Unit, replaces int64, fresh bool) ([]automation.Decided, automation.Summary, error)
	Grab(ctx context.Context, u rescue.Unit, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error)
}

// Jobs pauses and resumes the watch (the scheduler).
type Jobs interface {
	SetEnabled(name string, on bool) error
}

// Publisher sends domain events (the bus).
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wire the rescuer.
type Deps struct {
	Store   Store
	Mover   Mover
	Queue   Queue
	Kinds   Kinds
	Modes   domain.Modes
	Jobs    Jobs
	Pub     Publisher
	Max     func() int // automation.priority.max
	Budget  rescue.Budget
	Storage domain.Storage // a priority whose storage is away waits
	Now     func() time.Time
	Log     *slog.Logger
}

// Service is the rescuer.
type Service struct {
	d       Deps
	mu      sync.Mutex // one change at a time
	prios   map[int64]rescue.Priority
	groups  map[int64]store.RescuePair // racing group members by download
	answers map[int64]answers          // last decided releases per priority, in memory only
	marks   atomic.Pointer[map[int64]rotator.Mark]
	on      *bool // the watch's last state (nil: not set yet)
}

// answers are a priority's decided releases: its unit's and the wider ones.
type answers struct {
	at          time.Time
	unit, wider []automation.Decided
}

// New fills defaults; Start loads the persisted state.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if limit := d.Max; limit != nil {
		d.Max = func() int { return cmp.Or(max(limit(), 0), DefaultMax) }
	} else {
		d.Max = func() int { return DefaultMax }
	}
	if d.Budget == (rescue.Budget{}) {
		d.Budget = rescue.DefaultBudget
	}
	s := &Service{d: d, prios: map[int64]rescue.Priority{}, groups: map[int64]store.RescuePair{}, answers: map[int64]answers{}}
	s.marks.Store(&map[int64]rotator.Mark{})
	return s
}

// Rescued is what the rotator must know: the pinned downloads and the kept
// members of racing groups. It reads memory only.
func (s *Service) Rescued() map[int64]rotator.Mark { return *s.marks.Load() }

// remark rebuilds the rotator's view and turns the watch on or off.
func (s *Service) remark() {
	m := map[int64]rotator.Mark{}
	for id := range s.groups {
		m[id] = rotator.Mark{Kept: true}
	}
	for _, p := range s.prios {
		m[p.DownloadID] = rotator.Mark{PinnedAt: p.PinnedAt}
	}
	s.marks.Store(&m)
	if on := len(s.prios) > 0; s.on == nil || *s.on != on {
		s.on = &on
		s.warn("watch", s.d.Jobs.SetEnabled(Job, on))
	}
}

// Start loads the priorities and racing groups, resolves grabs a restart
// interrupted and turns the watch on when something is prioritised.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.d.Store.All(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		var p rescue.Priority
		if err := json.Unmarshal(r.Data, &p); err != nil {
			s.d.Log.Warn("priority: unreadable record dropped", "id", r.ID, "err", err)
			s.warn("delete", s.d.Store.Delete(ctx, r.ID))
			continue
		}
		p.ID, p.DownloadID = r.ID, r.DownloadID
		s.prios[p.ID] = p
	}
	pairs, err := s.d.Store.Pairs(ctx)
	for _, p := range pairs {
		s.groups[p.DownloadID] = p
	}
	s.remark()
	for _, p := range s.sorted() {
		s.resume(ctx, p)
	}
	return err
}

// save persists a priority and keeps it in memory.
func (s *Service) save(ctx context.Context, p rescue.Priority) error {
	data, err := json.Marshal(p)
	if err == nil {
		err = s.d.Store.Save(ctx, store.PriorityRow{ID: p.ID, DownloadID: p.DownloadID, Data: data})
	}
	if err == nil {
		s.prios[p.ID] = p
	}
	return err
}

// sorted are the priorities, the latest pin first.
func (s *Service) sorted() []rescue.Priority {
	out := make([]rescue.Priority, 0, len(s.prios))
	for _, p := range s.prios {
		out = append(out, p)
	}
	slices.SortFunc(out, cmpPin)
	return out
}

func cmpPin(a, b rescue.Priority) int {
	return cmp.Or(b.PinnedAt.Compare(a.PinnedAt), cmp.Compare(a.ID, b.ID))
}

// byDownload is the priority pinning a download.
func (s *Service) byDownload(id int64) (rescue.Priority, bool) {
	all := s.sorted()
	i := slices.IndexFunc(all, func(p rescue.Priority) bool { return p.DownloadID == id })
	if i < 0 {
		return rescue.Priority{}, false
	}
	return all[i], true
}

// find is the priority with the id, or the one pinning the download id.
func (s *Service) find(id int64) (rescue.Priority, error) {
	if p, ok := s.prios[id]; ok {
		return p, nil
	}
	if p, ok := s.byDownload(id); ok {
		return p, nil
	}
	return rescue.Priority{}, ErrNotFound
}

// pin puts every prioritised download on top, the latest pin first.
func (s *Service) pin(ctx context.Context) map[int64]bool {
	var ids []int64
	for _, p := range s.sorted() {
		ids = append(ids, p.DownloadID)
	}
	if len(ids) == 0 {
		return nil
	}
	noQueue, err := s.d.Mover.Pin(ctx, ids)
	s.warn("pin", err)
	return noQueue
}

// publish sends a priority event.
func (s *Service) publish(t domain.EventType, actor string, p rescue.Priority, data domain.PriorityEventData) {
	data.PriorityID, data.DownloadID, data.Title, data.Step = p.ID, p.DownloadID, p.Title, string(p.Step)
	_, err := s.d.Pub.Publish(domain.Event{Type: t, Actor: actor, Kind: p.Kind, Items: []domain.EventItem{p.Item}, Data: data})
	s.warn("publish", err)
}

func (s *Service) warn(what string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		s.d.Log.Warn("priority: "+what, "err", err)
	}
}
