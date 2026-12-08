// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// exceptQueue lets a lookup leave one download out, as the real queue does.
type exceptQueue struct {
	*fakeQueue
	left map[int64][]string // qualities that remain when the download is left out
}

func (q exceptQueue) QueuedQualitiesExcept(_ context.Context, _ domain.ItemRef, id int64) ([]string, error) {
	return q.left[id], nil
}

func TestDecideHintedDoesNotGrab(t *testing.T) {
	e := newEnv(t)
	d, err := e.svc.DecideHinted(ctx, 1, rel(good, 4e9, 10), 0)
	if err != nil || !d.Decision.Accepted || len(e.q.grabs) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := e.svc.DecideHinted(ctx, 99, rel(good, 4e9, 10), 0); err == nil {
		t.Fatal("an unknown movie is an error")
	}
}

func TestGrabHintedAcceptedGrabsAutomatically(t *testing.T) {
	e := newEnv(t)
	p := &plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:aa"}
	g, d, err := e.svc.GrabHinted(ctx, 1, rel(good, 4e9, 10), HintGrab{Payload: p, Replaces: 7, Downloader: "peer"})
	if err != nil || g.ID == 0 || !d.Decision.Accepted || len(e.q.grabs) != 1 {
		t.Fatalf("%+v %+v %v", g, d, err)
	}
	r := e.q.grabs[0]
	if r.Origin != domain.OriginAutomatic || r.Payload != p || r.Replaces != 7 || r.Downloader != "peer" || r.Override {
		t.Fatalf("request %+v", r)
	}
}

func TestGrabHintedRefusesRejections(t *testing.T) {
	e := newEnv(t)
	_, d, err := e.svc.GrabHinted(ctx, 1, rel(other, 4e9, 10), HintGrab{})
	if !errors.Is(err, ErrHintRejected) || len(e.q.grabs) != 0 || d.Decision.Accepted {
		t.Fatalf("%+v %v", d, err)
	}
	if len(d.Decision.Reasons) == 0 || !strings.Contains(err.Error(), d.Decision.Reasons[0].Message) {
		t.Fatalf("the reasons ride on the error: %v", err)
	}
}

func TestGrabHintedShadow(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Modes = modeIs(domain.ModeShadow)
	_, _, err := e.svc.GrabHinted(ctx, 1, rel(good, 4e9, 10), HintGrab{})
	if !errors.Is(err, ErrShadowed) || len(e.q.grabs) != 0 || len(e.rec.Of(domain.EvDecisionShadowed)) != 1 {
		t.Fatalf("%v", err)
	}
	e.svc.d.Modes = modeIs(domain.ModeDisabled)
	if _, _, err := e.svc.GrabHinted(ctx, 1, rel(good, 4e9, 10), HintGrab{}); err == nil {
		t.Fatal("a disabled kind refuses")
	}
}

func TestReplacesIgnoresThatDownloadsQuality(t *testing.T) {
	e := newEnv(t)
	e.q.queued = []string{"WEBDL-1080p"} // the stalled download
	e.svc.d.Queue = exceptQueue{e.q, map[int64][]string{7: nil}}
	if d, _ := e.svc.DecideHinted(ctx, 1, rel(good, 4e9, 10), 0); d.Decision.Accepted {
		t.Fatal("an equal quality is already queued")
	}
	if d, _ := e.svc.DecideHinted(ctx, 1, rel(good, 4e9, 10), 7); !d.Decision.Accepted {
		t.Fatalf("the replaced download does not count: %+v", d.Decision.Reasons)
	}
}

func TestSearchOneAsksOnlyThatIndexer(t *testing.T) {
	e := newEnv(t)
	e.ix.rels = []domain.Release{rel(good, 4e9, 10)}
	second := &fakeIndexer{rels: []domain.Release{rel(better, 4e9, 10)}}
	e.svc.d.Indexers = func() []Indexer { return []Indexer{{Key: "ix", Impl: e.ix}, {Key: "ix2", Impl: second}} }
	rels, err := e.svc.SearchOne(ctx, 1, "ix2")
	if err != nil || len(rels) != 1 || rels[0].Title != better || e.ix.searches != 0 {
		t.Fatalf("%+v %v", rels, err)
	}
	if _, err := e.svc.SearchOne(ctx, 1, "nope"); !errors.Is(err, ErrNoIndexer) {
		t.Fatalf("%v", err)
	}
	second.err = errors.New("down")
	if _, err := e.svc.SearchOne(ctx, 1, "ix2"); err == nil || !strings.Contains(err.Error(), "down") {
		t.Fatalf("an indexer failure is the error: %v", err)
	}
}

func TestSearchOneHonoursTheQueryLimit(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Now = func() time.Time { return time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) }
	e.svc.d.Indexers = func() []Indexer {
		return []Indexer{{Key: "ix", Impl: e.ix, Limit: Limit{Queries: 1, Per: time.Hour}}}
	}
	if _, err := e.svc.SearchOne(ctx, 1, "ix"); err != nil {
		t.Fatal(err)
	}
	var le LimitError
	if _, err := e.svc.SearchOne(ctx, 1, "ix"); !errors.As(err, &le) || e.ix.searches != 1 {
		t.Fatalf("the second query is over the limit: %v", err)
	}
}

func TestGrabHintedOverride(t *testing.T) {
	e := newEnv(t)
	tooSmall := rel("Example.Movie.2021.1080p.WEB-DL.x264-TINY", 1e6, 10)
	exe := rel("Example.Movie.2021.1080p.WEB-DL.x264-BAD", 4e9, 10)
	exe.FileList = []string{"movie.mkv", "movie.exe"}
	if _, _, err := e.svc.GrabHinted(ctx, 1, tooSmall, HintGrab{Override: true}); !errors.Is(err, ErrNeedsConfirm) {
		t.Fatalf("confirm first: %v", err)
	}
	if _, _, err := e.svc.GrabHinted(ctx, 1, exe, HintGrab{Override: true, Confirm: true}); !errors.Is(err, ErrRefused) {
		t.Fatalf("never: %v", err)
	}
	down := &domain.Downgrade{From: "2160p", To: "1080p", By: "chatbot:phone"}
	g, d, err := e.svc.GrabHinted(ctx, 1, tooSmall, HintGrab{Override: true, Confirm: true, Replaces: 7, Downgrade: down, Held: "abc"})
	if err != nil || g.ID == 0 || len(e.q.grabs) != 1 {
		t.Fatalf("%v %+v", err, g)
	}
	r := e.q.grabs[0]
	if !r.Override || r.Origin != domain.OriginInteractive || r.Replaces != 7 || r.Decision.Downgrade != down || d.Decision.Downgrade != down ||
		r.Held != "abc" {
		t.Fatalf("an override is a grab by hand with its downgrade: %+v", r)
	}
	if _, _, err := e.svc.GrabHinted(ctx, 1, rel(good, 4e9, 10), HintGrab{Override: true}); err != nil {
		t.Fatal(err)
	}
	if r := e.q.grabs[1]; r.Override || r.Origin != domain.OriginAutomatic || r.Decision.Downgrade != nil {
		t.Fatalf("an accepted release needs no override: %+v", r)
	}
}
