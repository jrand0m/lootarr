// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"context"
	"errors"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
)

// Tick runs one rotation: per client, measure, plan, log the changes, save
// the records and (live only) move the planned torrents.
func (s *Service) Tick(ctx context.Context) error {
	set := s.d.Settings()
	if set.Mode != ModeDryRun && set.Mode != ModeLive {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.All(ctx)
	if err != nil {
		return err
	}
	list, err := s.eligible(ctx)
	if err != nil {
		return err
	}
	var save []rotation.Record
	for _, v := range s.views(ctx, s.present(list)) {
		save = append(save, s.rotate(ctx, v, recs, set)...)
	}
	return errors.Join(s.d.Store.Save(ctx, save), s.d.Store.Delete(ctx, staleIDs(recs, list)))
}

func (s *Service) rotate(ctx context.Context, v clientView, recs map[int64]rotation.Record, set Settings) []rotation.Record {
	now := s.d.Now()
	cands, clientIDs := s.candidates(v, recs)
	plan := rotation.Plan(now, rotation.Config{Band: set.Band, ProbeShare: set.ProbeShare}, cands)
	for _, c := range plan.Changes {
		s.d.Log.Info("rotation: "+string(c.To), "download", c.DownloadID, "from", string(c.From), "reason", c.Reason,
			"rateKiB", int64(c.Rate/1024), "mode", set.Mode)
	}
	if set.Mode == ModeLive {
		s.apply(ctx, v, ids(plan.Order, clientIDs), ids(plan.Bottom, clientIDs))
	}
	return plan.Records
}

func (s *Service) candidates(v clientView, recs map[int64]rotation.Record) ([]rotation.Candidate, map[int64]string) {
	now := s.d.Now()
	var out []rotation.Candidate
	clientIDs := map[int64]string{}
	marks := s.marks()
	for _, d := range v.group {
		sn, ok := v.snapshot(d)
		if !ok {
			continue
		}
		rec := recordOf(recs, d.ID)
		live := liveOf(sn, rec)
		rec = rotation.Restart(rec, live, s.d.ReturnedAt.Of(d.Kind, d.SavePath), now)
		out = append(out, rotation.Candidate{Record: rotation.Observe(rec, live, now), Live: live,
			Pinned: pinnedAt(marks, d.ID)})
		clientIDs[d.ID] = sn.DownloadID
	}
	return out, clientIDs
}

// liveOf reads a snapshot; the swarm is the best of the connected seeders,
// the client's tracker count and lootarr's own scrape.
func liveOf(sn plugin.Snapshot, r rotation.Record) rotation.Live {
	size := sn.Size
	if sn.NoMetadata {
		size = 0
	}
	return rotation.Live{Size: size, Downloaded: sn.Downloaded, Seeders: max(sn.Seeders, 0),
		Swarm:   max(sn.Seeders, sn.SwarmSeeders, r.ScrapeSeeds),
		Running: sn.State == domain.StateDownloading || sn.State == domain.StateStalled, QueuePos: sn.QueuePos, Speed: sn.Speed}
}

func ids(order []int64, clientIDs map[int64]string) []string {
	out := make([]string, 0, len(order))
	for _, id := range order {
		out = append(out, clientIDs[id])
	}
	return out
}

// apply moves the planned torrents to the top, last first so the first ends
// on top, unless exactly those already hold the top positions; then the
// downloads sent away go to the bottom.
func (s *Service) apply(ctx context.Context, v clientView, top, bottom []string) {
	if !onTop(v, top) {
		for _, id := range slices.Backward(top) {
			_ = s.move(ctx, v.dl, id, plugin.PrioTop)
		}
	}
	for _, id := range bottom {
		_ = s.move(ctx, v.dl, id, plugin.PrioBottom)
	}
}

func (s *Service) move(ctx context.Context, dl plugin.Downloader, id string, p plugin.Priority) error {
	err := dl.SetPriority(ctx, id, p)
	if err != nil {
		s.d.Log.Warn("rotation: queue move failed", "torrent", id, "to", string(p), "err", err)
	}
	return err
}

// onTop reports whether the torrents at queue positions 1..len(top) are
// exactly the planned ones, in any order.
func onTop(v clientView, top []string) bool {
	held := map[string]bool{}
	for id, sn := range v.snaps {
		if sn.QueuePos >= 1 && sn.QueuePos <= len(top) {
			held[id] = true
		}
	}
	for _, id := range top {
		if !held[lower(id)] {
			return false
		}
	}
	return len(held) == len(top)
}
