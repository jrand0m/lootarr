// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package hostpace spaces the requests of metadata plugins: one queue per
// host shared by every configured instance, the server's Retry-After, and
// the one-request-per-second cap of public services.
package hostpace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/wake"
)

// Queue is the request queue of one host.
type Queue struct {
	mu   sync.Mutex
	next time.Time
}

var (
	queuesMu sync.Mutex
	queues   = map[string]*Queue{}
)

// For returns the queue of a host, shared by every caller.
func For(host string) *Queue {
	queuesMu.Lock()
	defer queuesMu.Unlock()
	if q, ok := queues[host]; ok {
		return q
	}
	q := &Queue{}
	queues[host] = q
	return q
}

// Wait reserves the next slot and sleeps until it.
func (q *Queue) Wait(ctx context.Context, interval time.Duration) error {
	q.mu.Lock()
	now := time.Now()
	at := later(q.next, now)
	q.next = at.Add(interval)
	q.mu.Unlock()
	return wake.Sleep(ctx, at.Sub(now))
}

// Hold pushes the queue back after the service said it is busy.
func (q *Queue) Hold(d time.Duration) {
	q.mu.Lock()
	q.next = later(q.next, time.Now().Add(d))
	q.mu.Unlock()
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Interval is the spacing between requests at perSecond; a capped host
// (a public service) never goes faster than one request per second.
func Interval(perSecond float64, capped bool) time.Duration {
	if perSecond <= 0 || capped {
		perSecond = min(max(perSecond, 0.1), 1)
	}
	return time.Duration(float64(time.Second) / perSecond)
}

// PerSecond reads the requestsPerSecond setting; 1 when absent.
func PerSecond(s plugin.Settings) float64 {
	switch v := s["requestsPerSecond"].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return 1
}

// RetryAfter reads the server's Retry-After seconds, at most limit;
// fallback when absent or invalid.
func RetryAfter(h http.Header, fallback, limit time.Duration) time.Duration {
	secs, err := strconv.Atoi(h.Get("Retry-After"))
	if err != nil || secs < 0 {
		return fallback
	}
	return min(time.Duration(secs)*time.Second, limit)
}

// CanWait reports whether the context allows waiting d.
func CanWait(ctx context.Context, d time.Duration) bool {
	deadline, ok := ctx.Deadline()
	return !ok || canWait(deadline, time.Now(), d)
}

// canWait reports whether more than d is left before deadline at now.
func canWait(deadline, now time.Time, d time.Duration) bool { return deadline.Sub(now) > d }

// Fetcher performs paced JSON GETs against one service.
type Fetcher struct {
	Service  string // named in errors
	Queue    *Queue
	Interval time.Duration
	UA       string
	Busy     int // the status that means "slow down" (503 or 429)
	Fallback time.Duration
	Limit    time.Duration
	MaxBody  int64
}

// JSON performs one paced GET of rawURL and decodes its body into out. The
// busy status holds the whole queue back by the server's Retry-After and is
// retried once when the caller can wait that long; 404 wraps
// plugin.ErrNotFound.
func (f Fetcher) JSON(ctx context.Context, h plugin.HTTPDoer, rawURL string, out any) error {
	resp, err := f.do(ctx, h, rawURL)
	if err == nil && resp.Status == f.Busy {
		wait := RetryAfter(resp.Header, f.Fallback, f.Limit)
		f.Queue.Hold(wait)
		if CanWait(ctx, wait) {
			resp, err = f.do(ctx, h, rawURL)
		}
	}
	if err != nil {
		return err
	}
	return f.decode(resp, rawURL, out)
}

func (f Fetcher) do(ctx context.Context, h plugin.HTTPDoer, rawURL string) (*plugin.Response, error) {
	if err := f.Queue.Wait(ctx, f.Interval); err != nil {
		return nil, plugin.Wrap(plugin.ClassifyTransport(err), "waiting for the request queue", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, plugin.Wrap(plugin.ClassConfig, "building request", err)
	}
	req.Header.Set("User-Agent", f.UA)
	req.Header.Set("Accept", "application/json")
	return plugin.Do(h, req, f.MaxBody)
}

func (f Fetcher) decode(resp *plugin.Response, rawURL string, out any) error {
	switch {
	case resp.Status == http.StatusNotFound:
		return fmt.Errorf("%s %s: %w", f.Service, pathOf(rawURL), plugin.ErrNotFound)
	case plugin.ClassifyStatus(resp.Status) != "":
		return plugin.Errorf(plugin.ClassifyStatus(resp.Status), "%s answered HTTP %d", f.Service, resp.Status)
	case resp.Status >= 400:
		return plugin.Errorf(plugin.ClassServerError, "%s answered HTTP %d", f.Service, resp.Status)
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return plugin.Wrap(plugin.ClassParse, f.Service+" "+pathOf(rawURL), err)
	}
	return nil
}

func pathOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		return u.Path
	}
	return rawURL
}
