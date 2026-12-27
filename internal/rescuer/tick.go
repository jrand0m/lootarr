// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/store"
)

// Tick is the minute watch: refresh stale scrapes, measure each priority,
// climb the ladder for the starved, run queued searches, end lists nobody
// picked from, and put every prioritised download back on top.
func (s *Service) Tick(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ps := s.sorted()
	if len(ps) == 0 {
		return nil
	}
	seen := s.look(ctx, ps)
	s.rescrape(ctx, ps, seen)
	for _, p := range s.sorted() {
		if s.d.Storage.Check(p.Item.Ref.Kind) == nil {
			s.watch(ctx, p, seen[p.DownloadID])
		}
	}
	s.pin(ctx)
	return nil
}

// rescrape scrapes again the downloads with no connected seeder whose last
// scrape is no longer fresh.
func (s *Service) rescrape(ctx context.Context, ps []rescue.Priority, seen map[int64]rotator.Seen) {
	now := s.d.Now()
	var ids []int64
	for _, p := range ps {
		sn := seen[p.DownloadID]
		if sn.Found && !sn.Private && sn.Live.Seeders == 0 && now.Sub(p.Clock.Scrape.At) > rescue.ScrapeFreshFor {
			ids = append(ids, p.DownloadID)
		}
	}
	if len(ids) == 0 {
		return
	}
	got, err := s.d.Mover.ScrapeNow(ctx, ids)
	s.warn("scrape", err)
	for _, p := range ps {
		if r, ok := got[p.DownloadID]; ok {
			p.Clock.Scrape = rescue.Scrape{Seeders: r.Seeders, OK: r.OK, At: now}
			s.prios[p.ID] = p
		}
	}
}

// watch runs one priority's minute.
func (s *Service) watch(ctx context.Context, p rescue.Priority, sn rotator.Seen) {
	now := s.d.Now()
	switch {
	case p.ListExpired(now):
		s.warn("end", s.end(ctx, p, "automation", WhyNoPick))
		return
	case !p.SearchDue.IsZero():
		if !now.Before(p.SearchDue) {
			p = s.moreSeeders(ctx, p)
		}
	default:
		p = s.measure(ctx, p, sn)
	}
	if _, live := s.prios[p.ID]; live {
		s.warn("save", s.save(ctx, p))
	}
}

// measure folds the reading in and acts on its verdict.
func (s *Service) measure(ctx context.Context, p rescue.Priority, sn rotator.Seen) rescue.Priority {
	var v rescue.Verdict
	p.Clock, v = rescue.Tick(p.Clock, rescue.Look{Found: sn.Found, Live: sn.Live}, s.d.Now())
	switch v {
	case rescue.IdleNoted:
		s.publish(domain.EvPriorityNoted, "automation", p, domain.PriorityEventData{Note: NoteNotStarted})
	case rescue.Starved:
		return s.climb(ctx, p)
	}
	return p
}

// climb takes the next rung of a starved priority.
func (s *Service) climb(ctx context.Context, p rescue.Priority) rescue.Priority {
	switch rescue.OnStarved(p.Step, p.Waiting) {
	case rescue.ActSearch:
		return s.moreSeeders(ctx, p)
	case rescue.ActAsk:
		return s.ask(ctx, p)
	case rescue.ActList:
		return s.list(ctx, p, "still no seeders")
	}
	return p
}

// rescueSearch is the budget's record of a search for a priority.
func rescueSearch(at time.Time, p rescue.Priority) store.RescueSearch {
	return store.RescueSearch{At: at, Priority: p.ID, Item: p.Item.Ref.String()}
}
