// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rotator"
)

var (
	ep1 = domain.ItemRef{Kind: domain.KindTV, ID: 71}
	ep2 = domain.ItemRef{Kind: domain.KindTV, ID: 72}
)

// listed starves download 1 down to the list.
func listed(t *testing.T, found ...automation.Decided) *env {
	t.Helper()
	e := newEnv(t)
	e.k.found = found
	e.starve()
	if p := e.priority(1); p.Step == rescue.StepAsked {
		if _, err := e.svc.Answer(context.Background(), 1, AnswerOthers, "", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if p := e.priority(1); p.Step != rescue.StepListed {
		t.Fatalf("step = %s", p.Step)
	}
	return e
}

func TestReleasesPagesTheList(t *testing.T) {
	var found []automation.Decided
	for i, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		found = append(found, decided(id, 1080, 10*i+1, tooSmall))
	}
	found = append(found, decided("u", 2160, 0, unsafe))
	e := listed(t, found...)
	ctx := context.Background()
	pg, err := e.svc.Releases(ctx, 1, 1, "")
	if err != nil || pg.Total != 8 || pg.Pages != 2 || pg.Page != 1 || len(pg.Lines) != rescue.PageSize || pg.Wider {
		t.Fatalf("page = %+v %v", pg, err)
	}
	if pg.Lines[0].ReleaseID != "g" || pg.SearchedAt == nil || !pg.SearchedAt.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("lines = %+v", pg.Lines)
	}
	pg, _ = e.svc.Releases(ctx, 1, 2, "")
	if len(pg.Lines) != 3 || pg.Lines[2].ReleaseID != "u" || pg.Lines[2].Grab != rescue.GrabNever {
		t.Fatalf("page 2 = %+v", pg.Lines)
	}
	if _, err := e.svc.Releases(ctx, 42, 1, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestReleasesSearchAgainWithinTheBudget(t *testing.T) {
	e := listed(t, decided("a", 1080, 5, tooSmall))
	ctx := context.Background()
	if len(e.k.searches) != 1 {
		t.Fatalf("searches = %v", e.k.searches)
	}
	e.k.found = append(e.k.found, decided("n", 1080, 50, tooSmall))
	e.now = e.now.Add(rescue.DefaultBudget.PerItem)
	pg, err := e.svc.Releases(ctx, 1, 1, SearchAgain)
	if err != nil || pg.Total != 2 || !pg.SearchedAt.Equal(e.now) {
		t.Fatalf("again = %+v %v", pg, err)
	}
	if last := e.k.searches[len(e.k.searches)-1]; !last.fresh || last.unit.MovieID != 1 {
		t.Fatalf("search = %+v", last)
	}
	var be BudgetError
	if _, err := e.svc.Releases(ctx, 1, 1, SearchAgain); !errors.As(err, &be) || !be.RetryAt.Equal(e.now.Add(rescue.DefaultBudget.PerItem)) {
		t.Fatalf("budget: %v", err)
	}
	n := len(e.k.searches)
	if _, err := e.svc.Releases(ctx, 1, 1, SearchWider); err != nil || len(e.k.searches) != n {
		t.Fatalf("a movie has nothing wider: %v %v", err, e.k.searches)
	}
	e.k.err = errBoom
	e.now = e.now.Add(time.Hour)
	if _, err := e.svc.Releases(ctx, 1, 1, SearchAgain); !errors.Is(err, errBoom) {
		t.Fatalf("search error: %v", err)
	}
}

// episodes is a prioritised episode with a season pack found wider.
func episodes(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.k.unit = rescue.Unit{Kind: domain.KindTV, SeriesID: 7, Season: 1, EpisodeID: 71}
	d := e.q.add(1, "Show.S01E01.1080p", l1080, ep1)
	d.Kind = domain.KindTV
	e.q.dls[1] = d
	e.running(1, 0, 0)
	ep := decided("e1", 720, 4, tooSmall)
	ep.Decision.ItemRefs = []domain.ItemRef{ep1}
	e.k.found = []automation.Decided{ep}
	pack := decided("pack", 1080, 300)
	pack.Decision.ItemRefs = []domain.ItemRef{ep1, ep2}
	part := decided("e2", 1080, 80)
	part.Decision.ItemRefs = []domain.ItemRef{ep2}
	e.k.wider = []automation.Decided{pack, part}
	e.prioritise(1)
	e.minutes(10, 0)
	return e
}

func TestWiderSearchListsSeasonReleases(t *testing.T) {
	e := episodes(t)
	ctx := context.Background()
	if p := e.priority(1); p.Step != rescue.StepListed {
		t.Fatalf("step = %s", p.Step)
	}
	pg, err := e.svc.Releases(ctx, 1, 1, SearchWider)
	if err != nil || !pg.Wider || pg.Total != 3 {
		t.Fatalf("wider = %+v %v", pg, err)
	}
	last := e.k.searches[len(e.k.searches)-1]
	if last.fresh {
		t.Fatal("asked anew beyond the budget")
	}
	e.now = e.now.Add(rescue.DefaultBudget.PerItem)
	if pg, err = e.svc.Releases(ctx, 1, 1, SearchWider); err != nil || pg.Total != 3 || !pg.SearchedAt.Equal(e.now) {
		t.Fatalf("wider anew = %+v %v", pg, err)
	}
	season := search{unit: rescue.Unit{Kind: domain.KindTV, SeriesID: 7, Season: 1}, fresh: true}
	if !slices.ContainsFunc(e.k.searches, func(x search) bool { return reflect.DeepEqual(x, season) }) {
		t.Fatalf("searches = %+v", e.k.searches)
	}
	if !pg.Lines[0].CoversAll || pg.Lines[0].ReleaseID != "pack" || pg.Lines[1].CoversAll {
		t.Fatalf("lines = %+v", pg.Lines)
	}

	got, err := e.svc.GrabRelease(ctx, 1, "pack", false, "chatbot:phone")
	if err != nil || got.Switched == nil || got.Switched.To.Seeders != 300 || got.Added != nil {
		t.Fatalf("pack = %+v %v", got, err)
	}
	if h := e.k.grabs[len(e.k.grabs)-1]; h.Replaces != 1 || h.Downgrade != nil || !h.Override || !h.Confirm {
		t.Fatalf("hint = %+v", h)
	}
	p := e.priority(1)
	if p.DownloadID != 2 || p.ListedAt != (time.Time{}) || p.Step != rescue.StepListed {
		t.Fatalf("priority = %+v", p)
	}
	e.now = e.now.Add(rescue.ListExpiry)
	e.minutes(1, 0)
	if len(e.svc.prios) != 1 {
		t.Fatal("a picked list expired")
	}
}

func TestGrabbingPartOfTheDownloadPrioritisesItBeside(t *testing.T) {
	e := episodes(t)
	ctx := context.Background()
	if _, err := e.svc.Releases(ctx, 1, 1, SearchWider); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.GrabRelease(ctx, 1, "e2", false, "chatbot:phone")
	if err != nil || got.Added == nil || got.Switched != nil || got.Added.DownloadID != 2 {
		t.Fatalf("part = %+v %v", got, err)
	}
	if h := e.k.grabs[0]; h.Replaces != 0 || h.Downloader != "qb" || !h.Override || !h.Confirm {
		t.Fatalf("hint = %+v", h)
	}
	if len(e.svc.prios) != 2 || e.priority(1).DownloadID != 1 || len(e.svc.groups) != 0 {
		t.Fatalf("prios = %+v groups %v", e.svc.prios, e.svc.groups)
	}
	e.max = 2
	var le LimitError
	if _, err := e.svc.GrabRelease(ctx, 1, "pack", false, "x"); err != nil {
		t.Fatalf("a replacement needs no room: %v", err)
	}
	e.k.wider = append(e.k.wider, func() automation.Decided {
		d := decided("e3", 1080, 9)
		d.Decision.ItemRefs = []domain.ItemRef{ep2}
		return d
	}())
	_, _ = e.svc.Releases(ctx, 1, 1, SearchWider)
	if _, err := e.svc.GrabRelease(ctx, 1, "e3", false, "x"); !errors.As(err, &le) {
		t.Fatalf("limit: %v", err)
	}
}

func TestGrabReleaseModes(t *testing.T) {
	e := listed(t, decided("ok", 1080, 5, qualityQ), decided("small", 1080, 9, tooSmall), decided("bad", 1080, 99, unsafe))
	ctx := context.Background()
	var re RefusedError
	if _, err := e.svc.GrabRelease(ctx, 1, "bad", true, "x"); !errors.As(err, &re) || re.Reason != "dangerous payload" {
		t.Fatalf("never: %v", err)
	}
	var ce ConfirmError
	if _, err := e.svc.GrabRelease(ctx, 1, "small", false, "x"); !errors.As(err, &ce) || ce.Summary != "Too small" {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := e.svc.GrabRelease(ctx, 1, "nope", true, "x"); !errors.Is(err, ErrUnknownRelease) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := e.svc.GrabRelease(ctx, 9, "small", true, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no priority: %v", err)
	}
	if len(e.k.grabs) != 0 {
		t.Fatalf("grabbed %v", e.k.grabRels)
	}
	e.k.grabErr["small"] = errBoom
	if _, err := e.svc.GrabRelease(ctx, 1, "small", true, "x"); !errors.Is(err, errBoom) {
		t.Fatalf("grab error: %v", err)
	}
	if p := e.priority(1); p.Pending != nil {
		t.Fatalf("a failed grab stayed pending: %+v", p.Pending)
	}
	got, err := e.svc.GrabRelease(ctx, 1, "ok", false, "chatbot:phone")
	if err != nil || got.Switched == nil || got.Switched.To.Level != "1080p" || got.Switched.From.Level != "2160p" {
		t.Fatalf("allowed = %+v %v", got, err)
	}
	if sw := e.rec.Of(domain.EvPrioritySwitched); len(sw) != 1 || sw[0].Actor != "chatbot:phone" {
		t.Fatalf("switched = %+v", sw)
	}
}

func TestFirstReason(t *testing.T) {
	if firstReason(domain.Decision{}) != "" {
		t.Fatal("no reason")
	}
	d := domain.Decision{Reasons: []domain.Reason{{Message: "m"}, {Message: "n", Summary: "s"}}}
	if firstReason(d) != "m" {
		t.Fatal("message without summary")
	}
}

func TestListCardsAndDownloads(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for id := int64(1); id <= 8; id++ {
		e.q.add(id, "Movie."+itoa(id), l1080, domain.ItemRef{Kind: domain.KindMovie, ID: id})
	}
	d := e.q.dls[8]
	d.Protocol, d.Title = domain.ProtoUsenet, "Usenet.8"
	e.q.dls[8] = d
	d = e.q.dls[3]
	d.Seeders, d.Progress, d.Speed = 4, 0.5, 1000
	e.q.dls[3] = d
	e.mv.seen[3] = rotator.Seen{Found: true, Live: rotation.Live{Seeders: 4, QueuePos: 2}}
	e.prioritise(1)

	l, err := e.svc.List(ctx, ListRequest{Downloads: true, Page: 1})
	if err != nil || l.Max != 3 || len(l.Priorities) != 1 || l.Total != 6 || len(l.Downloads) != 5 || l.Downloads[0].DownloadID != 2 {
		t.Fatalf("list = %+v %v", l, err)
	}
	if l.Downloads[1].Seeders.Connected != 4 || l.Downloads[1].Progress != 0.5 || l.Downloads[1].Speed != 1000 {
		t.Fatalf("row = %+v", l.Downloads[1])
	}
	l, _ = e.svc.List(ctx, ListRequest{Downloads: true, Page: 2})
	if len(l.Downloads) != 1 || l.Downloads[0].DownloadID != 7 {
		t.Fatalf("page 2 = %+v", l.Downloads)
	}
	l, _ = e.svc.List(ctx, ListRequest{Downloads: true, Query: "MOVIE.5"})
	if l.Total != 1 || l.Downloads[0].DownloadID != 5 || l.Query != "MOVIE.5" {
		t.Fatalf("query = %+v", l)
	}
	l, _ = e.svc.List(ctx, ListRequest{Downloads: true, Page: 9})
	if len(l.Downloads) != 0 || l.Total != 6 {
		t.Fatalf("past the end = %+v", l)
	}

	l, err = e.svc.List(ctx, ListRequest{DownloadID: 3})
	if err != nil || l.Download == nil || l.Download.ID != 0 || l.Download.Seeders.Connected != 4 || !l.Eligible.OK ||
		l.Download.QueuePosition != 2 || l.Downloads != nil {
		t.Fatalf("card = %+v %+v %v", l.Download, l.Eligible, err)
	}
	l, _ = e.svc.List(ctx, ListRequest{DownloadID: 8})
	if l.Eligible.OK || l.Eligible.Reason != rescue.NotTorrent {
		t.Fatalf("usenet card = %+v", l.Eligible)
	}
	l, _ = e.svc.List(ctx, ListRequest{DownloadID: 1})
	if l.Download.ID == 0 || !l.Eligible.OK {
		t.Fatalf("prioritised card = %+v", l.Download)
	}
	if _, err := e.svc.List(ctx, ListRequest{DownloadID: 99}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
	e.q.err = errBoom
	if _, err := e.svc.List(ctx, ListRequest{Downloads: true}); !errors.Is(err, errBoom) {
		t.Fatalf("queue error: %v", err)
	}
	if _, err := e.svc.List(ctx, ListRequest{DownloadID: 2}); !errors.Is(err, errBoom) {
		t.Fatalf("card error: %v", err)
	}
}
