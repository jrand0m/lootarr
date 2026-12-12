// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// shelfCall is one question the keeper asked the shelf.
type shelfCall struct {
	kind  domain.MediaKind
	title string
	files []lifecycle.File
	items []domain.ItemRef
}

// fakeShelf answers by title; an unknown title matches nothing.
type fakeShelf struct {
	cov       map[string]lifecycle.Coverage
	calls     []shelfCall
	refreshed int
	refresh   error
}

func (f *fakeShelf) Cover(_ context.Context, kind domain.MediaKind, title string, files []lifecycle.File, items []domain.ItemRef) lifecycle.Coverage {
	f.calls = append(f.calls, shelfCall{kind, title, files, items})
	if c, ok := f.cov[title]; ok {
		return c
	}
	return lifecycle.Coverage{State: lifecycle.CoverUnmatched, Why: "the name matches no library item"}
}

func (f *fakeShelf) Refresh(context.Context) error { f.refreshed++; return f.refresh }

const coveredWhy = "the library has bluray-1080p, as good as webdl-720p"

func coveredAs(items ...string) lifecycle.Coverage {
	return lifecycle.Coverage{State: lifecycle.CoverCovered, Items: items, Why: coveredWhy}
}

// withShelf rebuilds the keeper with a shelf that covers the titles given.
func (e *env) withShelf(cov map[string]lifecycle.Coverage) *fakeShelf {
	sh := &fakeShelf{cov: cov}
	e.deps.Shelf = sh
	e.svc = New(e.deps)
	return sh
}

// skipped is a stopped movie torrent whose download the import skipped.
func (e *env) skipped(name string) (torrent, store.StoredDownload) {
	tr := e.movie(name, plugin.SeedStopped)
	return tr, e.download(tr, domain.StateImportBlocked, domain.KindMovie)
}

func TestASkippedRepeatLeavesWithItsFiles(t *testing.T) {
	e := newEnv(t)
	tr, d := e.skipped("M")
	sh := e.withShelf(map[string]lifecycle.Coverage{"M": coveredAs("Film (2001)")})
	lib := e.libraryState()
	e.sync()
	o := e.outcome(tr)
	if !slices.Equal(o.removed, []string{tr.hash + ":true"}) || len(o.kept) != 0 || o.cause != lifecycle.CauseRedundant {
		t.Fatalf("outcome %+v", o)
	}
	if after := e.libraryState(); after != lib {
		t.Fatalf("the library changed:\n%s\n→\n%s", lib, after)
	}
	want := shelfCall{domain.KindMovie, "M", []lifecycle.File{{Path: "M/m.mkv", Size: 3000}, {Path: "M/m.nfo", Size: 4}}, []domain.ItemRef{{Kind: domain.KindMovie, ID: 7}}}
	if len(sh.calls) != 1 || sh.calls[0].kind != want.kind || sh.calls[0].title != want.title ||
		!slices.Equal(sh.calls[0].files, want.files) || !slices.Equal(sh.calls[0].items, want.items) || sh.refreshed != 1 {
		t.Fatalf("shelf asked %+v (refreshed %d)", sh.calls, sh.refreshed)
	}
	ev := e.rec.Of(domain.EvDownloadRemoved)
	if len(ev) != 1 {
		t.Fatalf("history: %+v", ev)
	}
	data := ev[0].Data.(domain.DownloadEventData)
	if data.Cause != lifecycle.CauseRedundant || data.Reason != "repeat download of Film (2001): "+coveredWhy ||
		data.FilesRemoved != 2 || data.DownloadID != d.ID || ev[0].Actor != string(domain.ActorAutomation) {
		t.Fatalf("history: %+v", data)
	}
	if n := strings.Count(e.logs.String(), "torrent removed"); n != 1 || !strings.Contains(e.logs.String(), "cause=redundant") {
		t.Fatalf("one log line:\n%s", e.logs.String())
	}
	if got, _, _ := e.st.Queue().Download(e.ctx, d.ID); got.State != domain.StateRemoved {
		t.Fatalf("download: %s", got.State)
	}
	if e.record(tr).Magnet == "" {
		t.Fatal("the magnet stays in the archive")
	}
}

func TestARepeatKeepsTheFilesTheLibraryOrAnotherTorrentUses(t *testing.T) {
	e := newEnv(t)
	tr, d := e.skipped("M")
	e.hardlink("Film/film.mkv", d.ID, "M/m.mkv")
	other := e.addTorrent("Other", plugin.SeedActive, map[string]string{"M/m.nfo": "info", "M/o.mkv": content(10)})
	e.client.snaps[1].Category = "lan"
	e.withShelf(map[string]lifecycle.Coverage{"M": coveredAs("Film (2001)")})
	lib := e.libraryState()
	e.sync()
	o := e.outcome(tr)
	if !slices.Equal(o.removed, []string{tr.hash + ":false"}) || !slices.Equal(o.kept, []string{"M/m.mkv", "M/m.nfo"}) {
		t.Fatalf("the hard link and the other torrent's file stay: %+v", o)
	}
	if e.libraryState() != lib || !e.record(other).InClient {
		t.Fatal("the library and the other torrent are untouched")
	}
	data := e.rec.Of(domain.EvDownloadRemoved)[0].Data.(domain.DownloadEventData)
	if data.FilesKept != 2 || data.FilesRemoved != 0 {
		t.Fatalf("history: %+v", data)
	}
}

func TestAnUntrackedRepeatLeavesByItsName(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Show.S01E02.720p", plugin.SeedStopped, map[string]string{"S/e2.mkv": content(50)})
	e.client.snaps[0].Category = "tv"
	sh := e.withShelf(map[string]lifecycle.Coverage{"Show.S01E02.720p": coveredAs("Show S01E02")})
	e.sync()
	if !slices.Equal(e.client.removed, []string{tr.hash + ":true"}) || len(sh.calls) != 1 || sh.calls[0].items != nil ||
		sh.calls[0].kind != domain.KindTV {
		t.Fatalf("removed %v, asked %+v", e.client.removed, sh.calls)
	}
	evs := e.rec.Of(domain.EvTorrentRemoved)
	if len(evs) != 1 {
		t.Fatalf("history: %+v", evs)
	}
	data := evs[0].Data.(domain.TorrentEventData)
	if data.Cause != lifecycle.CauseRedundant || data.Reason != "repeat download of Show S01E02: "+coveredWhy || data.By != ByAutomation {
		t.Fatalf("history: %+v", data)
	}
	if e.record(tr).Removal == nil || e.record(tr).Removal.Cause != lifecycle.CauseRedundant {
		t.Fatalf("record: %+v", e.record(tr).Removal)
	}
}

func TestTorrentsTheRepeatRuleLeaves(t *testing.T) {
	rule := config.SeedRule{Tracker: "tracker.example", Time: 72 * time.Hour}
	for _, tc := range []struct {
		name  string
		setup func(e *env)
		asked bool // the shelf was asked
	}{
		{name: "the name matches nothing", asked: true, setup: func(e *env) { e.deps.Shelf.(*fakeShelf).cov = nil }},
		{name: "the library does not cover it", asked: true, setup: func(e *env) {
			e.deps.Shelf.(*fakeShelf).cov["M"] = lifecycle.Coverage{State: lifecycle.CoverNotCovered, Why: "better"}
		}},
		{name: "the tracker's seeding is not done", asked: true, setup: func(e *env) {
			e.cfg.SeedRules = []config.SeedRule{rule}
			e.client.snaps[0].SeedingTime = time.Hour
		}},
		{name: "a private torrent still seeding", asked: true, setup: func(e *env) {
			e.client.snaps[0].Private, e.client.snaps[0].SeedPhase = true, plugin.SeedActive
		}},
		{name: "the lan category", setup: func(e *env) { e.client.snaps[0].Category = "lan" }},
		{name: "a category lootarr files nothing under", setup: func(e *env) { e.client.snaps[0].Category = "radarr" }},
		{name: "repeat removal off", setup: func(e *env) {
			e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: true}}
		}},
		{name: "automatic removal off", setup: func(e *env) {
			e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {RemoveRedundant: true}}
		}},
		{name: "not finished", setup: func(e *env) { e.client.snaps[0].SeedPhase = plugin.SeedNone }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tr := e.addTorrent("M", plugin.SeedStopped, map[string]string{"M/m.mkv": content(30)})
			sh := e.withShelf(map[string]lifecycle.Coverage{"M": coveredAs("Film (2001)")})
			tc.setup(e)
			e.sync()
			if len(e.client.removed) != 0 || !e.exists(e.save+"/M/m.mkv") || e.record(tr).Removal != nil {
				t.Fatalf("removed %v", e.client.removed)
			}
			if asked := len(sh.calls) > 0; asked != tc.asked {
				t.Fatalf("shelf asked %v, want %v", sh.calls, tc.asked)
			}
		})
	}
}

func TestATrackerRuleOnceMetLetsTheRepeatGo(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(30)})
	e.cfg.SeedRules = []config.SeedRule{{Tracker: "tracker.example", Ratio: 1}}
	e.client.snaps[0].Ratio = 1.2
	e.withShelf(map[string]lifecycle.Coverage{"M": coveredAs("Film (2001)")})
	e.sync()
	if !slices.Equal(e.client.removed, []string{tr.hash + ":true"}) {
		t.Fatalf("removed %v", e.client.removed)
	}
}

func TestWithoutAShelfNothingIsARepeat(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.skipped("M")
	e.sync()
	if len(e.client.removed) != 0 || e.record(tr).Removal != nil {
		t.Fatalf("removed %v", e.client.removed)
	}
}

func TestABlockedImportRunsTheSync(t *testing.T) {
	e := newEnv(t)
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvImportBlocked})
	if !Events(domain.EvImportBlocked) || !slices.Equal(e.jobs.ran, []string{SyncJob}) {
		t.Fatalf("ran %v", e.jobs.ran)
	}
}

func TestTheRepeatReport(t *testing.T) {
	e := newEnv(t)
	gone, _ := e.skipped("Gone")
	e.addTorrent("Waiting", plugin.SeedActive, map[string]string{"W/w.mkv": content(20)})
	e.client.snaps[1].Private = true
	e.addTorrent("Unknown", plugin.SeedStopped, map[string]string{"U/u.mkv": content(20)})
	e.addTorrent("Better", plugin.SeedStopped, map[string]string{"B/b.mkv": content(20)})
	e.addTorrent("Shared", plugin.SeedStopped, map[string]string{"L/l.mkv": content(20)})
	e.client.snaps[4].Category = "lan"
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: true}}
	sh := e.withShelf(map[string]lifecycle.Coverage{"Gone": coveredAs("Film (2001)"), "Waiting": coveredAs("Other (2002)"),
		"Better": {State: lifecycle.CoverNotCovered, Why: "better"}})
	e.sync()
	if len(e.client.removed) != 0 {
		t.Fatalf("switched off: removed %v", e.client.removed)
	}
	rep, err := e.svc.Repeats(e.ctx, "")
	must(t, err)
	groups := map[string]lifecycle.RepeatGroup{}
	for _, x := range rep.Torrents {
		groups[x.Name] = x.Group
	}
	want := map[string]lifecycle.RepeatGroup{"Gone": lifecycle.RepeatRemove, "Waiting": lifecycle.RepeatWaiting,
		"Unknown": lifecycle.RepeatAssign, "Better": lifecycle.RepeatKept}
	if len(groups) != len(want) || !slices.Equal(rep.Clients, []RepeatClient{{Client: "qb", Automatic: false}}) {
		t.Fatalf("%+v", rep)
	}
	for name, g := range want {
		if groups[name] != g {
			t.Errorf("%s: %q, want %q", name, groups[name], g)
		}
	}
	if rep.Totals[lifecycle.RepeatRemove] != (RepeatTotal{Count: 1, Size: 100}) || rep.Totals[lifecycle.RepeatAssign].Count != 1 {
		t.Fatalf("totals %+v", rep.Totals)
	}
	first := rep.Torrents[slices.IndexFunc(rep.Torrents, func(x RepeatEntry) bool { return x.Name == "Gone" })]
	if !first.Grabbed || first.Delete != 2 || first.Keep != 0 || first.Reason != "repeat download of Film (2001): "+coveredWhy ||
		!slices.Equal(first.Items, []string{"Film (2001)"}) || first.Client != "qb" || first.Phase != lifecycle.PhaseStopped {
		t.Fatalf("entry %+v", first)
	}
	if other, _ := e.svc.Repeats(e.ctx, "nope"); len(other.Torrents) != 0 || len(other.Clients) != 0 {
		t.Fatalf("another client: %+v", other)
	}
	if len(e.client.removed) != 0 || e.record(gone).Removal != nil || sh.refreshed < 2 {
		t.Fatalf("the report changes nothing: %v (refreshed %d)", e.client.removed, sh.refreshed)
	}
	run(t, e.serve(), []step{{"GET", "/api/v1/torrents/redundant?client=qb", "", 200, `"group":"remove"`, ""},
		{"GET", "/api/v1/torrents/redundant", "", 200, `"needs-assignment":{"count":1`, ""}})
}

func TestTheRepeatReportFailsOnAStoreError(t *testing.T) {
	e := newEnv(t)
	e.withShelf(nil)
	must(t, e.st.Close())
	if _, err := e.svc.Repeats(e.ctx, ""); err == nil {
		t.Fatal("a closed store fails the report")
	}
	run(t, e.serve(), []step{{"GET", "/api/v1/torrents/redundant", "", 500, "", ""}})
}

func TestKindCategoriesFollowTheClient(t *testing.T) {
	got := kindCategories(queue.Downloader{Key: "qb", Impl: &plainClient{}})
	want := map[string]domain.MediaKind{"movies": domain.KindMovie, "tv": domain.KindTV, "music": domain.KindMusic}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%v", got)
		}
	}
}
