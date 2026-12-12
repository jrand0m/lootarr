// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// recentStore is an in-memory recent-release store.
type recentStore struct {
	mu   sync.Mutex
	rels map[string]domain.Release
	puts int
}

func (r *recentStore) PutMany(_ context.Context, rels []domain.Release, _, _ time.Time, _ int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rels == nil {
		r.rels = map[string]domain.Release{}
	}
	for _, rel := range rels {
		r.rels[rel.ID] = rel
	}
	r.puts++
	return nil
}

func (r *recentStore) Get(_ context.Context, id string, _ time.Time) (domain.Release, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rel, ok := r.rels[id]
	return rel, ok, nil
}

// searched runs a search that keeps fast's releases.
func searched(t *testing.T, svc *Service) {
	t.Helper()
	fast := &fakeIndexer{key: "fast", rels: releases("fast", 2)}
	svc.Search(ctx, Query{Text: "example"}, NewRoster(nil, ixs(fast), nil), &sink{})
}

func TestDecideCopiesTheReleaseAndAnswersTheKindsDecision(t *testing.T) {
	recent := &recentStore{}
	mode := domain.ModeActive
	var logs bytes.Buffer
	decided := func(kind domain.MediaKind) Decider {
		return func(ctx context.Context, item int64, id string) (automation.Decided, error) {
			rel, ok, _ := recent.Get(ctx, id, time.Time{})
			if !ok {
				return automation.Decided{}, automation.ErrUnknownRelease
			}
			if item == 404 {
				return automation.Decided{}, movies.ErrNotFound
			}
			return automation.Decided{Release: rel, Decision: domain.Decision{ReleaseID: id, Accepted: kind != domain.KindMusic}}, nil
		}
	}
	svc := New(Deps{Queries: &queryLog{}, Recent: recent, Log: bufLog(&logs, slog.LevelInfo),
		Modes: func(k domain.MediaKind) domain.KindMode {
			return map[bool]domain.KindMode{true: mode, false: domain.ModeActive}[k == domain.KindTV]
		},
		Deciders: map[domain.MediaKind]Decider{domain.KindMovie: decided(domain.KindMovie), domain.KindTV: decided(domain.KindTV), domain.KindMusic: decided(domain.KindMusic)}})
	searched(t, svc)
	for _, c := range []struct {
		item     Item
		path     string
		body     map[string]any
		accepted bool
	}{
		{Item{domain.KindMovie, 42}, "/api/v1/grabs", map[string]any{"movieId": int64(42), "releaseId": "fast:1"}, true},
		{Item{domain.KindTV, 7}, "/api/v1/series/7/grabs", map[string]any{"releaseId": "fast:1"}, true},
		{Item{domain.KindMusic, 9}, "/api/v1/albums/9/grabs", map[string]any{"releaseId": "fast:1"}, false},
	} {
		a, err := svc.Decide(ctx, "fast:1", c.item)
		if err != nil || a.Decision.Release.ID != "fast:1" || a.Decision.Decision.Accepted != c.accepted || a.Mode != domain.ModeActive ||
			a.Grab.Method != "POST" || a.Grab.Path != c.path || len(a.Grab.Body) != len(c.body) {
			t.Fatalf("%v: %+v %v", c.item, a, err)
		}
		for k, v := range c.body {
			if a.Grab.Body[k] != v {
				t.Fatalf("%v: body %v", c.item, a.Grab.Body)
			}
		}
	}
	if again, err := svc.Decide(ctx, "fast:1", Item{domain.KindMovie, 42}); err != nil || recent.puts != 4 || again.Grab.Path != "/api/v1/grabs" {
		t.Fatalf("a repeated decision copies the release again and answers the same: %v %d", err, recent.puts)
	}
	if recent.rels["fast:1"].DownloadURL == "" {
		t.Fatal("the copy keeps its download link for the grab")
	}
	mode = domain.ModeShadow
	if a, _ := svc.Decide(ctx, "fast:1", Item{domain.KindTV, 7}); a.Mode != domain.ModeShadow {
		t.Fatalf("the kind's mode is answered: %+v", a)
	}
	mode = domain.ModeDisabled
	var me domain.ModeError
	if _, err := svc.Decide(ctx, "fast:1", Item{domain.KindTV, 7}); !errors.As(err, &me) {
		t.Fatal(err)
	}
	if _, err := svc.Decide(ctx, "fast:1", Item{domain.KindBook, 3}); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := svc.Decide(ctx, "gone", Item{domain.KindMovie, 42}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if _, err := svc.Decide(ctx, "fast:1", Item{domain.KindMovie, 404}); !errors.Is(err, movies.ErrNotFound) {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "free search release decided") {
		t.Fatalf("a decision is logged: %s", logs.String())
	}
}

// movieShelf serves one movie to the automation module.
type movieShelf struct{ m domain.Movie }

func (s movieShelf) Get(_ context.Context, id int64) (domain.Movie, error) {
	if id != s.m.ID {
		return domain.Movie{}, movies.ErrNotFound
	}
	return s.m, nil
}
func (s movieShelf) Each(_ context.Context, fn func(domain.Movie) error) error { return fn(s.m) }

type grabQueue struct{ grabs []queue.GrabRequest }

func (q *grabQueue) Grab(_ context.Context, r queue.GrabRequest) (domain.Grab, error) {
	q.grabs = append(q.grabs, r)
	return domain.Grab{ID: int64(len(q.grabs)), Release: r.Release}, nil
}
func (q *grabQueue) GrabbedBefore(context.Context, domain.ItemRef, domain.Release) (bool, error) {
	return false, nil
}
func (q *grabQueue) QueuedQualities(context.Context, domain.ItemRef) ([]string, error) {
	return nil, nil
}

func TestADecidedReleaseGrabsThroughTheMoviePath(t *testing.T) {
	st := testkit.Store(t)
	day := time.Date(2021, 6, 1, 0, 0, 0, 0, time.UTC)
	film := domain.Movie{ID: 42, Title: "Dockside", Year: 2026, Monitored: true, MinAvailability: domain.AvailReleased, ProfileKey: "hd1080p",
		Digital: &day, RuntimeMin: 110}
	q := &grabQueue{}
	auto := automation.New(automation.Deps{Movies: movieShelf{film}, Files: st.Library(), Queue: q, Blocklist: st.Blocklist(),
		Searches: st.Searches(), Recent: st.RecentReleases(), Pub: &testkit.Recorder{}, Log: quietLog()})
	svc := New(Deps{Queries: st.Searches(), Recent: st.RecentReleases(), Log: quietLog(),
		Deciders: map[domain.MediaKind]Decider{domain.KindMovie: auto.DecideRelease}})
	good := domain.Release{ID: "fast:1", Title: "Dockside.2026.1080p.WEB-DL.x264-GRP", Protocol: domain.ProtoTorrent, Size: 4e9, Seeders: 50,
		Indexers: []domain.IndexerRef{{Key: "fast"}}, PublishedAt: time.Now().Add(-time.Hour), DownloadURL: "magnet:?xt=urn:btih:ab12"}
	svc.Search(ctx, Query{Text: "dockside"}, NewRoster(nil, ixs(&fakeIndexer{key: "fast", rels: []domain.Release{good}}), nil), &sink{})
	a, err := svc.Decide(ctx, good.ID, Item{domain.KindMovie, film.ID})
	if err != nil || !a.Decision.Decision.Accepted {
		t.Fatalf("%+v %v", a.Decision.Decision, err)
	}
	g, d, err := auto.GrabRelease(ctx, film.ID, good.ID, false)
	if err != nil || g.ID != 1 || len(q.grabs) != 1 || q.grabs[0].Release.DownloadURL != good.DownloadURL || d.Decision.ReleaseID != a.Decision.Decision.ReleaseID {
		t.Fatalf("the grab path finds the decided release: %+v %v", g, err)
	}
}
