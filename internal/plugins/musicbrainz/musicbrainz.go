// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package musicbrainz is the built-in MusicBrainz music metadata plugin,
// implemented from the public MusicBrainz web service (version 2)
// documentation: artist search and lookup, release groups of an artist and
// the editions of a release group with their tracks. It talks to the web
// service directly, at most one request per second per host through one
// shared queue, with a User-Agent that names lootarr and a contact.
package musicbrainz

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/hostpace"
)

// ID is the plugin id used as `type:` in config.
const ID = "musicbrainz"

const (
	defaultBase    = "https://musicbrainz.org/ws/2"
	officialHost   = "musicbrainz.org"
	defaultContact = "https://github.com/jrand0m/lootarr"
	maxJSON        = 8 << 20
	pageSize       = 100
	maxPages       = 30 // 3 000 release groups per artist at most
	maxRetryAfter  = 30 * time.Second
	busyBackoff    = 2 * time.Second
)

var manifest = plugin.Manifest{
	ID: ID, Kind: plugin.KindMetadata, Version: "1.0.0", APIVersion: plugin.APIVersion,
	Name: "MusicBrainz", Delivery: "builtin",
	Capabilities: []string{"music"},
	Settings: []plugin.Field{
		{Key: "baseUrl", Type: plugin.FieldURL, Label: "Web service address", Default: defaultBase,
			Help: "Change this only to use a MusicBrainz mirror; a mirror may allow a higher request rate."},
		{Key: "contact", Type: plugin.FieldText, Label: "Contact", Default: defaultContact,
			Help: "An address or URL sent with every request, as MusicBrainz asks of applications."},
		{Key: "requestsPerSecond", Type: plugin.FieldNumber, Label: "Requests per second", Default: 1, Min: ptr(0.1), Max: ptr(50),
			Help: "The public service allows one request per second; higher values only apply to a mirror."},
	},
}

func ptr(f float64) *float64 { return &f }

func init() {
	plugin.Default.MustRegister(plugin.Registration{Manifest: manifest, New: New})
}

// Client is one configured MusicBrainz instance.
type Client struct {
	inst     plugin.Instance
	base     string
	ua       string
	interval time.Duration
	queue    *hostpace.Queue
}

// New is the plugin factory: settings are validated once, here.
func New(inst plugin.Instance) (any, error) {
	s := inst.Settings
	base := s.String("baseUrl")
	if base == "" {
		base = defaultBase
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, plugin.Errorf(plugin.ClassConfig, "musicbrainz baseUrl %q must be an http(s) address", base)
	}
	contact := s.String("contact")
	if contact == "" {
		contact = defaultContact
	}
	return &Client{inst: inst, base: strings.TrimRight(base, "/"), ua: "( " + contact + " )",
		interval: Interval(u.Hostname(), hostpace.PerSecond(s)), queue: hostpace.For(u.Host)}, nil
}

// Interval is the spacing between requests: the configured rate, never
// faster than one request per second against the public service.
func Interval(host string, perSecond float64) time.Duration {
	return hostpace.Interval(perSecond, host == officialHost || strings.HasSuffix(host, "."+officialHost))
}

// Test runs a one-result artist search.
func (c *Client) Test(ctx context.Context) error {
	var doc artistSearchDoc
	return c.getJSON(ctx, "/artist", url.Values{"query": {"test"}, "limit": {"1"}}, &doc)
}

// getJSON performs one paced GET; a 503 holds the whole queue back by the
// server's Retry-After and is retried once when the caller can wait that long.
func (c *Client) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	vals := url.Values{"fmt": {"json"}}
	for k, v := range q {
		vals[k] = v
	}
	f := hostpace.Fetcher{Service: "musicbrainz", Queue: c.queue, Interval: c.interval, UA: c.ua,
		Busy: http.StatusServiceUnavailable, Fallback: busyBackoff, Limit: maxRetryAfter, MaxBody: maxJSON}
	return f.JSON(ctx, c.inst.Env.HTTP(), c.base+path+"?"+vals.Encode(), out)
}

func retryAfter(h http.Header) time.Duration {
	return hostpace.RetryAfter(h, busyBackoff, maxRetryAfter)
}
