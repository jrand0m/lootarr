// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package openlibrary is the built-in Open Library book metadata plugin,
// implemented from the public Open Library API documentation: author and
// work search, an author's works, a work's editions and lookups by ISBN. It
// talks to the service directly, at most one request per second per host
// through one shared queue, with a User-Agent that names lootarr and a
// contact.
package openlibrary

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/buildinfo"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/hostpace"
)

// ID is the plugin id used as `type:` in config.
const ID = "openlibrary"

const (
	defaultBase    = "https://openlibrary.org"
	defaultCovers  = "https://covers.openlibrary.org"
	officialHost   = "openlibrary.org"
	defaultContact = "https://github.com/jrand0m/lootarr"
	defaultRefresh = 30
	maxJSON        = 8 << 20
	pageSize       = 100
	maxPages       = 50
	maxEditions    = 200
	searchLimit    = 20
	maxRetryAfter  = 30 * time.Second
	busyBackoff    = 2 * time.Second
)

var manifest = plugin.Manifest{
	ID: ID, Kind: plugin.KindMetadata, Version: "1.0.0", APIVersion: plugin.APIVersion,
	Name: "Open Library", Delivery: "builtin",
	Capabilities: []string{"books"},
	Settings: []plugin.Field{
		{Key: "baseUrl", Type: plugin.FieldURL, Label: "Service address", Default: defaultBase,
			Help: "Change this only to use a mirror."},
		{Key: "coversUrl", Type: plugin.FieldURL, Label: "Covers address", Default: defaultCovers,
			Help: "Where cover images come from."},
		{Key: "contact", Type: plugin.FieldText, Label: "Contact", Default: defaultContact,
			Help: "Sent with every request so the service can reach the operator."},
		{Key: "requestsPerSecond", Type: plugin.FieldNumber, Label: "Requests per second", Default: 1, Min: ptr(0.1), Max: ptr(10),
			Help: "Open Library itself is always asked at most once per second; higher values only apply to a mirror."},
		{Key: "refreshDays", Type: plugin.FieldNumber, Label: "Refresh every (days)", Default: defaultRefresh, Min: ptr(1), Max: ptr(365),
			Help: "How often each author's books are refreshed."},
	},
}

func ptr(f float64) *float64 { return &f }

func init() {
	plugin.Default.MustRegister(plugin.Registration{Manifest: manifest, New: New})
}

// Client is one configured Open Library instance.
type Client struct {
	inst     plugin.Instance
	base     string
	covers   string
	ua       string
	interval time.Duration
	queue    *hostpace.Queue
}

// New is the plugin factory: settings are validated once, here.
func New(inst plugin.Instance) (any, error) {
	s := inst.Settings
	base, err := address(s, "baseUrl", defaultBase)
	if err != nil {
		return nil, err
	}
	covers, err := address(s, "coversUrl", defaultCovers)
	if err != nil {
		return nil, err
	}
	contact := s.String("contact")
	if contact == "" {
		contact = defaultContact
	}
	host := base.Hostname()
	capped := host == officialHost || strings.HasSuffix(host, "."+officialHost)
	return &Client{inst: inst, base: strings.TrimRight(base.String(), "/"), covers: strings.TrimRight(covers.String(), "/"),
		ua: "lootarr/" + version() + " (" + contact + ")", interval: hostpace.Interval(hostpace.PerSecond(s), capped),
		queue: hostpace.For(base.Host)}, nil
}

func address(s plugin.Settings, key, def string) (*url.URL, error) {
	raw := s.String(key)
	if raw == "" {
		raw = def
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, plugin.Errorf(plugin.ClassConfig, "openlibrary %s %q must be an http(s) address", key, raw)
	}
	return u, nil
}

func version() string {
	if v := buildinfo.Get("").Tag; v != "" {
		return v
	}
	return "dev"
}

// RefreshDays is how often each author's books are refreshed.
func RefreshDays(s plugin.Settings) int {
	if n := s.Int("refreshDays", defaultRefresh); n > 0 {
		return n
	}
	return defaultRefresh
}

// Test runs a one-result author search.
func (c *Client) Test(ctx context.Context) error {
	return c.getJSON(ctx, "/search/authors.json", url.Values{"q": {"test"}, "limit": {"1"}}, new(authorSearchDoc))
}

// getJSON performs one paced GET; a 429 holds the whole queue back by the
// server's Retry-After and is retried once when the caller can wait that long.
func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	f := hostpace.Fetcher{Service: "openlibrary", Queue: c.queue, Interval: c.interval, UA: c.ua,
		Busy: http.StatusTooManyRequests, Fallback: busyBackoff, Limit: maxRetryAfter, MaxBody: maxJSON}
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return f.JSON(ctx, c.inst.Env.HTTP(), u, out)
}

// CoverURL is the large cover image of a cover id ("" for none).
func (c *Client) CoverURL(coverID string) string {
	if coverID == "" {
		return ""
	}
	return c.covers + "/b/id/" + url.PathEscape(coverID) + "-L.jpg"
}
