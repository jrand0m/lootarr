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

// Contract checks a Store against the behaviour the caching indexer needs.
func Contract(t *testing.T, s nice.Store) {
	t.Helper()
	ctx := context.Background()
	put := func(e nice.Entry) {
		t.Helper()
		if err := s.Put(ctx, e, t0.Add(-24*time.Hour), 3); err != nil {
			t.Fatal(err)
		}
	}
	put(entry("a", "k1", 2, true, false, t0, "one", "two"))
	got, ok, err := s.Exact(ctx, "a", "k1", t0.Add(-time.Hour))
	if err != nil || !ok || len(got.Releases) != 2 || got.Releases[0].DownloadURL != "https://tracker.test/dl/one?passkey=secret" ||
		!got.Complete || got.Season != 2 || got.Scope != "scope" || !got.StoredAt.Equal(t0) || !got.SwarmAt.Equal(t0) {
		t.Fatalf("exact: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := s.Exact(ctx, "b", "k1", t0.Add(-time.Hour)); ok {
		t.Error("another indexer's answer")
	}
	if _, ok, _ := s.Exact(ctx, "a", "k1", t0.Add(time.Minute)); ok {
		t.Error("an answer older than since")
	}
	if _, ok, _ := s.Wider(ctx, "a", "scope", 2, t0.Add(-time.Hour)); !ok {
		t.Error("complete answer not found as wider")
	}
	put(entry("a", "k2", 3, false, false, t0.Add(-time.Minute), "x"))
	put(entry("a", "k3", 4, true, true, t0, "y"))
	for _, season := range []int{3, 4, 5} {
		if _, ok, _ := s.Wider(ctx, "a", "scope", season, t0.Add(-time.Hour)); ok {
			t.Errorf("season %d: incomplete, narrowed or missing answers never stand in", season)
		}
	}
	if _, ok, _ := s.Wider(ctx, "a", "other", 2, t0.Add(-time.Hour)); ok {
		t.Error("another scope")
	}
	put(entry("a", "k1", 2, true, false, t0.Add(time.Minute), "three"))
	if got, _, _ := s.Exact(ctx, "a", "k1", t0); len(got.Releases) != 1 || got.Releases[0].Title != "three" {
		t.Errorf("replaced answer: %+v", got)
	}
	fresh := []domain.Release{{ID: "three", Title: "three", Seeders: 99, DownloadURL: "magnet:?xt=urn:btih:1"}}
	if err := s.Swarm(ctx, "a", "k1", fresh, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.Exact(ctx, "a", "k1", t0); got.Releases[0].Seeders != 99 || !got.SwarmAt.Equal(t0.Add(2*time.Hour)) || !got.StoredAt.Equal(t0.Add(time.Minute)) {
		t.Errorf("swarm refresh: %+v", got)
	}
	put(entry("a", "k4", 1, true, false, t0.Add(2*time.Minute), "z"))
	if _, ok, _ := s.Exact(ctx, "a", "k2", t0.Add(-time.Hour)); ok {
		t.Error("the oldest answer stays beyond the cap")
	}
	if err := s.Put(ctx, entry("a", "k5", 1, true, false, t0.Add(48*time.Hour), "late"), t0.Add(24*time.Hour), 10); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Exact(ctx, "a", "k4", time.Time{}); ok {
		t.Error("expired answers are dropped on put")
	}
}
