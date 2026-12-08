// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Notes of priority.noted.
const (
	NoteQueued     = "search queued"
	NoteNotStarted = "not started by the client"
	NoteRefused    = "grab refused"
)

// retryUnreachable is when a search whose indexers were all unreachable
// runs again.
const retryUnreachable = 30 * time.Minute

// answersFresh is how long decided releases are reused without deciding
// them again.
const answersFresh = 10 * time.Minute

// moreSeeders is step 2: one search of the unit sent anew; the replacement
// with the most seeders, else the question at once.
func (s *Service) moreSeeders(ctx context.Context, p rescue.Priority) rescue.Priority {
	p = p.Enter(rescue.StepMoreSeeders, s.d.Now())
	ds, ok := s.searchAnew(ctx, &p)
	if !ok {
		return p
	}
	cands := rescue.Cands(p.Kind, ds, p.Tried)
	best := max(p.Clock.Scrape.Seeders, s.connected(ctx, p))
	for range 2 { // the client refusing one: the next candidate, once
		c, found := rescue.MoreSeeders(cands, p.Unit, p.Links, p.Level, best)
		if !found {
			break
		}
		next, err := s.switchTo(ctx, p, c, p.Unit, automation.HintGrab{Override: true, Confirm: true}, "automation")
		if err == nil {
			return next
		}
		p.Tried = append(p.Tried, c.Key)
		cands = rescue.Cands(p.Kind, ds, p.Tried)
		s.publish(domain.EvPriorityNoted, "automation", p, domain.PriorityEventData{Note: NoteRefused, Why: err.Error()})
	}
	return s.ask(ctx, p)
}

// connected is the download's connected seeders as lootarr last polled.
func (s *Service) connected(ctx context.Context, p rescue.Priority) int {
	d, _, err := s.d.Queue.Download(ctx, p.DownloadID) // a missing download has none
	if err != nil {
		return 0
	}
	return d.Seeders
}

// searchAnew runs a fresh search within the budget; out of budget or with
// every indexer unreachable the search is queued and the owner told.
func (s *Service) searchAnew(ctx context.Context, p *rescue.Priority) ([]automation.Decided, bool) {
	now := s.d.Now()
	if ok, retry := s.allowed(ctx, p.Item.Ref.String(), now); !ok {
		s.queue(p, retry)
		return nil, false
	}
	s.warn("search log", s.d.Store.AddSearch(ctx, rescueSearch(now, *p)))
	ds, sum, err := s.d.Kinds.Search(ctx, p.Unit, p.DownloadID, true)
	if err != nil || unreachable(sum) {
		s.warn("search", err)
		s.queue(p, now.Add(retryUnreachable))
		return nil, false
	}
	p.SearchDue, p.Searched = time.Time{}, now
	s.keep(p.ID, ds, false)
	return ds, true
}

func (s *Service) allowed(ctx context.Context, item string, now time.Time) (bool, time.Time) {
	past, err := s.d.Store.Searches(ctx, now.Add(-time.Hour))
	s.warn("searches", err)
	var list []rescue.Search
	for _, x := range past {
		list = append(list, rescue.Search{At: x.At, Item: x.Item})
	}
	return s.d.Budget.Allow(now, item, list)
}

func unreachable(sum automation.Summary) bool {
	return sum.Indexers > 0 && sum.Failed+sum.TimedOut+sum.Queued+sum.Skipped >= sum.Indexers
}

// queue marks the step's search to run at retry and tells the owner.
func (s *Service) queue(p *rescue.Priority, retry time.Time) {
	p.SearchDue = retry
	s.publish(domain.EvPriorityNoted, "automation", *p, domain.PriorityEventData{Note: NoteQueued, RetryAt: &retry})
}

// keep remembers a priority's decided releases.
func (s *Service) keep(id int64, ds []automation.Decided, wider bool) {
	a := s.answers[id]
	if wider {
		a.wider = ds
	} else {
		a.unit, a.at = ds, s.d.Now()
	}
	s.answers[id] = a
}

// decided are the rescue's releases for the unit: remembered when recent,
// else decided again from the stored answers (no indexer is asked anew).
func (s *Service) decided(ctx context.Context, p rescue.Priority) []automation.Decided {
	if a, ok := s.answers[p.ID]; ok && s.d.Now().Sub(a.at) < answersFresh {
		return a.unit
	}
	ds, _, err := s.d.Kinds.Search(ctx, p.Unit, p.DownloadID, false)
	s.warn("stored answers", err)
	s.keep(p.ID, ds, false)
	return ds
}

// refresh asks the indexers anew for a step entered with no recent
// answers, when the budget allows; else the stored answers are decided
// again.
func (s *Service) refresh(ctx context.Context, p *rescue.Priority) {
	now := s.d.Now()
	if a, ok := s.answers[p.ID]; ok && now.Sub(a.at) < answersFresh {
		return
	}
	if ok, _ := s.allowed(ctx, p.Item.Ref.String(), now); !ok {
		return
	}
	s.warn("search log", s.d.Store.AddSearch(ctx, rescueSearch(now, *p)))
	ds, sum, err := s.d.Kinds.Search(ctx, p.Unit, p.DownloadID, true)
	if err != nil || unreachable(sum) {
		s.warn("search", err)
		return
	}
	p.Searched = now
	s.keep(p.ID, ds, false)
}

// options are the step-3 lower qualities.
func (s *Service) options(ctx context.Context, p rescue.Priority) []rescue.Option {
	return rescue.Lower(rescue.Cands(p.Kind, s.decided(ctx, p), p.Tried), p.Unit, p.Links, p.Level)
}

// ask is step 3: the lower qualities found, else the list at once.
func (s *Service) ask(ctx context.Context, p rescue.Priority) rescue.Priority {
	p = p.Enter(rescue.StepAsked, s.d.Now())
	s.refresh(ctx, &p)
	opts := s.options(ctx, p)
	if len(opts) == 0 {
		return s.list(ctx, p, "no lower quality found")
	}
	p.AskedAt = s.d.Now()
	var rungs []domain.PriorityRung
	for _, o := range opts {
		rungs = append(rungs, domain.PriorityRung{Level: o.Level.Name, Seeders: o.Seeders})
	}
	s.publish(domain.EvPriorityAsked, "automation", p, domain.PriorityEventData{Levels: rungs,
		From: &domain.PrioritySide{DownloadID: p.DownloadID, Title: p.Title, Level: p.Level.Name}})
	return p
}

// list is step 4: the other releases, for a pick by hand.
func (s *Service) list(ctx context.Context, p rescue.Priority, why string) rescue.Priority {
	p = p.Enter(rescue.StepListed, s.d.Now())
	p.ListedAt = s.d.Now()
	s.refresh(ctx, &p)
	n := len(s.lines(ctx, p))
	s.publish(domain.EvPriorityListed, "automation", p, domain.PriorityEventData{Count: n, Why: why})
	return p
}

func (s *Service) lines(ctx context.Context, p rescue.Priority) []rescue.Line {
	ds := append(append([]automation.Decided{}, s.decided(ctx, p)...), s.answers[p.ID].wider...)
	return rescue.Others(rescue.Cands(p.Kind, dedupe(ds), p.Tried), p.Links, s.d.Now())
}

func dedupe(ds []automation.Decided) []automation.Decided {
	seen := map[string]bool{}
	var out []automation.Decided
	for _, d := range ds {
		if !seen[d.Release.ID] {
			seen[d.Release.ID] = true
			out = append(out, d)
		}
	}
	return out
}

// switchTo grabs a replacement for the priority's download: the grab is
// saved first (a restart never sends it twice), the old download goes to the
// bottom and joins the replacement's racing group, and the priority moves to
// the replacement with a fresh clock.
func (s *Service) switchTo(ctx context.Context, p rescue.Priority, c rescue.Cand, u rescue.Unit, h automation.HintGrab,
	actor string) (rescue.Priority, error) {
	p.Pending = &rescue.Pending{ReleaseID: c.Release.ID, Title: c.Release.Title, InfoHash: c.Release.InfoHash, At: s.d.Now()}
	if err := s.save(ctx, p); err != nil {
		return p, err
	}
	h.Replaces, h.Downloader = p.DownloadID, p.Downloader
	g, _, err := s.d.Kinds.Grab(ctx, u, c.Release, h)
	if err != nil {
		p.Pending = nil
		s.warn("save", s.save(ctx, p))
		return p, err
	}
	nd, err := s.grabbed(ctx, g)
	if err != nil {
		return p, err
	}
	return s.switched(ctx, p, nd, c, h.Downgrade, actor), nil
}

// grabbed is the download a grab created.
func (s *Service) grabbed(ctx context.Context, g domain.Grab) (store.StoredDownload, error) {
	all, err := s.d.Queue.Unfinished(ctx)
	for _, d := range all {
		if d.GrabID == g.ID {
			return d, nil
		}
	}
	return store.StoredDownload{}, errors.Join(err, fmt.Errorf("the grab of %s left no download", g.Release.Title))
}

// switched records a replacement: pair, bottom, move, pin, tell.
func (s *Service) switched(ctx context.Context, p rescue.Priority, nd store.StoredDownload, c rescue.Cand,
	down *domain.Downgrade, actor string) rescue.Priority {
	old := s.side(ctx, p)
	s.pair(ctx, p.ID, p.DownloadID, nd.ID)
	s.warn("bottom", s.d.Mover.Bottom(ctx, p.DownloadID))
	p = p.Switch(nd.ID, nd.Title, c.Level, c.Key, s.d.Now())
	p.Downloader = nd.Downloader
	if p.Step == rescue.StepListed {
		p.ListedAt = time.Time{}
	}
	s.warn("save", s.save(ctx, p))
	s.remark()
	s.pin(ctx)
	to := domain.PrioritySide{DownloadID: nd.ID, Title: nd.Title, Level: c.Level.Name, Seeders: c.Release.Seeders}
	data := domain.PriorityEventData{From: &old, To: &to}
	if down != nil {
		data.Note = "downgrade"
	}
	s.publish(domain.EvPrioritySwitched, actor, p, data)
	return p
}

func (s *Service) side(ctx context.Context, p rescue.Priority) domain.PrioritySide {
	return domain.PrioritySide{DownloadID: p.DownloadID, Title: p.Title, Level: p.Level.Name,
		Seeders: max(p.Clock.Scrape.Seeders, s.connected(ctx, p))}
}

// pair puts the old download and its replacement in one racing group,
// keyed by the priority that started it.
func (s *Service) pair(ctx context.Context, group, old, repl int64) {
	if g, ok := s.groups[old]; ok {
		group = g.Group
	}
	now := s.d.Now()
	pairs := []store.RescuePair{{DownloadID: old, Group: group, ReplacedBy: repl, CreatedAt: now},
		{DownloadID: repl, Group: group, CreatedAt: now}}
	if err := s.d.Store.AddPairs(ctx, pairs...); err != nil {
		s.warn("pair", err)
		return
	}
	for _, m := range pairs {
		s.groups[m.DownloadID] = m
	}
}
