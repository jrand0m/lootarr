// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/store"
)

// ListRequest asks for the priorities and, optionally, one download's card
// or a page of the unfinished torrents (filtered by title).
type ListRequest struct {
	DownloadID int64
	Downloads  bool
	Query      string
	Page       int
}

// Pages of the download list.
const downloadsPage = 5

// List answers list_priorities.
func (s *Service) List(ctx context.Context, req ListRequest) (Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Listing{Priorities: s.views(ctx), Max: s.d.Max(), Query: req.Query}
	if req.DownloadID != 0 {
		v, el, err := s.card(ctx, req.DownloadID)
		if err != nil {
			return out, err
		}
		out.Download, out.Eligible = &v, &el
	}
	if req.Downloads {
		return s.downloads(ctx, out, req)
	}
	return out, nil
}

// card is one download's view and whether it may be prioritised.
func (s *Service) card(ctx context.Context, id int64) (View, Eligibility, error) {
	if p, ok := s.byDownload(id); ok {
		return s.view(ctx, p, s.look(ctx, []rescue.Priority{p})), Eligibility{OK: true}, nil
	}
	d, ok, err := s.d.Queue.Download(ctx, id)
	if err != nil || !ok {
		return View{}, Eligibility{}, orNotFound(err)
	}
	seen, err := s.d.Mover.Look(ctx, []int64{id})
	s.warn("look", err)
	v := s.downloadView(ctx, id, d.Kind, d.Title, seen)
	ok, why := rescue.Eligible(d.Download, s.d.Modes.Of(d.Kind))
	return v, Eligibility{OK: ok, Reason: why}, nil
}

func orNotFound(err error) error {
	if err != nil {
		return err
	}
	return ErrNotFound
}

// downloads pages the unfinished torrents that are not prioritised.
func (s *Service) downloads(ctx context.Context, out Listing, req ListRequest) (Listing, error) {
	all, err := s.d.Queue.Unfinished(ctx)
	if err != nil {
		return out, err
	}
	var match []store.StoredDownload
	for _, d := range all {
		_, pinned := s.byDownload(d.ID)
		if d.Protocol == domain.ProtoTorrent && !pinned && strings.Contains(strings.ToLower(d.Title), strings.ToLower(req.Query)) {
			match = append(match, d)
		}
	}
	out.Total = len(match)
	from := min(max(req.Page-1, 0)*downloadsPage, len(match))
	for _, d := range match[from:min(from+downloadsPage, len(match))] {
		out.Downloads = append(out.Downloads, View{DownloadID: d.ID, Title: d.Title, Kind: d.Kind, Progress: d.Progress,
			Speed: d.Speed, Seeders: Seeders{Connected: d.Seeders}})
	}
	return out, nil
}

// Prioritise pins a download on top of its client queue and starts its
// rescue; a download already prioritised answers its view.
func (s *Service) Prioritise(ctx context.Context, id int64, by string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.byDownload(id); ok {
		return s.view(ctx, p, s.look(ctx, []rescue.Priority{p})), nil
	}
	p, err := s.newPriority(ctx, id)
	if err != nil {
		return View{}, err
	}
	if len(s.prios) >= s.d.Max() {
		return View{}, LimitError{Max: s.d.Max(), Priorities: s.views(ctx)}
	}
	if p, err = s.create(ctx, p); err != nil {
		return View{}, err
	}
	return s.started(ctx, p, by), nil
}

// newPriority builds the record of an eligible download.
func (s *Service) newPriority(ctx context.Context, id int64) (rescue.Priority, error) {
	d, ok, err := s.d.Queue.Download(ctx, id)
	if err != nil || !ok {
		return rescue.Priority{}, orNotFound(err)
	}
	if ok, why := rescue.Eligible(d.Download, s.d.Modes.Of(d.Kind)); !ok {
		return rescue.Priority{}, NotEligibleError{Reason: why}
	}
	u, item, err := s.d.Kinds.Unit(ctx, d)
	if err != nil {
		return rescue.Priority{}, err
	}
	lvl, err := s.d.Queue.Level(ctx, d)
	if err != nil {
		return rescue.Priority{}, err
	}
	now := s.d.Now()
	return rescue.Priority{DownloadID: d.ID, Downloader: d.Downloader, Kind: d.Kind, Title: d.Title, Item: item, Unit: u,
		Links: d.LinkedItems(), Level: lvl, Step: rescue.StepPinned, StepAt: now, PinnedAt: now, StartedAt: now,
		Tried: []string{strings.ToLower(d.DownloadID)}}, nil
}

// create persists a new priority and pins it.
func (s *Service) create(ctx context.Context, p rescue.Priority) (rescue.Priority, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	if p.ID, err = s.d.Store.Create(ctx, p.DownloadID, data); err != nil {
		return p, err
	}
	s.prios[p.ID] = p
	s.remark()
	return p, nil
}

// started pins, scrapes once and tells the owner.
func (s *Service) started(ctx context.Context, p rescue.Priority, by string) View {
	noQueue := s.pin(ctx)
	p = s.scrape(ctx, p)
	seen := s.look(ctx, []rescue.Priority{p})
	sn := seen[p.DownloadID]
	p.Clock, _ = rescue.Tick(p.Clock, rescue.Look{Found: sn.Found, Live: sn.Live}, s.d.Now()) // the clock starts now
	s.warn("save", s.save(ctx, p))
	v := s.view(ctx, p, seen)
	s.publish(domain.EvPriorityStarted, by, p, domain.PriorityEventData{Downloader: p.Downloader, QueuePos: v.QueuePosition,
		NoQueue: noQueue[p.DownloadID] || v.NoQueue})
	return v
}

// scrape asks the download's trackers now (public torrents only).
func (s *Service) scrape(ctx context.Context, p rescue.Priority) rescue.Priority {
	got, err := s.d.Mover.ScrapeNow(ctx, []int64{p.DownloadID})
	s.warn("scrape", err)
	if r, ok := got[p.DownloadID]; ok {
		p.Clock.Scrape = rescue.Scrape{Seeders: r.Seeders, OK: r.OK, At: s.d.Now()}
	}
	return p
}

// Stop ends a priority (by its id or its download's); its racing group
// keeps racing. Stopping what is not prioritised changes nothing.
func (s *Service) Stop(ctx context.Context, id int64, by string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.find(id)
	if err != nil {
		return false, nil
	}
	return true, s.end(ctx, p, by, WhyStopped)
}

// Why a priority ended.
const (
	WhyImported    = "imported"
	WhyStopped     = "stopped"
	WhyUnmonitored = "unmonitored"
	WhyRemoved     = "removed"
	WhyNotActive   = "kind not active"
	WhyFailed      = "failed"
	WhyNoPick      = "no pick in 7 days"
)

// end deletes a priority and tells the owner why.
func (s *Service) end(ctx context.Context, p rescue.Priority, actor, why string) error {
	if err := s.d.Store.Delete(ctx, p.ID); err != nil {
		return err
	}
	delete(s.prios, p.ID)
	delete(s.answers, p.ID)
	s.remark()
	s.publish(domain.EvPriorityEnded, actor, p, domain.PriorityEventData{Why: why})
	return nil
}
