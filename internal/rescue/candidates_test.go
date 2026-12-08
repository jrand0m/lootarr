// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

var (
	movie   = domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	ep1     = domain.ItemRef{Kind: domain.KindTV, ID: 11}
	ep2     = domain.ItemRef{Kind: domain.KindTV, ID: 12}
	ep3     = domain.ItemRef{Kind: domain.KindTV, ID: 13}
	movieU  = Unit{Kind: domain.KindMovie, MovieID: 1}
	l2160   = Level{Name: "2160p", Rank: 4}
	l1080   = Level{Name: "1080p", Rank: 3}
	rejectQ = domain.Reason{RuleID: ruleQuality, Category: domain.ReasonPreference, Message: "quality not allowed", Summary: "Quality not wanted"}
	inQueue = domain.Reason{RuleID: ruleQueueBetter, Category: domain.ReasonTemporary, Message: "queued"}
	tooBig  = domain.Reason{RuleID: "size.max", Category: domain.ReasonPreference, Message: "too large", Summary: "Too large: 14.2 GB, max 9.5 GB"}
	blocked = domain.Reason{RuleID: "history.blocklisted", Category: domain.ReasonSafety, Message: "blocklisted"}
	notBetr = domain.Reason{RuleID: "upgrade.not_better", Category: domain.ReasonPermanent, Message: "not an upgrade"}
)

// rel is a decided release: id, resolution, seeders, accepted when no reason.
func rel(id string, res, seeders int, refs []domain.ItemRef, reasons ...domain.Reason) automation.Decided {
	d := domain.Decision{ReleaseID: id, ItemRefs: refs, Accepted: len(reasons) == 0, Reasons: reasons, Resolution: res,
		Quality: fmt.Sprintf("WEBDL-%dp", res), RankKey: id, Override: domain.OverrideFor(reasons)}
	return automation.Decided{Release: domain.Release{ID: id, Title: "Dune " + id, Seeders: seeders, InfoHash: strings.ToUpper(id) + "HASH",
		Size: 4 << 30, Indexers: []domain.IndexerRef{{Key: "ixa"}}, PublishedAt: t0.Add(-72 * time.Hour)}, Decision: d}
}

func cands(ds ...automation.Decided) []Cand { return Cands(domain.KindMovie, ds, nil) }

func TestLevelOf(t *testing.T) {
	for res, want := range map[int]Level{2160: {"2160p", 4}, 4320: {"2160p", 4}, 1080: {"1080p", 3}, 720: {"720p", 2}, 576: {"SD", 1},
		480: {"SD", 1}, 0: {"unknown", 0}} {
		if got := LevelOf(domain.KindTV, domain.Decision{Resolution: res}); got != want {
			t.Errorf("%d: %+v", res, got)
		}
	}
	flac := LevelOf(domain.KindMusic, domain.Decision{Quality: "FLAC", Resolution: 2160})
	mp3 := LevelOf(domain.KindMusic, domain.Decision{Quality: "MP3-320"})
	if flac.Name != "FLAC" || mp3.Name != "MP3-320" || flac.Rank <= mp3.Rank || mp3.Rank == 0 {
		t.Fatalf("audio levels %+v %+v", flac, mp3)
	}
	for _, q := range []string{"Unknown audio", "nope"} {
		if got := LevelOf(domain.KindMusic, domain.Decision{Quality: q}); got != (Level{Name: "unknown"}) {
			t.Errorf("%s: %+v", q, got)
		}
	}
}

func TestSameShape(t *testing.T) {
	season := Unit{Kind: domain.KindTV, SeriesID: 1, Season: 1}
	episode := Unit{Kind: domain.KindTV, SeriesID: 1, Season: 1, EpisodeID: 11}
	album := Unit{Kind: domain.KindMusic, AlbumID: 5}
	a5 := domain.ItemRef{Kind: domain.KindMusic, ID: 5}
	for _, tc := range []struct {
		name        string
		u           Unit
		links, refs []domain.ItemRef
		want        bool
	}{
		{"movie", movieU, []domain.ItemRef{movie}, []domain.ItemRef{movie}, true},
		{"other movie", movieU, []domain.ItemRef{movie}, []domain.ItemRef{{Kind: domain.KindMovie, ID: 2}}, false},
		{"album", album, []domain.ItemRef{a5}, []domain.ItemRef{a5}, true},
		{"discography for an album", album, []domain.ItemRef{a5}, []domain.ItemRef{a5, {Kind: domain.KindMusic, ID: 6}}, false},
		{"episode", episode, []domain.ItemRef{ep1}, []domain.ItemRef{ep1}, true},
		{"pack for an episode", episode, []domain.ItemRef{ep1}, []domain.ItemRef{ep1, ep2}, false},
		{"season pack", season, []domain.ItemRef{ep1, ep2}, []domain.ItemRef{ep1, ep2, ep3}, true},
		{"pack missing an episode", season, []domain.ItemRef{ep1, ep2}, []domain.ItemRef{ep1, ep3}, false},
		{"single for a pack", season, []domain.ItemRef{ep1}, []domain.ItemRef{ep1}, false},
		{"nothing linked", movieU, nil, []domain.ItemRef{movie}, false},
	} {
		if got := SameShape(tc.u, tc.links, tc.refs); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestMoreSeedersPicksTheMostSeededAtTheSameLevelOrBetter(t *testing.T) {
	links := []domain.ItemRef{movie}
	cs := cands(rel("a", 2160, 0, links), rel("b", 2160, 12, links), rel("c", 2160, 140, links), rel("d", 1080, 400, links),
		rel("e", 2160, 900, links, tooBig), rel("f", 2160, 800, []domain.ItemRef{{Kind: domain.KindMovie, ID: 2}}),
		rel("g", 2160, 500, links, inQueue))
	got, ok := MoreSeeders(cs, movieU, links, l2160, 0)
	if !ok || got.Release.ID != "g" {
		t.Fatalf("held back only by the queue counts: %+v", got.Release)
	}
	got, ok = MoreSeeders(cs[:5], movieU, links, l2160, 0)
	if !ok || got.Release.ID != "c" {
		t.Fatalf("most seeded accepted 2160p: %+v", got.Release)
	}
	if _, ok := MoreSeeders(cs[:5], movieU, links, l2160, 140); ok {
		t.Fatal("more seeders than the current download only")
	}
	if got, ok := MoreSeeders(cs[:5], movieU, links, l1080, 0); !ok || got.Release.ID != "d" {
		t.Fatalf("better levels count too: %+v", got.Release)
	}
	if _, ok := MoreSeeders(cands(rel("z", 2160, 0, links)), movieU, links, l2160, -1); ok {
		t.Fatal("at least one seeder")
	}
	tie := cands(rel("m", 2160, 50, links), rel("n", 2160, 50, links))
	if got, _ := MoreSeeders(tie, movieU, links, l2160, 0); got.Release.ID != "n" {
		t.Fatalf("ties by rank: %s", got.Release.ID)
	}
	tie[1].Decision.RankKey = "m"
	if got, _ := MoreSeeders(tie, movieU, links, l2160, 0); got.Release.ID != "m" {
		t.Fatalf("a full tie keeps the first: %s", got.Release.ID)
	}
	if got, ok := MoreSeeders(cands(rel("one", 2160, 1, links)), movieU, links, l2160, -1); !ok || got.Release.ID != "one" {
		t.Fatalf("one seeder beats an unknown count: %+v", got.Release)
	}
}

func TestCoversNeedsLinks(t *testing.T) {
	if Covers(nil, []domain.ItemRef{movie}) {
		t.Fatal("no links cover nothing")
	}
}

func TestLowerNeedsASeeder(t *testing.T) {
	links := []domain.ItemRef{movie}
	got := Lower(cands(rel("none", 1080, 0, links, rejectQ), rel("one", 720, 1, links, rejectQ)), movieU, links, l2160)
	if len(got) != 1 || got[0].Cand.Release.ID != "one" || got[0].Seeders != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestALineWithoutIndexerOrReasons(t *testing.T) {
	d := rel("bare", 1080, 3, []domain.ItemRef{movie})
	d.Release.Indexers = nil
	d.Release.Title, d.Release.PublishedAt = strings.Repeat("y", MaxTitle), time.Time{}
	lines := Others(cands(d), []domain.ItemRef{movie}, t0)
	if len(lines) != 1 || lines[0].Indexer != "" || lines[0].MoreReasons != 0 || lines[0].Title != d.Release.Title || lines[0].AgeDays != 0 {
		t.Fatalf("%+v", lines)
	}
}

func TestPageCountsWholePages(t *testing.T) {
	for n, want := range map[int]int{PageSize - 1: 1, PageSize: 1, PageSize + 1: 2} {
		if _, _, pages := Page(make([]Line, n), 1); pages != want {
			t.Errorf("%d lines: %d pages", n, pages)
		}
	}
}

func TestCandsLeaveTriedOut(t *testing.T) {
	links := []domain.ItemRef{movie}
	cs := Cands(domain.KindMovie, []automation.Decided{rel("a", 2160, 5, links), rel("b", 2160, 5, links)}, []string{"ahash"})
	if len(cs) != 1 || cs[0].Release.ID != "b" || cs[0].Key != "bhash" || cs[0].Level != l2160 {
		t.Fatalf("%+v", cs)
	}
	noHash := domain.Release{Title: "Dune A"}
	if KeyOf(noHash) != "title:dune a" {
		t.Fatal(KeyOf(noHash))
	}
}

func TestLowerOffersQualityRejectionsOnlyBestLevelFirst(t *testing.T) {
	links := []domain.ItemRef{movie}
	cs := cands(rel("a", 1080, 400, links, rejectQ), rel("b", 1080, 90, links), rel("c", 720, 85, links, rejectQ, inQueue),
		rel("d", 480, 5, links, rejectQ), rel("e", 576, 50, links, rejectQ),
		rel("f", 1080, 999, links, rejectQ, tooBig), rel("g", 720, 999, links, blocked), rel("h", 720, 999, links, notBetr),
		rel("i", 2160, 999, links, rejectQ), rel("j", 720, 0, links, rejectQ), rel("k", 720, 999, []domain.ItemRef{ep1}, rejectQ))
	got := Lower(cs, movieU, links, l2160)
	var names []string
	for _, o := range got {
		names = append(names, fmt.Sprintf("%s:%d:%s", o.Level.Name, o.Seeders, o.Cand.Release.ID))
	}
	if want := []string{"1080p:400:a", "720p:85:c", "SD:50:e"}; !slices.Equal(names, want) {
		t.Fatalf("%v, want %v", names, want)
	}
	music := Cands(domain.KindMusic, []automation.Decided{rel("x", 0, 5, links)}, nil)
	if got := Lower(music, movieU, links, Level{Rank: 0}); len(got) != 0 {
		t.Fatalf("nothing below the bottom: %+v", got)
	}
	var many []automation.Decided
	for i, q := range []string{"MP3-128", "MP3-192", "MP3-256", "MP3-320", "AAC-320", "FLAC"} {
		d := rel(fmt.Sprint(i), 0, 5, links)
		d.Decision.Quality = q
		many = append(many, d)
	}
	top := Lower(Cands(domain.KindMusic, many, nil), movieU, links, Level{Name: "FLAC 24bit", Rank: 99})
	if len(top) != MaxOptions || top[0].Level.Name != "FLAC" {
		t.Fatalf("at most four, best first: %+v", top)
	}
}

func TestOthersOrderLinesAndPages(t *testing.T) {
	links := []domain.ItemRef{ep1, ep2}
	var ds []automation.Decided
	for i := range 5 {
		ds = append(ds, rel(fmt.Sprintf("ok%d", i), 1080, 10*i, links))
	}
	for i := range 18 {
		reasons := []domain.Reason{tooBig, rejectQ}
		if i%3 == 0 {
			reasons = []domain.Reason{blocked}
		}
		ds = append(ds, rel(fmt.Sprintf("no%02d", i), 720, 100+i, links[:1], reasons...))
	}
	ds[0].Release.Title = strings.Repeat("x", 300)
	lines := Others(Cands(domain.KindTV, ds, nil), links, t0)
	if len(lines) != 23 {
		t.Fatalf("%d lines", len(lines))
	}
	if lines[0].ReleaseID != "no17" || lines[0].Grab != GrabAllowed || lines[0].Reason != "Too large: 14.2 GB, max 9.5 GB" ||
		lines[0].MoreReasons != 1 || lines[0].CoversAll || lines[0].AgeDays != 3 || lines[0].Indexer != "ixa" || lines[0].Accepted {
		t.Fatalf("grabbable first, by seeders: %+v", lines[0])
	}
	last := lines[len(lines)-1]
	if last.Grab != GrabNever || last.Reason != "blocklisted" {
		t.Fatalf("never-grabbable last, message when no summary: %+v", last)
	}
	for _, l := range lines {
		if l.ReleaseID == "ok0" && (len([]rune(l.Title)) != MaxTitle || !strings.HasSuffix(l.Title, "…") || !l.CoversAll || !l.Accepted || l.Reason != "") {
			t.Fatalf("cut title, covers all: %+v", l)
		}
	}
	page, n, pages := Page(lines, 2)
	if len(page) != PageSize || n != 2 || pages != 5 || page[0] != lines[5] {
		t.Fatalf("page 2: %d %d %d", len(page), n, pages)
	}
	if page, n, _ := Page(lines, 9); n != 5 || len(page) != 3 {
		t.Fatalf("clamped to the last page: %d %d", n, len(page))
	}
	if page, n, pages := Page(nil, 0); n != 1 || pages != 1 || len(page) != 0 {
		t.Fatalf("empty list: %d %d", n, pages)
	}
	var many []automation.Decided
	for i := range 60 {
		many = append(many, rel(fmt.Sprint(i), 1080, i, links))
	}
	if got := Others(Cands(domain.KindTV, many, nil), links, t0); len(got) != MaxLines {
		t.Fatalf("cap %d", len(got))
	}
}

func TestModeOf(t *testing.T) {
	for _, tc := range []struct {
		d    domain.Decision
		want GrabMode
	}{
		{domain.Decision{Accepted: true}, GrabAllowed},
		{domain.Decision{Accepted: true, Override: domain.OverrideNever}, GrabAllowed},
		{domain.Decision{Reasons: []domain.Reason{blocked}}, GrabAllowed},
		{domain.Decision{Reasons: []domain.Reason{inQueue}, Override: domain.OverrideAllowed}, GrabAllowed},
		{domain.Decision{Reasons: []domain.Reason{tooBig}, Override: domain.OverrideAllowed}, GrabAllowed},
		{domain.Decision{Reasons: []domain.Reason{notBetr}, Override: domain.OverrideConfirm}, GrabConfirm},
		{domain.Decision{Reasons: []domain.Reason{blocked}, Override: domain.OverrideNever}, GrabNever},
	} {
		if got := ModeOf(tc.d); got != tc.want {
			t.Errorf("%+v: %s", tc.d.Reasons, got)
		}
	}
}
