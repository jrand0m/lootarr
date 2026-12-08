// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package nicetest holds the behaviour every answer store must have, for the
// tests of each store.
package nicetest

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

var t0 = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

func entry(ix domain.ObjectKey, key string, season int, complete, narrowed bool, at time.Time, titles ...string) nice.Entry {
	e := nice.Entry{Indexer: ix, Key: key, Scope: "scope", Season: season, Complete: complete, Narrowed: narrowed, StoredAt: at, SwarmAt: at}
	for _, title := range titles {
		e.Releases = append(e.Releases, domain.Release{ID: title, Title: title, Protocol: domain.ProtoTorrent, Seeders: 3,
			DownloadURL: "https://tracker.test/dl/" + title + "?passkey=secret"})
	}
	return e
}

// expect fails the test with msg unless ok.
func expect(t *testing.T, ok bool, msg string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(msg, args...)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// contract is a store under test with its helpers.
type contract struct {
	t    *testing.T
	s    nice.Store
	ctx  context.Context
	hour time.Time
}

func (c contract) put(e nice.Entry) {
	c.t.Helper()
	must(c.t, c.s.Put(c.ctx, e, t0.Add(-24*time.Hour), 3))
}

func (c contract) found(_ nice.Entry, ok bool, err error) bool {
	c.t.Helper()
	must(c.t, err)
	return ok
}

func (c contract) exact(key string, since time.Time) nice.Entry {
	c.t.Helper()
	e, _, err := c.s.Exact(c.ctx, "a", key, since)
	must(c.t, err)
	return e
}

// Contract checks a Store against the behaviour the caching indexer needs.
func Contract(t *testing.T, s nice.Store) {
	t.Helper()
	c := contract{t: t, s: s, ctx: context.Background(), hour: t0.Add(-time.Hour)}
	c.exactAnswers()
	c.widerAnswers()
	c.replaceAndSwarm()
	c.capAndExpiry()
}

func (c contract) exactAnswers() {
	c.t.Helper()
	c.put(entry("a", "k1", 2, true, false, c.hour.Add(time.Hour), "one", "two"))
	got := c.exact("k1", c.hour)
	expect(c.t, len(got.Releases) == 2 && got.Releases[0].DownloadURL == "https://tracker.test/dl/one?passkey=secret", "exact releases: %+v", got)
	expect(c.t, got.Complete && got.Season == 2 && got.Scope == "scope", "exact fields: %+v", got)
	expect(c.t, got.StoredAt.Equal(t0) && got.SwarmAt.Equal(t0), "exact times: %+v", got)
	expect(c.t, !c.found(c.s.Exact(c.ctx, "b", "k1", c.hour)), "another indexer's answer")
	expect(c.t, !c.found(c.s.Exact(c.ctx, "a", "k1", t0.Add(time.Minute))), "an answer older than since")
}

func (c contract) widerAnswers() {
	c.t.Helper()
	expect(c.t, c.found(c.s.Wider(c.ctx, "a", "scope", 2, c.hour)), "complete answer not found as wider")
	c.put(entry("a", "k2", 3, false, false, t0.Add(-time.Minute), "x"))
	c.put(entry("a", "k3", 4, true, true, t0, "y"))
	for _, season := range []int{3, 4, 5} {
		expect(c.t, !c.found(c.s.Wider(c.ctx, "a", "scope", season, c.hour)), "season %d: incomplete, narrowed or missing answers never stand in", season)
	}
	expect(c.t, !c.found(c.s.Wider(c.ctx, "a", "other", 2, c.hour)), "another scope")
}

func (c contract) replaceAndSwarm() {
	c.t.Helper()
	c.put(entry("b", "k1", 2, true, false, t0.Add(time.Minute), "other"))
	c.put(entry("a", "k1", 2, true, false, t0.Add(time.Minute), "three"))
	expect(c.t, c.found(c.s.Exact(c.ctx, "b", "k1", c.hour)), "replacing one indexer's answer dropped another indexer's")
	got := c.exact("k1", t0)
	expect(c.t, len(got.Releases) == 1 && got.Releases[0].Title == "three", "replaced answer: %+v", got)
	fresh := []domain.Release{{ID: "three", Title: "three", Seeders: 99, DownloadURL: "magnet:?xt=urn:btih:1"}}
	must(c.t, c.s.Swarm(c.ctx, "a", "k1", fresh, t0.Add(2*time.Hour)))
	got = c.exact("k1", t0)
	expect(c.t, got.Releases[0].Seeders == 99 && got.SwarmAt.Equal(t0.Add(2*time.Hour)), "swarm refresh: %+v", got)
	expect(c.t, got.StoredAt.Equal(t0.Add(time.Minute)), "swarm refresh keeps the stored time: %+v", got)
	other, _, _ := c.s.Exact(c.ctx, "b", "k1", c.hour)
	expect(c.t, other.Releases[0].Seeders == 3, "swarm refresh changed another indexer's answer: %+v", other)
}

func (c contract) capAndExpiry() {
	c.t.Helper()
	c.put(entry("a", "k4", 1, true, false, t0.Add(2*time.Minute), "z"))
	expect(c.t, !c.found(c.s.Exact(c.ctx, "a", "k2", c.hour)), "the oldest answer stays beyond the cap")
	must(c.t, c.s.Put(c.ctx, entry("a", "k5", 1, true, false, t0.Add(48*time.Hour), "late"), t0.Add(24*time.Hour), 10))
	expect(c.t, !c.found(c.s.Exact(c.ctx, "a", "k4", time.Time{})), "expired answers are dropped on put")
}
