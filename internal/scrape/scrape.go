// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package scrape asks BitTorrent trackers how many peers seed and download
// torrents without joining their swarms.
package scrape

import (
	"context"
	"encoding/hex"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

const (
	defaultTimeout = 15 * time.Second
	maxBatch       = 70 // hashes per tracker request
	maxTrackers    = 8  // trackers asked at the same time
)

// Count is a tracker's view of one torrent's swarm.
type Count struct{ Seeders, Leechers int }

// Scraper asks trackers for counts. Zero value usable: defaults below.
type Scraper struct {
	Timeout time.Duration                                                     // per request, default 15s
	HTTP    *http.Client                                                      // default: client with Timeout
	Dial    func(ctx context.Context, network, addr string) (net.Conn, error) // default net.Dialer.DialContext
}

// hash is a raw v1 info hash.
type hash = [20]byte

// scrapeFunc asks one tracker for the counts of at most maxBatch hashes.
type scrapeFunc func(ctx context.Context, hashes []hash) (map[hash]Count, error)

// job is one tracker with the hashes to ask it about, each mapped back to
// the caller's spelling.
type job struct {
	scrape scrapeFunc
	keys   map[hash]string
}

// Counts scrapes every tracker for its hashes (40-character hex v1 info
// hashes; others are ignored) and returns, per hash as the caller spelled it,
// the maximum seeders and maximum leechers over the trackers that answered
// for it. Hashes no tracker answered for are absent. Trackers are asked
// concurrently, at most maxTrackers at a time, in batches of at most maxBatch
// hashes. Only udp and http(s) trackers are asked. A tracker stops being asked
// at its first failed batch and never fails the call; cancelling ctx stops
// early and returns what was gathered.
func (s *Scraper) Counts(ctx context.Context, byTracker map[string][]string) map[string]Count {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		out   = map[string]Count{}
		slots = make(chan struct{}, maxTrackers)
	)
	for _, j := range s.jobs(byTracker) {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			found := run(ctx, j)
			mu.Lock()
			defer mu.Unlock()
			merge(out, found)
		})
	}
	wg.Wait()
	return out
}

// jobs pairs every scrapable tracker with its v1 hashes.
func (s *Scraper) jobs(byTracker map[string][]string) []job {
	var out []job
	for tracker, hashes := range byTracker {
		scrape, keys := s.scraper(tracker), v1(hashes)
		if scrape != nil {
			out = append(out, job{scrape: scrape, keys: keys})
		}
	}
	return out
}

// scraper picks the protocol for a tracker URL; nil means it cannot be scraped.
func (s *Scraper) scraper(tracker string) scrapeFunc {
	u, err := url.Parse(tracker)
	if err != nil {
		return nil
	}
	switch u.Scheme {
	case "udp":
		return s.overUDP(u.Host)
	case "http", "https":
		return s.overHTTP(u)
	}
	return nil
}

// v1 decodes the 40-character hex hashes and drops everything else.
func v1(hashes []string) map[hash]string {
	out := map[hash]string{}
	for _, h := range hashes {
		raw, err := hex.DecodeString(h)
		if err == nil && len(raw) == len(hash{}) {
			out[hash(raw)] = h
		}
	}
	return out
}

// run asks one tracker about its hashes batch by batch and stops at the
// first batch that fails.
func run(ctx context.Context, j job) map[string]Count {
	out := map[string]Count{}
	for batch := range slices.Chunk(slices.Collect(maps.Keys(j.keys)), maxBatch) {
		found, err := j.scrape(ctx, batch)
		if err != nil {
			break
		}
		for h, c := range found {
			if key, ok := j.keys[h]; ok {
				out[key] = c
			}
		}
	}
	return out
}

// merge keeps, per hash, the highest seeders and the highest leechers seen;
// a negative count reads as zero.
func merge(into, from map[string]Count) {
	for h, c := range from {
		cur := into[h]
		into[h] = Count{Seeders: max(cur.Seeders, c.Seeders), Leechers: max(cur.Leechers, c.Leechers)}
	}
}

func (s *Scraper) timeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return defaultTimeout
}

func (s *Scraper) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: s.timeout()}
}

func (s *Scraper) dial() func(ctx context.Context, network, addr string) (net.Conn, error) {
	if s.Dial != nil {
		return s.Dial
	}
	return (&net.Dialer{}).DialContext
}
