// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/jrand0m/lootarr/internal/bencode"
)

// maxBody bounds how much of a scrape reply is read.
const maxBody = 1 << 20

var errNotDict = errors.New("scrape reply is not a dictionary")

// overHTTP scrapes an HTTP tracker; it returns nil when the announce URL has no
// scrape counterpart.
func (s *Scraper) overHTTP(announce *url.URL) scrapeFunc {
	u, ok := scrapeURL(announce)
	if !ok {
		return nil
	}
	return func(ctx context.Context, hashes []hash) (map[hash]Count, error) {
		ctx, cancel := context.WithTimeout(ctx, s.timeout())
		defer cancel()
		body, err := s.get(ctx, withHashes(u, hashes))
		if err != nil {
			return nil, err
		}
		return parseScrape(body)
	}
}

// scrapeURL replaces the leading "announce" of the last path segment with
// "scrape"; a tracker whose last segment does not start so cannot scrape.
func scrapeURL(announce *url.URL) (*url.URL, bool) {
	dir, last := path.Split(announce.Path)
	rest, ok := strings.CutPrefix(last, "announce")
	if !ok {
		return nil, false
	}
	u := *announce
	u.Path = dir + "scrape" + rest
	return &u, true
}

// withHashes appends one info_hash parameter per hash after any existing query.
func withHashes(u *url.URL, hashes []hash) *url.URL {
	query := u.RawQuery
	for _, h := range hashes {
		if query != "" {
			query += "&"
		}
		query += "info_hash=" + url.QueryEscape(string(h[:]))
	}
	out := *u
	out.RawQuery = query
	return &out
}

func (s *Scraper) get(ctx context.Context, u *url.URL) ([]byte, error) {
	req := (&http.Request{Method: http.MethodGet, URL: u, Header: http.Header{}}).WithContext(ctx)
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tracker answered %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// parseScrape reads the "files" dictionary of a scrape reply; a "failure
// reason" makes the whole reply a failure.
func parseScrape(body []byte) (map[hash]Count, error) {
	v, err := bencode.Decode(body)
	if err != nil {
		return nil, err
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, errNotDict
	}
	if reason, failed := top["failure reason"].(string); failed {
		return nil, fmt.Errorf("tracker failure: %s", reason)
	}
	files, _ := top["files"].(map[string]any)
	return fileCounts(files), nil
}

// fileCounts takes complete as seeders and incomplete as leechers, skipping
// entries that are not keyed by a raw hash or are not dictionaries.
func fileCounts(files map[string]any) map[hash]Count {
	out := make(map[hash]Count, len(files))
	for key, entry := range files {
		stats, ok := entry.(map[string]any)
		if ok && len(key) == len(hash{}) {
			out[hash([]byte(key))] = Count{Seeders: number(stats["complete"]), Leechers: number(stats["incomplete"])}
		}
	}
	return out
}

// number reads a bencoded count; anything else or a negative count is 0.
func number(v any) int {
	n, _ := v.(int64)
	return int(max(n, 0))
}
