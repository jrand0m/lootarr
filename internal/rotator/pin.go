// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/store"
)

// Mark is a download a rescue looks after: PinnedAt for a prioritised
// download (kept on top), Kept for a download kept at the bottom while its
// replacement races it (never given up as dead).
type Mark struct {
	PinnedAt time.Time
	Kept     bool
}

// Seen is a download as its client lists it now.
type Seen struct {
	Found    bool
	Live     rotation.Live
	NoQueue  bool // the client has no reorderable queue
	Private  bool
	ClientID string
}

// marks are the rescue's marks (none when nothing is wired).
func (s *Service) marks() map[int64]Mark {
	if s.d.Rescued == nil {
		return nil
	}
	return s.d.Rescued()
}

// pinnedAt is when a download was pinned (zero: not pinned).
func pinnedAt(marks map[int64]Mark, id int64) time.Time { return marks[id].PinnedAt }

// rescued reports a download the dead-release rule must leave alone.
func rescued(marks map[int64]Mark, id int64) bool {
	m := marks[id]
	return m.Kept || !m.PinnedAt.IsZero()
}

// active lists the active torrent downloads with the ids whose storage is
// there.
func (s *Service) active(ctx context.Context, ids []int64) ([]store.StoredDownload, error) {
	all, err := s.d.Active(ctx)
	var out []store.StoredDownload
	for _, d := range all {
		if d.Protocol == domain.ProtoTorrent && slices.Contains(ids, d.ID) {
			out = append(out, d)
		}
	}
	return s.present(out), err
}

// Look reads the downloads in their clients, one listing per client, in any
// rotation mode. A download a client does not list (or a client that fails
// to list) is not Found.
func (s *Service) Look(ctx context.Context, ids []int64) (map[int64]Seen, error) {
	list, err := s.active(ctx, ids)
	out := map[int64]Seen{}
	for _, g := range groupsOf(list) {
		v, why := s.probe(ctx, g.key, g.list)
		for _, d := range g.list {
			out[d.ID] = seenOf(v, d, why)
		}
	}
	return out, err
}

func seenOf(v clientView, d store.StoredDownload, why string) Seen {
	sn, ok := v.snapshot(d)
	if why == SkipUnreachable || !ok {
		return Seen{}
	}
	return Seen{Found: true, Live: liveOf(sn, rotation.Record{}), NoQueue: why == SkipNoQueue, Private: sn.Private, ClientID: sn.DownloadID}
}

// Pin puts the downloads on top of their client queues, the first on top,
// unless exactly they already hold the top positions; it reports the
// downloads whose client has no queue.
func (s *Service) Pin(ctx context.Context, ids []int64) (map[int64]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.active(ctx, ids)
	noQueue := map[int64]bool{}
	for _, g := range groupsOf(list) {
		v, why := s.probe(ctx, g.key, g.list)
		if why != "" {
			markAll(noQueue, g.list, why == SkipNoQueue)
			continue
		}
		s.pinOn(ctx, v, ordered(ids, g.list))
	}
	return noQueue, err
}

func markAll(out map[int64]bool, list []store.StoredDownload, v bool) {
	for _, d := range list {
		out[d.ID] = v
	}
}

// ordered are the client ids of list in the order of ids.
func ordered(ids []int64, list []store.StoredDownload) []string {
	var out []string
	for _, id := range ids {
		if i := slices.IndexFunc(list, func(d store.StoredDownload) bool { return d.ID == id }); i >= 0 {
			out = append(out, list[i].DownloadID)
		}
	}
	return out
}

func (s *Service) pinOn(ctx context.Context, v clientView, top []string) {
	if onTop(v, top) {
		return
	}
	for _, id := range slices.Backward(top) {
		_ = s.move(ctx, v.dl, id, plugin.PrioTop)
	}
}

// Bottom sends a download to the bottom of its client queue.
func (s *Service) Bottom(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.active(ctx, []int64{id})
	if err != nil || len(list) == 0 {
		return err
	}
	dl, ok := s.d.Downloader(list[0].Downloader)
	if !ok {
		return nil
	}
	return s.move(ctx, dl, list[0].DownloadID, plugin.PrioBottom)
}

// Scraped is one download's scrape now: OK when a tracker answered.
type Scraped struct {
	Seeders int
	OK      bool
}

// ScrapeNow asks the trackers of the public torrents among the downloads
// for their swarms now, in any rotation mode; private torrents and those
// without a v1 hash or trackers are left out.
func (s *Service) ScrapeNow(ctx context.Context, ids []int64) (map[int64]Scraped, error) {
	list, err := s.active(ctx, ids)
	byTracker, hashOf := map[string][]string{}, map[int64]string{}
	for _, g := range groupsOf(list) {
		v, why := s.probe(ctx, g.key, g.list)
		if why == SkipUnreachable {
			continue
		}
		for _, d := range g.list {
			if h, urls := s.targets(ctx, v, d.DownloadID); h != "" {
				hashOf[d.ID] = h
				addTargets(byTracker, urls, h)
			}
		}
	}
	out := map[int64]Scraped{}
	if len(hashOf) == 0 {
		return out, err
	}
	counts := s.d.Scraper.Counts(ctx, byTracker)
	for id, h := range hashOf {
		c, ok := counts[h]
		out[id] = Scraped{Seeders: c.Seeders, OK: ok}
	}
	return out, err
}

// Holds reports whether a client lists a torrent with the info hash among
// the categories, with its client id.
func (s *Service) Holds(ctx context.Context, key domain.ObjectKey, cats []string, hash string) (string, bool) {
	dl, ok := s.d.Downloader(key)
	if !ok || hash == "" {
		return "", false
	}
	snaps, err := dl.List(ctx, cats)
	if err != nil {
		return "", false
	}
	for _, sn := range snaps {
		if strings.EqualFold(sn.InfoHashV1, hash) || strings.EqualFold(sn.DownloadID, hash) {
			return lower(sn.DownloadID), true
		}
	}
	return "", false
}
