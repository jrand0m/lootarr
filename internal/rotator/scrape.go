// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"context"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/scrape"
)

// Scrape asks the trackers of every public torrent the rotation looks after
// how many seeders and leechers its swarm has, and stores the counts. A
// torrent no tracker answered for counts 0. Announce addresses stay in
// memory only: they may carry credentials.
func (s *Service) Scrape(ctx context.Context) error {
	set := s.d.Settings()
	if set.Mode != ModeDryRun && set.Mode != ModeLive {
		return nil
	}
	list, err := s.eligible(ctx)
	if err != nil {
		return err
	}
	byTracker, hashOf := map[string][]string{}, map[int64]string{}
	for _, v := range s.views(ctx, s.present(list)) {
		for _, d := range v.group {
			if h, urls := s.targets(ctx, v, d.DownloadID); h != "" {
				hashOf[d.ID] = h
				addTargets(byTracker, urls, h)
			}
		}
	}
	counts := s.d.Scraper.Counts(ctx, byTracker)
	s.d.Log.Info("rotation: scraped", "torrents", len(hashOf), "trackers", len(byTracker), "answered", len(counts))
	return s.storeCounts(ctx, hashOf, counts)
}

func addTargets(byTracker map[string][]string, urls []string, h string) {
	for _, u := range urls {
		byTracker[u] = append(byTracker[u], h)
	}
}

// targets are a torrent's v1 hash and announce addresses; private torrents
// and torrents without a v1 hash or trackers have none.
func (s *Service) targets(ctx context.Context, v clientView, clientID string) (string, []string) {
	sn, ok := v.snaps[lower(clientID)]
	if !ok || sn.Private || len(sn.InfoHashV1) != 40 {
		return "", nil
	}
	urls := s.announcesOf(ctx, v.dl, clientID)
	if len(urls) == 0 {
		return "", nil
	}
	return lower(sn.InfoHashV1), urls
}

// announcesOf reads a torrent's announce addresses once and remembers them.
func (s *Service) announcesOf(ctx context.Context, dl plugin.Downloader, clientID string) []string {
	if got, ok := s.announces.Load(clientID); ok {
		return got.([]string)
	}
	al, ok := dl.(plugin.AnnounceLister)
	if !ok {
		return nil
	}
	urls, err := al.Announces(ctx, clientID)
	if err != nil {
		return nil
	}
	s.announces.Store(clientID, urls)
	return urls
}

func (s *Service) storeCounts(ctx context.Context, hashOf map[int64]string, counts map[string]scrape.Count) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.All(ctx)
	if err != nil {
		return err
	}
	now := s.d.Now()
	out := make([]rotation.Record, 0, len(hashOf))
	for id, h := range hashOf {
		r := recordOf(recs, id)
		c := counts[h]
		r.ScrapeSeeds, r.ScrapePeers, r.ScrapedAt = c.Seeders, c.Leechers, now
		out = append(out, r)
	}
	return s.d.Store.Save(ctx, out)
}
