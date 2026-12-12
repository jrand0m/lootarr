// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// fakeDisposer answers Prepare and Finish as told and records the calls.
type fakeDisposer struct {
	dl                     *fakeDL
	handled, clientDeletes bool
	removed, kept          int
	prepErr, finErr        error
	prepared               []store.StoredDownload
	actors                 []domain.Actor
	finished               []int64
	clientGone             bool // the client had let go of the download when Finish ran
}

func (f *fakeDisposer) Prepare(_ context.Context, d store.StoredDownload, by domain.Actor) (bool, bool, error) {
	f.prepared, f.actors = append(f.prepared, d), append(f.actors, by)
	return f.handled, f.clientDeletes, f.prepErr
}

func (f *fakeDisposer) Finish(_ context.Context, d store.StoredDownload) (int, int, error) {
	f.finished = append(f.finished, d.ID)
	_, f.clientGone = f.dl.removed[d.DownloadID]
	return f.removed, f.kept, f.finErr
}

func withDisposer(e *env, f *fakeDisposer) *fakeDisposer {
	f.dl = e.dl
	e.svc.d.Disposer = f
	return f
}

// imported walks a fresh download of hash through a successful import.
func imported(t *testing.T, e *env, hash string) store.StoredDownload {
	t.Helper()
	d := e.grab(t, hash)
	for _, step := range []struct {
		to domain.DownloadState
		by domain.Actor
	}{{domain.StateCompleted, domain.ActorDownloader}, {domain.StateImportPending, domain.ActorImport},
		{domain.StateImporting, domain.ActorImport}, {domain.StateImported, domain.ActorImport}} {
		if err := e.svc.Transition(ctx, d.ID, step.to, step.by, ""); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func removedEvent(t *testing.T, e *env) domain.DownloadEventData {
	t.Helper()
	rm := e.rec.Of(domain.EvDownloadRemoved)
	if len(rm) == 0 {
		t.Fatal("no download.removed")
	}
	return rm[len(rm)-1].Data.(domain.DownloadEventData)
}

func lastTransition(t *testing.T, e *env, id int64) store.Transition {
	t.Helper()
	ts, err := e.st.Queue().Transitions(ctx, id)
	if err != nil || len(ts) == 0 {
		t.Fatal(err, ts)
	}
	return ts[len(ts)-1]
}

func TestLifecycleCausesTravelWithTheirFileCounts(t *testing.T) {
	for _, cause := range []string{"imported_stopped", "seed_queue_expired", "given_up", "cleanup"} {
		t.Run(cause, func(t *testing.T) {
			e := newEnv(t)
			f := withDisposer(e, &fakeDisposer{handled: true, removed: 1, kept: 3})
			d := imported(t, e, "aaa")
			if err := e.svc.RemoveAs(ctx, d.ID, domain.ActorAutomation, "why "+cause, cause, RemoveOptions{DeleteFiles: true}); err != nil {
				t.Fatal(err)
			}
			tr := lastTransition(t, e, d.ID)
			if tr.From != domain.StateImported || tr.To != domain.StateRemoved || tr.Actor != domain.ActorAutomation || tr.Reason != "why "+cause {
				t.Fatalf("transition %+v", tr)
			}
			data := removedEvent(t, e)
			if data.Cause != cause || data.Reason != "why "+cause || data.FilesRemoved != 1 || data.FilesKept != 3 || !data.FilesDeleted {
				t.Fatalf("event %+v", data)
			}
			if len(f.actors) != 1 || f.actors[0] != domain.ActorAutomation || f.prepared[0].State != domain.StateImported {
				t.Fatalf("prepare asked %+v by %v", f.prepared, f.actors)
			}
		})
	}
}

func TestDisposerDecidesWhatTheClientDeletes(t *testing.T) {
	cases := []struct {
		name                   string
		handled, clientDeletes bool
		removed, kept          int
		wantClientDel          bool
		wantFinish             bool
		wantDeleted            bool
	}{
		{"client deletes", true, true, 0, 0, true, true, true},
		{"files stay with the torrent, nothing deleted", true, false, 0, 2, false, true, false},
		{"files stay with the torrent, one deleted", true, false, 1, 2, false, true, true},
		{"not handled: today's behaviour", false, false, 5, 5, true, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			f := withDisposer(e, &fakeDisposer{handled: c.handled, clientDeletes: c.clientDeletes, removed: c.removed, kept: c.kept})
			d := imported(t, e, "aaa")
			if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err != nil {
				t.Fatal(err)
			}
			if del, ok := e.dl.removed["aaa"]; !ok || del != c.wantClientDel {
				t.Fatalf("client remove %v (sent %v)", del, ok)
			}
			if (len(f.finished) == 1) != c.wantFinish || (c.wantFinish && !f.clientGone) {
				t.Fatalf("finish %v after the client let go %v", f.finished, f.clientGone)
			}
			data := removedEvent(t, e)
			wantRemoved, wantKept := 0, 0
			if c.handled {
				wantRemoved, wantKept = c.removed, c.kept
			}
			if data.FilesDeleted != c.wantDeleted || data.FilesRemoved != wantRemoved || data.FilesKept != wantKept || data.Cause != "user" {
				t.Fatalf("event %+v", data)
			}
			if len(f.actors) != 1 || f.actors[0] != domain.ActorUser {
				t.Fatalf("prepare asked by %v", f.actors)
			}
		})
	}
}

func TestPrepareErrorAbortsTheRemoval(t *testing.T) {
	e := newEnv(t)
	f := withDisposer(e, &fakeDisposer{prepErr: errors.New("store down")})
	d := imported(t, e, "aaa")
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err == nil || !strings.Contains(err.Error(), "store down") {
		t.Fatalf("err %v", err)
	}
	if len(e.dl.removed) != 0 || len(f.finished) != 0 || len(e.rec.Of(domain.EvDownloadRemoved)) != 0 {
		t.Fatalf("removal went on: %v %v", e.dl.removed, f.finished)
	}
	if got, _ := e.svc.Get(ctx, d.ID); got.State != domain.StateImported {
		t.Fatal(got.State)
	}
}

func TestClientErrorStopsAHandledRemovalBeforeFinish(t *testing.T) {
	e := newEnv(t)
	f := withDisposer(e, &fakeDisposer{handled: true})
	d := imported(t, e, "aaa")
	e.dl.opErr = errors.New("client down")
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err == nil {
		t.Fatal("client error swallowed")
	}
	if len(f.finished) != 0 || len(e.rec.Of(domain.EvDownloadRemoved)) != 0 {
		t.Fatal("finished after the client refused")
	}
}

func TestFinishErrorIsLoggedAndTheRemovalRecorded(t *testing.T) {
	e := newEnv(t)
	var logs bytes.Buffer
	e.svc.d.Log = slog.New(slog.NewTextHandler(&logs, nil))
	withDisposer(e, &fakeDisposer{handled: true, kept: 1, finErr: errors.New("disk busy")})
	d := imported(t, e, "aaa")
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.svc.Get(ctx, d.ID); got.State != domain.StateRemoved {
		t.Fatal(got.State)
	}
	if data := removedEvent(t, e); data.FilesKept != 1 || data.FilesDeleted {
		t.Fatalf("event %+v", data)
	}
	if !strings.Contains(logs.String(), "disk busy") || !strings.Contains(logs.String(), "download="+strconv.FormatInt(d.ID, 10)) {
		t.Fatalf("not logged: %s", logs.String())
	}
}

func TestRemovalWithoutFilesNeverAsksTheDisposer(t *testing.T) {
	e := newEnv(t)
	f := withDisposer(e, &fakeDisposer{handled: true, clientDeletes: true, removed: 4})
	d := imported(t, e, "aaa")
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{}); err != nil {
		t.Fatal(err)
	}
	if del, ok := e.dl.removed["aaa"]; !ok || del || len(f.prepared) != 0 || len(f.finished) != 0 {
		t.Fatalf("client %v %v, prepared %d", del, ok, len(f.prepared))
	}
	if data := removedEvent(t, e); data.FilesDeleted || data.FilesRemoved != 0 {
		t.Fatalf("event %+v", data)
	}
}

func TestWithoutDisposerTheClientDeletesEveryFile(t *testing.T) {
	e := newEnv(t)
	d := imported(t, e, "aaa")
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err != nil {
		t.Fatal(err)
	}
	if !e.dl.removed["aaa"] || !removedEvent(t, e).FilesDeleted {
		t.Fatal("files not deleted by the client")
	}
}

func TestRemovalWithoutAUsableClientAsksNothing(t *testing.T) {
	e := newEnv(t)
	f := withDisposer(e, &fakeDisposer{handled: true})
	d := imported(t, e, "aaa")
	e.svc.d.Plugins = &plugins{ix: e.ix}
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.prepared) != 0 || len(f.finished) != 0 {
		t.Fatal("disposer asked without a client")
	}
	if got, _ := e.svc.Get(ctx, d.ID); got.State != domain.StateRemoved || !removedEvent(t, e).FilesDeleted {
		t.Fatal(got.State)
	}
}

func TestRemoveAnswerCarriesTheKeptFiles(t *testing.T) {
	e := newEnv(t)
	withDisposer(e, &fakeDisposer{handled: true, kept: 3})
	a, b := imported(t, e, "aaa"), imported(t, e, "bbb")
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })
	run(t, srv, []step{
		{"POST", "/api/v1/queue/" + strconv.FormatInt(a.ID, 10) + "/remove", `{"deleteFiles":true}`, 200, `"filesKept":3`},
		{"POST", "/api/v1/queue/" + strconv.FormatInt(b.ID, 10) + "/remove", `{}`, 200, `"filesKept":0`},
	})
	if _, body := testkit.Do(t, srv, "POST", "/api/v1/queue/"+strconv.FormatInt(a.ID, 10)+"/hold", ""); strings.Contains(body, "filesKept") {
		t.Fatalf("other actions answer kept files: %s", body)
	}
}

func TestDetailNamesTheTorrentRecord(t *testing.T) {
	e := newEnv(t)
	a, b := e.grab(t, "aaa"), e.grab(t, "bbb")
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })
	pa, pb := "/api/v1/queue/"+strconv.FormatInt(a.ID, 10), "/api/v1/queue/"+strconv.FormatInt(b.ID, 10)
	if _, body := testkit.Do(t, srv, "GET", pa, ""); strings.Contains(body, `"torrent":{`) {
		t.Fatalf("torrent without a hook: %s", body)
	}
	var asked []int64
	e.svc.d.TorrentOf = func(_ context.Context, id int64) (TorrentRef, bool) {
		asked = append(asked, id)
		return TorrentRef{ID: 7, MagnetAvailable: true, Removal: map[string]string{"cause": "cleanup"}}, id == a.ID
	}
	run(t, srv, []step{{"GET", pa, "", 200, `"torrent":{"id":7,"magnetAvailable":true,"private":false,"removal":{"cause":"cleanup"}}`}})
	if _, body := testkit.Do(t, srv, "GET", pb, ""); strings.Contains(body, `"torrent":{`) {
		t.Fatalf("torrent without a record: %s", body)
	}
	if len(asked) != 2 || asked[0] != a.ID || asked[1] != b.ID {
		t.Fatalf("asked %v", asked)
	}
	e.svc.d.TorrentOf = func(context.Context, int64) (TorrentRef, bool) { return TorrentRef{ID: 8}, true }
	if _, body := testkit.Do(t, srv, "GET", pa, ""); strings.Contains(body, "removal") || !strings.Contains(body, `"id":8`) {
		t.Fatalf("empty removal shown: %s", body)
	}
}

func TestDownloadersCarryTheirLifecycle(t *testing.T) {
	e, _, srv := controlEnv(t)
	if _, body := testkit.Do(t, srv, "GET", "/api/v1/downloaders", ""); strings.Contains(body, "lifecycle") {
		t.Fatalf("lifecycle without a hook: %s", body)
	}
	e.svc.d.Lifecycle = func(_ context.Context, key domain.ObjectKey) any {
		if key == "plain" {
			return nil
		}
		return map[string]any{"client": string(key), "autoRemove": true}
	}
	run(t, srv, []step{
		{"GET", "/api/v1/downloaders", "", 200, `"lifecycle":{"autoRemove":true,"client":"qb"}`},
		{"GET", "/api/v1/downloaders/qb", "", 200, `"lifecycle":{"autoRemove":true,"client":"qb"}`},
	})
	if _, body := testkit.Do(t, srv, "GET", "/api/v1/downloaders/plain", ""); strings.Contains(body, "lifecycle") {
		t.Fatalf("lifecycle for a client the hook does not know: %s", body)
	}
}
