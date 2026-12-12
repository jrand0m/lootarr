// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
)

// manual turns automatic removal off, so only the cleanup removes.
func (e *env) manual() {
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: false}}
}

// stalled lists a torrent stuck before it finished.
func (e *env) stalled(name string, files map[string]string) torrent {
	tr := e.addTorrent(name, plugin.SeedNone, files)
	e.client.snaps[len(e.client.snaps)-1].State = domain.StateStalled
	return tr
}

func (e *env) view(check bool) CleanupView {
	e.t.Helper()
	v, err := e.svc.Cleanup(e.ctx, "qb", check)
	must(e.t, err)
	return v
}

func groupOf(v CleanupView, k lifecycle.GroupKey) lifecycle.Group {
	for _, g := range v.Groups {
		if g.Key == k {
			return g
		}
	}
	return lifecycle.Group{}
}

func names(g lifecycle.Group) []string {
	out := []string{}
	for _, m := range g.Members {
		out = append(out, m.Name)
	}
	return out
}

// mixed lists one torrent for each group, one kept seeding and one held.
func (e *env) mixed() {
	e.t.Helper()
	e.manual()
	e.season() // imported and stopped
	failed := e.addTorrent("Failed", plugin.SeedNone, map[string]string{"Failed/f.mkv": content(5001), "Failed/f.nfo": "n"})
	e.download(failed, domain.StateFailed, domain.KindMovie)
	e.stalled("Stuck", map[string]string{"Stuck/a.mkv": content(5002), "Stuck/b.mkv": content(5003)})
	e.hardlink("Stuck/a.mkv", 0, "Stuck/a.mkv")
	e.addTorrent("Hand", plugin.SeedStopped, map[string]string{"Hand/h.mkv": content(5004), "Hand/h.nfo": "n"})
	e.hardlink("Hand/h.mkv", 0, "Hand/h.mkv")
	e.addTorrent("Only", plugin.SeedStopped, map[string]string{"Only/o.mkv": content(5005)})
	e.addTorrent("Lan", plugin.SeedStopped, map[string]string{"Lan/l.mkv": content(5006)})
	e.client.snaps[len(e.client.snaps)-1].Category = "lan"
	held := e.addTorrent("Held", plugin.SeedStopped, map[string]string{"Held/x.mkv": content(5007)})
	d := e.download(held, domain.StateImported, domain.KindMovie)
	d.Held = true
	must(e.t, e.st.Queue().Save(e.ctx, d))
	e.sync()
}

func TestTheCleanupGroupsWhatTheClientListsNow(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	gone := e.addTorrent("Gone", plugin.SeedStopped, map[string]string{"Gone/g.mkv": content(5008)})
	e.sync()
	e.client.snaps = slices.DeleteFunc(e.client.snaps, func(s plugin.Snapshot) bool { return s.DownloadID == gone.hash })

	v := e.view(false)
	if v.Client != "qb" || !v.CheckedAt.Equal(t0) || v.Excluded.KeepSeeding != 1 || v.Excluded.Held != 1 || len(v.Groups) != 4 {
		t.Fatalf("view: %+v", v)
	}
	if v.Checking != 5 { // the sync with automatic removal off checked nothing
		t.Fatalf("checking: %d %+v", v.Checking, v.Groups)
	}
	for k, want := range map[lifecycle.GroupKey][]string{lifecycle.GroupImportedStopped: {"S"},
		lifecycle.GroupGivenUp: {"Failed"}, lifecycle.GroupStuckUntracked: {"Stuck"},
		lifecycle.GroupFinishedUntracked: {"Hand", "Only"}} {
		if got := names(groupOf(v, k)); !slices.Equal(got, want) {
			t.Errorf("%s: %v", k, got)
		}
	}
	if g := groupOf(v, lifecycle.GroupImportedStopped); g.Removable != 0 || g.Members[0].Why != "checking files" {
		t.Fatalf("unchecked: %+v", g)
	}

	v = e.view(true)
	if v.Checking != 0 {
		t.Fatalf("checked: %d", v.Checking)
	}
	for k, want := range map[lifecycle.GroupKey]int{lifecycle.GroupImportedStopped: 1, lifecycle.GroupGivenUp: 1,
		lifecycle.GroupStuckUntracked: 1, lifecycle.GroupFinishedUntracked: 1} {
		if g := groupOf(v, k); g.Removable != want {
			t.Errorf("%s removable %d: %+v", k, g.Removable, g.Members)
		}
	}
	if m := groupOf(v, lifecycle.GroupStuckUntracked).Members[0]; m.Delete != 1 || m.Keep != 1 {
		t.Fatalf("stuck: %+v", m)
	}
	if g := groupOf(v, lifecycle.GroupFinishedUntracked); g.Members[1].Why != "only copy: the library does not hold these files" {
		t.Fatalf("only copy: %+v", g.Members[1])
	}
	if v := e.view(false); v.Checking != 0 {
		t.Fatalf("the verdicts are cached: %d", v.Checking)
	}
}

func TestTheCleanupNeedsAReachableClient(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.Cleanup(e.ctx, "other", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unknown client: %v", err)
	}
	e.plain = true
	if _, err := e.svc.Cleanup(e.ctx, "qb", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a client that cannot report its torrents: %v", err)
	}
	e.plain = false
	e.client.listErr = errBoom
	if _, err := e.svc.Cleanup(e.ctx, "qb", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable: %v", err)
	}
	if _, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupGivenUp, 0, nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable: %v", err)
	}
	if _, err := e.svc.ConfirmCleanup(e.ctx, "qb", "everything", 0, nil); err != ErrUnknownGroup {
		t.Fatalf("unknown group: %v", err)
	}
}

func TestAChangedGroupRemovesNothing(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	e.view(true)
	_, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 2, nil)
	var changed CleanupChanged
	if !errors.As(err, &changed) || changed.Removable != 1 || !strings.Contains(err.Error(), "1") {
		t.Fatalf("changed: %v", err)
	}
	if len(e.client.removed) != 0 || len(e.q.untracked) != 0 {
		t.Fatalf("removed: %v %v", e.client.removed, e.q.untracked)
	}
}

func TestConfirmingAGroupRemovesItsRemovableTorrents(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	e.view(true)
	lib := e.libraryState()
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupImportedStopped, 1, nil)
	if err != nil || res.Removed != 1 || res.Kept != 0 || res.Failed != 0 || len(res.Results) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	want := CleanupOutcome{TorrentID: res.Results[0].TorrentID, Name: "S", Outcome: OutcomeRemovedKeptFiles, FilesRemoved: 2, FilesKept: 1}
	if res.Results[0] != want {
		t.Fatalf("outcome: %+v", res.Results[0])
	}
	if e.libraryState() != lib {
		t.Fatal("the library is never touched")
	}
	ev := e.rec.Of(domain.EvDownloadRemoved)
	if len(ev) != 1 || ev[0].Actor != string(domain.ActorUser) || ev[0].Data.(domain.DownloadEventData).Cause != lifecycle.CauseCleanup {
		t.Fatalf("history: %+v", ev)
	}
	if !strings.Contains(e.logs.String(), "torrent cleanup confirmed") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

func TestAStuckTorrentLootarrDidNotGrabLosesAllButTheLibrarysFiles(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	e.sync()
	e.sync()
	if len(e.client.removed) != 0 {
		t.Fatalf("the sync never removes a torrent lootarr did not grab: %v", e.client.removed)
	}
	stuck := e.view(true)
	if groupOf(stuck, lifecycle.GroupStuckUntracked).Removable != 1 {
		t.Fatal(stuck)
	}
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupStuckUntracked, 1, nil)
	if err != nil || res.Removed != 1 || res.Results[0].Outcome != OutcomeRemovedKeptFiles || res.Results[0].FilesRemoved != 1 ||
		res.Results[0].FilesKept != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if !e.exists(e.save+"/Stuck/a.mkv") || e.exists(e.save+"/Stuck/b.mkv") {
		t.Fatal("the shared file stays, the unfinished one goes")
	}
	tr := e.record(torrent{name: "Stuck", hash: hashOf("Stuck")})
	if tr.InClient || tr.Removal == nil || tr.Removal.Cause != lifecycle.CauseCleanup || tr.Removal.By != ByUser {
		t.Fatalf("record: %+v %+v", tr, tr.Removal)
	}
	if evs := e.rec.Of(domain.EvTorrentRemoved); len(evs) != 1 || evs[0].Actor != ByUser {
		t.Fatalf("history: %+v", evs)
	}
}

func TestOnlyLimitsTheConfirmationToTheListedTorrents(t *testing.T) {
	e := newEnv(t)
	e.manual()
	a := e.addTorrent("A", plugin.SeedStopped, map[string]string{"A/a.mkv": content(5101)})
	b := e.addTorrent("B", plugin.SeedStopped, map[string]string{"B/b.mkv": content(5102)})
	e.hardlink("A/a.mkv", 0, "A/a.mkv")
	e.hardlink("B/b.mkv", 0, "B/b.mkv")
	e.sync()
	e.view(true)
	idA := e.record(a).ID
	if _, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 2, []int64{idA}); err == nil {
		t.Fatal("expect counts the listed torrents only")
	}
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 1, []int64{idA, 999})
	if err != nil || res.Removed != 1 || res.Results[0].TorrentID != idA || res.Results[0].Outcome != OutcomeRemovedKeptFiles {
		t.Fatalf("%+v %v", res, err)
	}
	if !e.record(b).InClient || e.record(a).InClient {
		t.Fatal("only A goes")
	}
}

func TestATorrentWithoutAMagnetIsKept(t *testing.T) {
	e := newEnv(t)
	e.manual()
	tr := e.addTorrent("A", plugin.SeedStopped, map[string]string{"A/a.mkv": content(5101)})
	e.hardlink("A/a.mkv", 0, "A/a.mkv")
	e.client.snaps[0].Magnet = ""
	e.sync()
	e.view(true)
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 1, nil)
	if err != nil || res.Kept != 1 || res.Results[0].Outcome != OutcomeKept || !strings.Contains(res.Results[0].Why, "magnet") {
		t.Fatalf("%+v %v", res, err)
	}
	if !e.record(tr).InClient || len(e.q.untracked) != 0 {
		t.Fatal("kept")
	}
}

func TestTheMissingMagnetAndMetadataAreStoredFirst(t *testing.T) {
	e := newEnv(t)
	e.manual()
	tr := e.addTorrent("A", plugin.SeedStopped, map[string]string{"A/a.mkv": content(5101)})
	e.hardlink("A/a.mkv", 0, "A/a.mkv")
	magnet := e.client.snaps[0].Magnet
	e.client.snaps[0].Magnet = ""
	e.sync()
	must(t, e.st.Torrents().SetMetadataState(e.ctx, e.record(tr).ID, "none"))
	e.client.snaps[0].Magnet = magnet // the client reports it now
	e.view(true)
	if rec := e.record(tr); rec.Metadata != "none" || rec.Magnet != "" || len(e.client.exported) != 1 {
		t.Fatalf("viewing stores nothing: %+v", rec)
	}
	var stored bool
	e.client.onRemove = func(string, bool) {
		rec := e.record(tr)
		stored = rec.Metadata == "stored" && rec.Magnet == magnet && len(e.client.exported) == 2
	}
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 1, nil)
	if err != nil || res.Removed != 1 || !stored {
		t.Fatalf("%+v %v stored %v", res, err, stored)
	}
}

func TestATorrentWhoseFilesAreNotKnownIsKept(t *testing.T) {
	e := newEnv(t)
	e.manual()
	tr := e.addTorrent("A", plugin.SeedStopped, map[string]string{"A/a.mkv": content(5101)})
	e.hardlink("A/a.mkv", 0, "A/a.mkv")
	e.sync()
	e.view(true)
	must(t, e.st.Torrents().SetFiles(e.ctx, e.record(tr).ID, nil))
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupFinishedUntracked, 1, nil)
	if err != nil || res.Kept != 1 || res.Results[0].Why != "its files are not known yet" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestAFailingRemovalIsReportedAndARefusedOneKept(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	e.view(true)
	e.q.removeErr = errBoom
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupGivenUp, 1, nil)
	if err != nil || res.Failed != 1 || res.Results[0].Outcome != OutcomeFailed || res.Results[0].Why != "boom" {
		t.Fatalf("%+v %v", res, err)
	}
	e.q.removeErr = queue.ErrHeld
	res, err = e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupGivenUp, 1, nil)
	if err != nil || res.Kept != 1 || res.Results[0].Outcome != OutcomeKept || res.Results[0].Why == "" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestADownloadRemovedWhileItsTorrentStaysIsGivenUp(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Left", plugin.SeedActive, map[string]string{"Left/a.mkv": content(5101)})
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	// the queue removed the download while the client was not reachable
	d.State = domain.StateRemoved
	must(t, e.st.Queue().Save(e.ctx, d))
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Actor: "user", OccurredAt: t0,
		Data: domain.DownloadEventData{DownloadID: d.ID, Reason: "removed by user"}})
	e.now = e.now.Add(time.Hour)
	e.sync()
	e.sync()
	if r := e.record(tr); !r.InClient || r.DownloadID != d.ID || len(e.client.removed) != 0 {
		t.Fatalf("the sync leaves it: %+v %v", r, e.client.removed)
	}
	v := e.view(true)
	if g := groupOf(v, lifecycle.GroupGivenUp); !slices.Equal(names(g), []string{"Left"}) || g.Removable != 1 {
		t.Fatalf("given up: %+v", g)
	}
	res, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupGivenUp, 1, nil)
	if err != nil || res.Removed != 1 || !slices.Equal(e.q.untracked, []string{"qb:" + tr.hash + ":true"}) {
		t.Fatalf("%+v %v %v", res, err, e.q.untracked)
	}
}

func TestATorrentOutdoneByALaterDownloadIsGivenUp(t *testing.T) {
	e := newEnv(t)
	e.manual()
	old := e.addTorrent("Old", plugin.SeedActive, map[string]string{"Old/a.mkv": content(5101)})
	e.download(old, domain.StateImported, domain.KindMovie)
	same := e.addTorrent("Same", plugin.SeedActive, map[string]string{"Same/c.mkv": content(5103)})
	ds := e.downloadAt(same, domain.StateImported, domain.KindMovie, t0.Add(-96*time.Hour)) // grabbed with Old
	e.libraryFile("M/c.mkv", content(5103), ds.ID, "Same/c.mkv")
	later := e.addTorrent("New", plugin.SeedActive, map[string]string{"New/b.mkv": content(5102)})
	d := e.downloadAt(later, domain.StateImported, domain.KindMovie, t0.Add(-time.Hour))
	e.sync()
	if g := groupOf(e.view(false), lifecycle.GroupGivenUp); len(g.Members) != 0 {
		t.Fatalf("nothing outdone without a later library file: %+v", g)
	}
	f := e.libraryFile("M/b.mkv", content(5102), d.ID, "New/b.mkv")
	if g := groupOf(e.view(false), lifecycle.GroupGivenUp); !slices.Equal(names(g), []string{"Old", "Same"}) {
		t.Fatalf("outdone: %+v", g)
	}
	_, _, err := e.st.Library().Release(e.ctx, f.ID, f.Path)
	must(t, err)
	if g := groupOf(e.view(false), lifecycle.GroupGivenUp); len(g.Members) != 0 {
		t.Fatalf("its library file is gone: %+v", g)
	}
}

func TestACleanupViewSerialisesInTheAPIShape(t *testing.T) {
	v := CleanupView{Client: "qb", CheckedAt: t0, Checking: 1, Excluded: CleanupExcluded{KeepSeeding: 2, Held: 3},
		Groups: []lifecycle.Group{{Key: lifecycle.GroupGivenUp, Count: 1, Size: 5, Removable: 1, RemovableSize: 5,
			Members: []lifecycle.Member{{TorrentID: 7, Name: "A", Size: 5, Phase: lifecycle.PhaseStopped,
				Verdict: lifecycle.VerdictInLibrary, Removable: true, Delete: 1, Keep: 2, Waiting: true}}}}}
	b, err := json.Marshal(v)
	must(t, err)
	var got map[string]any
	must(t, json.Unmarshal(b, &got))
	want := map[string]any{"client": "qb", "checkedAt": "2026-12-09T12:00:00Z", "checking": 1.0,
		"excluded": map[string]any{"keepSeeding": 2.0, "held": 3.0},
		"groups": []any{map[string]any{"key": "given-up", "count": 1.0, "size": 5.0, "removable": 1.0, "removableSize": 5.0,
			"kept": 0.0, "members": []any{map[string]any{"torrentId": 7.0, "name": "A", "size": 5.0, "phase": "stopped",
				"verdict": "in-library", "removable": true, "why": "", "delete": 1.0, "keep": 2.0, "waiting": true}}}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %s", b)
	}
	res, err := json.Marshal(CleanupResult{Results: []CleanupOutcome{{TorrentID: 7, Name: "A", Outcome: OutcomeKept, Why: "w",
		FilesKept: 2}}, Kept: 1})
	must(t, err)
	if string(res) != `{"results":[{"torrentId":7,"name":"A","outcome":"kept","why":"w","filesRemoved":0,"filesKept":2}],`+
		`"removed":0,"kept":1,"failed":0}` {
		t.Fatalf("result: %s", res)
	}
}

func TestADownloadWithoutItemsIsNeverOutdone(t *testing.T) {
	e := newEnv(t)
	e.manual()
	bare := e.addTorrent("Bare", plugin.SeedActive, map[string]string{"Bare/a.mkv": content(5101)})
	_, d, err := e.st.Queue().CreateGrab(e.ctx, domain.Grab{Kind: domain.KindMovie, Downloader: "qb", DownloadID: bare.hash,
		SentAt: t0.Add(-96 * time.Hour)}, domain.Download{Downloader: "qb", DownloadID: bare.hash, Protocol: domain.ProtoTorrent,
		Kind: domain.KindMovie, State: domain.StateImported, AddedAt: t0.Add(-96 * time.Hour)})
	must(t, err)
	if len(d.Links) != 0 {
		t.Fatal(d.Links)
	}
	e.sync()
	if g := groupOf(e.view(false), lifecycle.GroupGivenUp); len(g.Members) != 0 {
		t.Fatalf("given up: %+v", g)
	}
}

func TestTheCleanupReportsAStoreError(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("A", plugin.SeedStopped, map[string]string{"A/a.mkv": content(5101)})
	srv := e.serve()
	e.st.Close()
	if _, err := e.svc.Cleanup(e.ctx, "qb", false); err == nil || errors.Is(err, ErrUnavailable) {
		t.Fatalf("store: %v", err)
	}
	run(t, srv, []step{
		{"GET", "/api/v1/torrents/cleanup?client=qb", "", 500, "internal", ""},
		{"GET", "/api/v1/torrents/offers", "", 500, "internal", ""},
		{"GET", "/api/v1/torrents", "", 500, "internal", ""},
	})
}
