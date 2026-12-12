// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/tv"
)

const pack720 = "Example.Show.S01-S02.720p.WEB-DL.x264-GRP"

// addAny adds the show with the Any profile, where 1080p ranks above the
// queued 720p pack, as on an instance that takes both.
func (e *env) addAny(t *testing.T) domain.Series {
	t.Helper()
	s, _, err := e.tv.Add(ctx, tv.AddRequest{TMDBID: 77, Monitor: "all", ProfileKey: "any"})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.OnEvent(ctx, domain.Event{Type: domain.EvItemAdded, Items: []domain.EventItem{s.EventItem()}})
	return s
}

// queuePack puts a live 720p pack in the queue that links the given episodes.
func (e *env) queuePack(t *testing.T, s domain.Series, codes ...string) {
	t.Helper()
	ids := e.episodeIDs(t, s)
	var items []domain.EventItem
	for _, c := range codes {
		items = append(items, domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindTV, ID: ids[c]}, Series: s.Title})
	}
	e.q.grabs = append(e.q.grabs, queue.GrabRequest{Kind: domain.KindTV, Items: items, Release: release(pack720),
		Decision: domain.Decision{Accepted: true, Quality: "WEBDL-720p"}})
}

// better1080p offers 1080p singles of every aired episode and 1080p season packs.
func (e *env) better1080p() {
	e.ix.bySeason[1] = []string{"Example.Show.S01.1080p.WEB-DL.x264-GRP"}
	e.ix.bySeason[2] = []string{"Example.Show.S02.1080p.WEB-DL.x264-GRP"}
	for _, c := range []string{"S01E01", "S01E02", "S01E03", "S01E04", "S02E01"} {
		e.ix.byEp["Example Show "+c] = []string{"Example.Show." + c + ".1080p.WEB-DL.x264-GRP"}
	}
}

var everyAired = []string{"S01E01", "S01E02", "S01E03", "S01E04", "S02E01"}

func TestPackInQueue_NoSearchGrabsAnEpisodeItCovers(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.queuePack(t, s, append(everyAired, "S02E02")...)
	e.better1080p()

	e.svc.SearchWanted(ctx, e.svc.Index().IDs())
	if got := e.q.titles(); !slices.Equal(got, []string{pack720}) {
		t.Fatalf("the backlog grabs nothing the pack covers: %v", got)
	}
	if due := e.svc.Unqueued(ctx, e.svc.Index().IDs()); len(due) != 0 {
		t.Fatalf("the backlog leaves episodes in the queue out: %v", due)
	}
	sum, err := e.svc.SearchSeries(ctx, s.ID, domain.OriginAutomatic)
	if err != nil || sum.InQueue != 5 || sum.Searches != 0 {
		t.Fatalf("series search counts the episodes in the queue: %+v %v", sum, err)
	}
	if sum, _ := e.svc.SearchSeason(ctx, s.ID, 1, domain.OriginAutomatic); sum.InQueue != 4 || sum.Searches != 0 {
		t.Fatalf("season search: %+v", sum)
	}
	if sum, _ := e.svc.SearchEpisode(ctx, e.episodeIDs(t, s)["S01E02"], domain.OriginAutomatic); sum.InQueue != 1 || sum.Searches != 0 {
		t.Fatalf("episode search: %+v", sum)
	}
	e.ix.feed = []string{"Example.Show.S01E03.1080p.WEB-DL.x264-GRP", "Example.Show.S02.1080p.WEB-DL.x264-GRP"}
	if err := e.svc.SyncRSS(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.q.titles(); !slices.Equal(got, []string{pack720}) {
		t.Fatalf("a better release is not grabbed while the pack is in the queue: %v", got)
	}
	if got := e.ix.texts(); len(got) != 0 {
		t.Fatalf("no indexer is asked for episodes in the queue: %q", got)
	}
}

func TestPackInQueue_OnlyItsEpisodesWait(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.queuePack(t, s, "S01E01", "S01E02", "S01E03")
	e.better1080p()
	ids := e.episodeIDs(t, s)

	if due := e.svc.Unqueued(ctx, e.svc.Index().IDs()); !slices.Equal(slices.Sorted(slices.Values(due)), []int64{ids["S01E04"], ids["S02E01"]}) {
		t.Fatalf("due %v", due)
	}
	sum, err := e.svc.SearchSeason(ctx, s.ID, 1, domain.OriginAutomatic)
	if err != nil || sum.Grabbed != "Example.Show.S01E04.1080p.WEB-DL.x264-GRP" || sum.InQueue != 3 {
		t.Fatalf("three episodes are in the queue, the fourth is searched alone: %+v %v (%q)", sum, err, e.ix.texts())
	}
	if got := e.ix.texts(); !slices.Equal(got, []string{"Example Show S01E04"}) {
		t.Fatalf("searches %q", got)
	}
}

func TestPackInQueue_InteractiveShowsWhyAndAPersonMayOverride(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.queuePack(t, s, everyAired...)
	e.better1080p()
	single := "Example.Show.S01E02.1080p.WEB-DL.x264-GRP"

	var rec emitter
	sum, err := e.svc.InteractiveEpisode(ctx, e.episodeIDs(t, s)["S01E02"], &rec)
	if err != nil || sum.Releases != 1 || sum.Accepted != 0 || len(sum.Rejections) != 1 {
		t.Fatalf("interactive %+v %v", sum, err)
	}
	if r := sum.Automation.Outcomes[single]; r.Status != automation.OutcomeDeclined {
		t.Fatalf("declined: %+v", sum.Automation)
	}
	d := e.svc.decideOne(ctx, mustScope(t, e, s.ID), release(single))
	if d.Decision.Accepted || d.Decision.Reasons[0].RuleID != "queue.in_queue" || d.Decision.Override != domain.OverrideAllowed {
		t.Fatalf("decision %+v", d.Decision)
	}
	if _, _, err := e.svc.GrabRelease(ctx, s.ID, single, false); err != nil || !e.q.grabs[len(e.q.grabs)-1].Override {
		t.Fatalf("a person may grab it anyway, as an override: %v", err)
	}
}

func TestPackInQueue_GoneReleasesItsEpisodes(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.queuePack(t, s, everyAired...)
	e.better1080p()
	e.q.grabs = nil // failed, removed or imported: no longer live
	sum, err := e.svc.SearchEpisode(ctx, e.episodeIDs(t, s)["S02E01"], domain.OriginAutomatic)
	if err != nil || sum.Grabbed != "Example.Show.S02E01.1080p.WEB-DL.x264-GRP" || sum.InQueue != 0 {
		t.Fatalf("%+v %v", sum, err)
	}
}

func TestGrabsOfSeveralEpisodesSupersedeTheSinglesTheyCover(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.better1080p()
	if _, err := e.svc.SearchSeason(ctx, s.ID, 1, domain.OriginAutomatic); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SearchEpisode(ctx, e.episodeIDs(t, s)["S02E01"], domain.OriginAutomatic); err != nil {
		t.Fatal(err)
	}
	if len(e.q.grabs) != 2 || !e.q.grabs[0].Supersede || e.q.grabs[1].Supersede {
		t.Fatalf("the pack supersedes, the single does not: %+v", e.q.grabs)
	}
}

func mustScope(t *testing.T, e *env, id int64) scope {
	t.Helper()
	sc, err := e.svc.scopeOf(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestSeasonWithNothingInTheQueueSearchesThePackFirst(t *testing.T) {
	e := newEnv(t)
	s := e.addAny(t)
	e.better1080p()
	sum, err := e.svc.SearchSeason(ctx, s.ID, 2, domain.OriginAutomatic)
	if err != nil || sum.Grabbed != "Example.Show.S02.1080p.WEB-DL.x264-GRP" || sum.InQueue != 0 {
		t.Fatalf("one wanted episode and none in the queue: the pack is still searched first: %+v %v", sum, err)
	}
	if got := e.ix.texts(); !slices.Equal(got, []string{"Example Show S02"}) {
		t.Fatalf("searches %q", got)
	}
}
