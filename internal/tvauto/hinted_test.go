// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/tv"
)

const (
	pack1 = "Example.Show.S01.1080p.WEB-DL.x264-GRP"
	s2e1  = "Example.Show.S02E01.1080p.WEB-DL.x264-GRP"
)

// exceptQueue forgets every queued quality of the download being replaced.
type exceptQueue struct{ *fakeQueue }

func (exceptQueue) QueuedQualitiesExcept(context.Context, domain.ItemRef, int64) ([]string, error) {
	return nil, nil
}

func episodeUnit(t *testing.T, e *env, s domain.Series, season, number int) Unit {
	t.Helper()
	eps, _ := e.tv.Episodes(ctx, s.ID)
	for _, ep := range eps {
		if ep.Season == season && ep.Number == number {
			return Unit{SeriesID: s.ID, Season: season, EpisodeID: ep.ID}
		}
	}
	t.Fatal("no such episode")
	return Unit{}
}

func TestGrabHintedSeasonPack(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	p := &plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:aa"}
	g, d, err := e.svc.GrabHinted(ctx, Unit{SeriesID: s.ID, Season: 1}, release(pack1), automation.HintGrab{Payload: p, Replaces: 3, Downloader: "peer"})
	if err != nil || g.ID == 0 || !d.Decision.Accepted || len(e.q.grabs) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	r := e.q.grabs[0]
	if len(r.Items) != 4 || r.Origin != domain.OriginAutomatic || r.Payload != p || r.Replaces != 3 || r.Downloader != "peer" || r.Override {
		t.Fatalf("one grab for the four episodes: %+v", r)
	}
}

func TestGrabHintedRejectedAndShadowed(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	u := episodeUnit(t, e, s, 2, 1)
	_, d, err := e.svc.GrabHinted(ctx, u, release("Other.Show.S02E01.1080p.WEB-DL.x264-GRP"), automation.HintGrab{})
	if !errors.Is(err, automation.ErrHintRejected) || d.Decision.Accepted || len(e.q.grabs) != 0 {
		t.Fatalf("%v", err)
	}
	e.mode = domain.ModeShadow
	if _, _, err := e.svc.GrabHinted(ctx, u, release(s2e1), automation.HintGrab{}); !errors.Is(err, automation.ErrShadowed) || len(e.q.grabs) != 0 {
		t.Fatalf("%v", err)
	}
	if _, err := e.svc.DecideHinted(ctx, Unit{SeriesID: s.ID, Season: 2, EpisodeID: 999}, release(s2e1), 0); !errors.Is(err, tv.ErrNotFound) {
		t.Fatalf("an unknown episode: %v", err)
	}
}

func TestDecideHintedIgnoresReplacedDownload(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	u := episodeUnit(t, e, s, 2, 1)
	e.svc.d.Queue = exceptQueue{e.q}
	if _, _, err := e.svc.GrabHinted(ctx, u, release(s2e1), automation.HintGrab{}); err != nil {
		t.Fatal(err)
	}
	e.svc.d.Queue = e.q
	if d, err := e.svc.DecideHinted(ctx, u, release(s2e1), 5); err != nil || d.Decision.Accepted {
		t.Fatalf("the queued quality counts without a queue that can leave one out: %v", err)
	}
	e.svc.d.Queue = exceptQueue{e.q}
	if d, err := e.svc.DecideHinted(ctx, u, release(s2e1), 5); err != nil || !d.Decision.Accepted {
		t.Fatalf("the replaced download does not count: %+v %v", d.Decision.Reasons, err)
	}
}

func TestSearchOneByUnit(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	e.ix.bySeason[1] = []string{pack1}
	e.ix.byEp["Example Show S02E01"] = []string{s2e1}
	rels, err := e.svc.SearchOne(ctx, Unit{SeriesID: s.ID, Season: 1}, "ix")
	if err != nil || len(rels) != 1 || rels[0].Title != pack1 {
		t.Fatalf("a season unit asks for the pack: %v %v", rels, err)
	}
	rels, err = e.svc.SearchOne(ctx, episodeUnit(t, e, s, 2, 1), "ix")
	if err != nil || len(rels) != 1 || rels[0].Title != s2e1 {
		t.Fatalf("an episode unit asks for the episode: %v %v", rels, err)
	}
	if _, err := e.svc.SearchOne(ctx, Unit{SeriesID: s.ID, Season: 1}, "nope"); !errors.Is(err, automation.ErrNoIndexer) {
		t.Fatal(err)
	}
}
