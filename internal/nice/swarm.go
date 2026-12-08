// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"encoding/hex"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/scrape"
)

// Scraper asks trackers for swarm counts (scrape.Scraper).
type Scraper interface {
	Counts(ctx context.Context, byTracker map[string][]string) map[string]scrape.Count
}

// SwarmTimeout bounds one refresh of a stored answer's seeder counts.
const SwarmTimeout = 10 * time.Second

// SwarmRefresh refreshes the seeder counts of torrents from a public
// indexer: each torrent with a v1 info hash is asked from the trackers in
// its magnet link and the indexer's own trackers, within SwarmTimeout.
// Torrents no tracker answered for keep their counts. The second result
// tells whether any count was refreshed.
func SwarmRefresh(s Scraper, trackers []string) func(context.Context, []domain.Release) ([]domain.Release, bool) {
	return func(ctx context.Context, rels []domain.Release) ([]domain.Release, bool) {
		byTracker := map[string][]string{}
		for _, r := range rels {
			h := infoHash(r)
			if h == "" {
				continue
			}
			for _, tr := range append(magnetTrackers(r.DownloadURL), trackers...) {
				if !slices.Contains(byTracker[tr], h) {
					byTracker[tr] = append(byTracker[tr], h)
				}
			}
		}
		if len(byTracker) == 0 {
			return rels, false
		}
		ctx, cancel := context.WithTimeout(ctx, SwarmTimeout)
		defer cancel()
		return applyCounts(rels, s.Counts(ctx, byTracker))
	}
}

// applyCounts sets the seeders and peers of the torrents the counts name.
func applyCounts(rels []domain.Release, counts map[string]scrape.Count) ([]domain.Release, bool) {
	out := slices.Clone(rels)
	changed := false
	for i, r := range out {
		if c, ok := counts[infoHash(r)]; ok {
			out[i].Seeders, out[i].Peers, out[i].SwarmReported = c.Seeders, c.Seeders+c.Leechers, true
			changed = true
		}
	}
	return out, changed
}

// infoHash is a torrent's lower-case v1 info hash, from the release or its
// magnet link ("" when there is none).
func infoHash(r domain.Release) string {
	if r.Protocol != domain.ProtoTorrent {
		return ""
	}
	h := strings.ToLower(r.InfoHash)
	if h == "" {
		h = strings.ToLower(strings.TrimPrefix(magnetParam(r.DownloadURL, "xt"), "urn:btih:"))
	}
	if b, err := hex.DecodeString(h); err != nil || len(b) != 20 {
		return ""
	}
	return h
}

func magnetTrackers(link string) []string { return magnetValues(link)["tr"] }

func magnetParam(link, key string) string {
	if v := magnetValues(link)[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func magnetValues(link string) url.Values {
	rest, ok := strings.CutPrefix(link, "magnet:?")
	if !ok {
		return nil
	}
	v, _ := url.ParseQuery(rest)
	return v
}
