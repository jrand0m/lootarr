// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// planOf reads a record's stored plan.
func (e *env) planOf(tr torrent) (RemovalPlan, bool) {
	e.t.Helper()
	r := e.record(tr)
	if r.Plan == nil {
		return RemovalPlan{}, false
	}
	p, err := decodePlan(r.Plan)
	must(e.t, err)
	return p, true
}

// season lists an imported, stopped season whose first episode is the
// library's file (hardlink), whose second the library holds a copy of, and
// with an extra in its own folder.
func (e *env) season() (torrent, store.StoredDownload) {
	tr := e.addTorrent("S", plugin.SeedStopped, map[string]string{"S/e1.mkv": content(3000), "S/Season/e2.mkv": content(4000),
		"S/Extras/x.nfo": "n"})
	d := e.download(tr, domain.StateImported, domain.KindTV)
	e.hardlink("S/e1.mkv", d.ID, "S/e1.mkv")
	e.libraryFile("S/e2.mkv", content(4000), d.ID, "S/Season/e2.mkv")
	return tr, d
}

func TestThePlanIsStoredBeforeTheClientIsAsked(t *testing.T) {
	e := newEnv(t)
	tr, d := e.season()
	var seen RemovalPlan
	var ok bool
	e.client.onRemove = func(string, bool) { seen, ok = e.planOf(tr) }
	e.sync()
	if !ok || seen.Mode != lifecycle.ModeOwnDeletes || seen.Cause != lifecycle.CauseImportedStopped ||
		seen.Reason != "imported and stopped" || seen.By != ByAutomation || seen.Download != d.ID || seen.Step != StepPlanned ||
		len(seen.Delete) != 2 || seen.Kept != 1 || !seen.At.Equal(t0) {
		t.Fatalf("plan when the client was asked: %+v", seen)
	}
	for _, f := range seen.Delete {
		if f.Size == 0 || f.ModTime.IsZero() {
			t.Fatalf("a planned file carries what the re-check needs: %+v", f)
		}
	}
	if _, pending := e.planOf(tr); pending {
		t.Fatal("the plan is cleared once the removal is recorded")
	}
}

func TestOwnDeletionsPruneEmptyFoldersUpToTheContentRoot(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.season()
	e.sync()
	want := []string{"S/e1.mkv"}
	if o := e.outcome(tr); !slices.Equal(o.removed, []string{tr.hash + ":false"}) || !slices.Equal(o.kept, want) {
		t.Fatalf("outcome: %+v", o)
	}
	for _, dir := range []string{"S/Season", "S/Extras"} {
		if e.exists(filepath.Join(e.save, dir)) {
			t.Fatalf("%s is empty and pruned", dir)
		}
	}
	if !e.exists(filepath.Join(e.save, "S")) {
		t.Fatal("the content root still holds a file")
	}
	rm := e.record(tr).Removal
	if rm.FilesRemoved != 2 || rm.FilesKept != 1 || rm.By != ByAutomation {
		t.Fatalf("removal: %+v", rm)
	}
}

func TestPruningNeverReachesTheSavePath(t *testing.T) {
	e := newEnv(t)
	// given up with a file already gone: the client may not delete, lootarr
	// deletes the rest itself
	tr := e.addTorrent("G", plugin.SeedNone, map[string]string{"G/sub/a.part": "aa", "G/gone.mkv": "gg"})
	must(t, os.Remove(filepath.Join(e.save, "G/gone.mkv")))
	e.download(tr, domain.StateFailed, domain.KindMovie)
	e.sync()
	if e.exists(filepath.Join(e.save, "G")) || !e.exists(e.save) {
		t.Fatalf("the torrent's folders go, the save path stays")
	}
	if !slices.Equal(e.client.removed, []string{tr.hash + ":false"}) {
		t.Fatalf("removed: %v", e.client.removed)
	}
}

func TestAFileFailingTheRecheckIsKept(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(e *env)
	}{
		{name: "rewritten", change: func(e *env) { e.write(filepath.Join(e.save, "S/Season/e2.mkv"), content(4001)) }},
		{name: "touched", change: func(e *env) {
			later := time.Now().Add(time.Hour)
			must(e.t, os.Chtimes(filepath.Join(e.save, "S/Season/e2.mkv"), later, later))
		}},
		{name: "its library copy is gone", change: func(e *env) { must(e.t, os.Remove(filepath.Join(e.library, "S/e2.mkv"))) }},
		{name: "its library copy shrank", change: func(e *env) { e.write(filepath.Join(e.library, "S/e2.mkv"), "short") }},
		{name: "it became the library's file", change: func(e *env) {
			lib := filepath.Join(e.library, "S/e2.mkv")
			must(e.t, os.Remove(lib))
			must(e.t, os.Link(filepath.Join(e.save, "S/Season/e2.mkv"), lib))
		}},
		{name: "it is gone", change: func(e *env) { must(e.t, os.Remove(filepath.Join(e.save, "S/Season/e2.mkv"))) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tr, _ := e.season()
			e.client.onRemove = func(string, bool) { tc.change(e) }
			e.sync()
			rm := e.record(tr).Removal
			if rm == nil || rm.FilesRemoved != 1 || rm.FilesKept != 2 {
				t.Fatalf("removal: %+v", rm)
			}
			if ev := e.rec.Of(domain.EvDownloadRemoved)[0].Data.(domain.DownloadEventData); ev.FilesRemoved != 1 || ev.FilesKept != 2 {
				t.Fatalf("history: %+v", ev)
			}
			if !strings.Contains(e.logs.String(), "torrent file kept") || !strings.Contains(e.logs.String(), "S/Season/e2.mkv") {
				t.Fatalf("the kept file is named:\n%s", e.logs.String())
			}
		})
	}
}

func TestPlannedFilesOutsideTheSavePathOrInsideTheLibraryAreKept(t *testing.T) {
	e := newEnv(t)
	inLib := e.libraryFile("x.mkv", "x", 0, "")
	outside := filepath.Join(e.dir, "outside.mkv")
	e.write(outside, "o")
	rec := store.TorrentRecord{SavePath: e.save, Name: "odd"}
	for _, path := range []string{"../library/x.mkv", "../outside.mkv"} {
		info, err := os.Lstat(filepath.Join(e.save, path))
		must(t, err)
		f := lifecycle.FileVerdict{Path: path, Size: info.Size(), ModTime: info.ModTime()}
		removed, failed := e.svc.deleteOwn(e.ctx, rec, RemovalPlan{Mode: lifecycle.ModeOwnDeletes, Delete: []lifecycle.FileVerdict{f}})
		if removed != 0 || failed != 1 {
			t.Fatalf("%s: removed %d failed %d", path, removed, failed)
		}
	}
	if !e.exists(inLib.Path) || !e.exists(outside) {
		t.Fatal("nothing outside the save path is deleted")
	}
	e.svc.prune(e.library, e.save, []string{e.library})
	e.svc.prune(filepath.Join(e.save, "x"), e.save, []string{e.save})
	if !e.exists(e.library) || !e.exists(e.save) {
		t.Fatal("prune stays below the save path and outside the library")
	}
}

func TestARemovalResumesAfterEachStep(t *testing.T) {
	for _, step := range []string{StepPlanned, StepClientRemoved, StepFilesDeleted} {
		t.Run(step, func(t *testing.T) {
			e := newEnv(t)
			tr, d := e.season()
			e.q.removeErr = errBoom // the queue fails: the plan stays at planned
			e.sync()
			p, ok := e.planOf(tr)
			if !ok || p.Step != StepPlanned {
				t.Fatalf("plan after a failure: %+v %v", p, ok)
			}
			if step != StepPlanned { // the client let go before the crash
				e.client.removed, e.client.snaps = nil, nil
				p.Step = step
				if step == StepFilesDeleted {
					for _, f := range p.Delete {
						must(t, os.Remove(filepath.Join(e.save, f.Path)))
					}
					p.Removed = 2
				}
				must(t, e.svc.savePlan(e.ctx, e.record(tr).ID, p))
			}
			e.q.removeErr = nil
			e.now = e.now.Add(time.Minute)
			e.sync()
			if _, pending := e.planOf(tr); pending {
				t.Fatal("the plan is done")
			}
			o := e.outcome(tr)
			rm := e.record(tr).Removal
			if !slices.Equal(o.kept, []string{"S/e1.mkv"}) || rm == nil || rm.FilesRemoved != 2 || rm.FilesKept != 1 || o.inClient {
				t.Fatalf("outcome %+v removal %+v", o, rm)
			}
			if got, _, _ := e.st.Queue().Download(e.ctx, d.ID); got.State != domain.StateRemoved {
				t.Fatalf("download: %s", got.State)
			}
		})
	}
}

func TestAPlanTheQueueNeverHandedOverIsDropped(t *testing.T) {
	e := newEnv(t)
	tr, d := e.season()
	e.q.removeErr = errBoom
	e.sync()
	d.State = domain.StateRemoved // the queue removed it without its client
	must(t, e.st.Queue().Save(e.ctx, d))
	e.q.removeErr = nil
	e.sync()
	if _, pending := e.planOf(tr); pending || len(e.client.removed) != 0 || len(e.outcome(tr).kept) != 3 {
		t.Fatalf("dropped without deleting: %+v", e.outcome(tr))
	}
}

func TestARefusedRemovalClearsThePlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(e *env, d *store.StoredDownload)
	}{
		{name: "held", set: func(_ *env, d *store.StoredDownload) { d.Held = true }},
		{name: "inactive kind", set: func(e *env, _ *store.StoredDownload) {
			e.modes = func(domain.MediaKind) domain.KindMode { return domain.ModeDisabled }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tr, d := e.season()
			e.q.removeErr = errBoom
			e.sync()
			tc.set(e, &d)
			must(t, e.st.Queue().Save(e.ctx, d))
			e.q.removeErr = nil
			e.sync()
			if _, pending := e.planOf(tr); pending || len(e.client.removed) != 0 || !strings.Contains(e.logs.String(), "refused") {
				t.Fatalf("plan kept or client asked: %v\n%s", e.client.removed, e.logs.String())
			}
		})
	}
}

func TestAPendingPlanWaitsForItsClient(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.season()
	e.q.removeErr = errBoom
	e.sync()
	e.q.removeErr = nil
	e.client.listErr = errBoom
	e.sync()
	if _, pending := e.planOf(tr); !pending {
		t.Fatal("a plan of an unreachable client waits")
	}
}

func TestAnUntrackedTorrentLeavesThroughTheQueue(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Hand", plugin.SeedStopped, map[string]string{"Hand/m.mkv": content(3000), "Hand/m.nfo": "n"})
	e.hardlink("Hand/m.mkv", 0, "Hand/m.mkv")
	e.sync()
	rec := e.record(tr)
	files := e.svc.identify(e.ctx, &pass{budget: 1 << 30}, rec, nil, checkFull)
	disp := lifecycle.Dispose(files, false, []string{e.library}, rec.SavePath)
	p := newPlan(lifecycle.Decision{Cause: lifecycle.CauseCleanup, Reason: "cleanup"}, disp, 0, ByUser, e.now)
	must(t, e.svc.remove(e.ctx, rec, p, nil))
	if !slices.Equal(e.q.untracked, []string{"qb:" + tr.hash + ":false"}) || !slices.Equal(e.outcome(tr).kept, []string{"Hand/m.mkv"}) {
		t.Fatalf("untracked %v outcome %+v", e.q.untracked, e.outcome(tr))
	}
	evs := e.rec.Of(domain.EvTorrentRemoved)
	if len(evs) != 1 || evs[0].Actor != ByUser {
		t.Fatalf("history: %+v", evs)
	}
	data := evs[0].Data.(domain.TorrentEventData)
	if data.TorrentID != rec.ID || data.InfoHash != tr.hash || data.Cause != lifecycle.CauseCleanup || data.FilesRemoved != 1 ||
		data.FilesKept != 1 || data.By != ByUser || data.Name != "Hand" || data.Client != "qb" || data.Reason != "cleanup" {
		t.Fatalf("event: %+v", data)
	}
	if n := strings.Count(e.logs.String(), "torrent removed"); n != 1 {
		t.Fatalf("log lines: %d", n)
	}
}

func TestAnUntrackedRemovalRefusedOrFailing(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Hand", plugin.SeedStopped, map[string]string{"Hand/m.nfo": "n"})
	e.sync()
	rec := e.record(tr)
	p := RemovalPlan{Mode: lifecycle.ModeClientDeletes, Step: StepPlanned, By: ByUser}
	e.q.untrackErr = errBoom
	if err := e.svc.remove(e.ctx, rec, p, nil); err == nil {
		t.Fatal("a failing client fails the removal")
	}
	if _, pending := e.planOf(tr); !pending {
		t.Fatal("the plan waits for the next run")
	}
	e.q.untrackErr = queue.ErrTracked
	if err := e.svc.remove(e.ctx, rec, p, nil); err != nil {
		t.Fatal(err)
	}
	if _, pending := e.planOf(tr); pending {
		t.Fatal("a refused removal clears its plan")
	}
}

func TestPrepareAndFinishForTheUsersRemoval(t *testing.T) {
	e := newEnv(t)
	e.cfg.Clients = nil
	tr := e.movie("M", plugin.SeedActive) // still seeding: the rules leave it
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.hardlink("M/m.mkv", d.ID, "M/m.mkv")
	e.sync()
	lib := e.libraryState()
	must(t, e.q.RemoveAs(e.ctx, d.ID, domain.ActorUser, "removed by user", "user", queue.RemoveOptions{DeleteFiles: true}))
	if !slices.Equal(e.client.removed, []string{tr.hash + ":false"}) || !slices.Equal(e.outcome(tr).kept, []string{"M/m.mkv"}) {
		t.Fatalf("removed %v outcome %+v", e.client.removed, e.outcome(tr))
	}
	ev := e.rec.Of(domain.EvDownloadRemoved)[0]
	if data := ev.Data.(domain.DownloadEventData); data.FilesRemoved != 1 || data.FilesKept != 1 {
		t.Fatalf("history: %+v", data)
	}
	if p, ok := e.planOf(tr); !ok || p.By != ByUser || p.Cause != ByUser || p.Step != StepFilesDeleted {
		t.Fatalf("plan until the event: %+v", p)
	}
	e.svc.OnEvent(e.ctx, ev)
	if _, pending := e.planOf(tr); pending || e.record(tr).Removal == nil || e.libraryState() != lib {
		t.Fatal("the event records the removal and clears the plan")
	}
}

func TestPrepareLeavesWhatItDoesNotHandle(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedActive)
	downloading := e.download(tr, domain.StateDownloading, domain.KindMovie)
	handled, _, err := e.svc.Prepare(e.ctx, downloading, domain.ActorUser)
	if err != nil || handled {
		t.Fatal("no record yet: not handled")
	}
	e.sync()
	if handled, _, _ := e.svc.Prepare(e.ctx, downloading, domain.ActorUser); handled {
		t.Fatal("a download that did not reach the import is not handled")
	}
	other := e.download(tr, domain.StateImported, domain.KindMovie)
	other.Downloader = "sab"
	if handled, _, _ := e.svc.Prepare(e.ctx, other, domain.ActorUser); handled {
		t.Fatal("another client's download is not handled")
	}
	imported := e.download(tr, domain.StateImported, domain.KindMovie)
	e.plain = true
	if handled, _, _ := e.svc.Prepare(e.ctx, imported, domain.ActorUser); handled {
		t.Fatal("a client that cannot archive is not handled")
	}
	if removed, kept, err := e.svc.Finish(e.ctx, downloading); removed != 0 || kept != 0 || err != nil {
		t.Fatal("finishing without a plan does nothing")
	}
}

func TestPrepareListsTheFilesWhenTheArchiveHasNone(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedActive)
	e.client.exports[tr.hash] = nil
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	handled, clientDeletes, err := e.svc.Prepare(e.ctx, d, domain.ActorAutomation)
	if err != nil || !handled || !clientDeletes {
		t.Fatalf("handled %v clientDeletes %v err %v", handled, clientDeletes, err)
	}
	if p, _ := e.planOf(tr); p.By != ByAutomation || len(p.Delete) != 2 {
		t.Fatalf("plan: %+v", p)
	}
	e.client.files[tr.hash] = nil
	e2 := newEnv(t)
	tr2 := e2.movie("M", plugin.SeedActive)
	e2.client.exports[tr2.hash], e2.client.files[tr2.hash] = nil, nil
	d2 := e2.download(tr2, domain.StateImported, domain.KindMovie)
	e2.sync()
	if handled, _, _ := e2.svc.Prepare(e2.ctx, d2, domain.ActorUser); handled {
		t.Fatal("files nobody can list: not handled")
	}
}

func TestABrokenPlanFailsPrepare(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedActive)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	must(t, e.st.Torrents().SetPlan(e.ctx, e.record(tr).ID, []byte("{")))
	if handled, _, err := e.svc.Prepare(e.ctx, d, domain.ActorUser); handled || err == nil {
		t.Fatal("a plan that does not read aborts the removal")
	}
	if _, _, err := e.svc.Finish(e.ctx, d); err == nil {
		t.Fatal("and fails Finish")
	}
}

// failingFS refuses to delete one path.
type failingFS struct {
	OS
	path string
}

func (f failingFS) Remove(path string) error {
	if path == f.path {
		return errBoom
	}
	return f.OS.Remove(path)
}

func TestAFileThatCannotBeDeletedIsKept(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.season()
	e.svc.d.FS = failingFS{path: filepath.Join(e.save, "S/Season/e2.mkv")}
	e.sync()
	if rm := e.record(tr).Removal; rm == nil || rm.FilesRemoved != 1 || rm.FilesKept != 2 {
		t.Fatalf("removal: %+v", rm)
	}
	if !e.exists(filepath.Join(e.save, "S/Season")) {
		t.Fatal("a folder still holding a file is not pruned")
	}
}
