// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

var errAway = domain.StorageAwayError{Folders: []domain.AwayFolder{{Path: "/movies", Reason: "is missing"}}}

// fakeStorage is storage that is away for movies.
type fakeStorage struct {
	away     error // what is known
	truth    error // what a fresh look finds
	looks    int
	paths    []string
	released []string
}

func (f *fakeStorage) Away(k domain.MediaKind, paths ...string) error {
	if k != domain.KindMovie {
		return nil
	}
	f.paths = paths
	return f.away
}
func (f *fakeStorage) Confirm(_ context.Context, _ domain.MediaKind, paths ...string) error {
	f.looks++
	f.paths = paths
	return f.truth
}
func (f *fakeStorage) Release(_ context.Context, c domain.ObjectKey, ids ...string) {
	f.released = append(f.released, string(c)+":"+strings.Join(ids, ","))
}

func storageEnv(t *testing.T) (*env, *fakeStorage) {
	e, st := newEnv(t), &fakeStorage{}
	e.svc.d.Storage = st
	return e, st
}

func (e *env) poll(t *testing.T) {
	t.Helper()
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
}

func (e *env) state(t *testing.T, id int64) store.StoredDownload {
	t.Helper()
	d, err := e.svc.load(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestADownloadKeepsItsStateWhileItsStorageIsAway(t *testing.T) {
	e, st := storageEnv(t)
	d := e.grab(t, "aaa")
	e.dl.set("aaa", func(s *plugin.Snapshot) {
		s.State, s.Progress, s.SavePath, s.ContentPath = domain.StateDownloading, 0.2, "/movies/dl", "/movies/dl/x"
	})
	e.poll(t)
	st.away = errAway
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.State, s.Error, s.Progress = domain.StateFailed, "disk error", 0.3 })
	e.poll(t)
	got := e.state(t, d.ID)
	if got.State != domain.StateDownloading || got.StatusReason != errAway.Error() || got.Progress != 0.3 || st.looks != 0 {
		t.Fatalf("%+v looks %d", got, st.looks)
	}
	if !slices.Equal(st.paths, []string{"/movies/dl", "/movies/dl/x"}) {
		t.Fatalf("asked about %v", st.paths)
	}
	delete(e.dl.snaps, "aaa")
	e.now = e.now.Add(24 * time.Hour)
	e.poll(t)
	if got := e.state(t, d.ID); got.State != domain.StateDownloading || got.Progress != 0.3 {
		t.Fatalf("%+v", got)
	}
	if n := len(e.rec.Of(domain.EvDownloadFailed)) + len(e.rec.Of(domain.EvDownloadRemoved)); n != 0 {
		t.Fatal("nothing fails because its storage is away")
	}
	st.away = nil
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.DownloadID, s.State = "aaa", domain.StateDownloading })
	e.poll(t)
	if got := e.state(t, d.ID); got.StatusReason != "" {
		t.Fatalf("still says %q", got.StatusReason)
	}
}

func TestBadNewsFromTheClientIsCheckedAgainstTheStorage(t *testing.T) {
	e, st := storageEnv(t)
	d := e.grab(t, "aaa")
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.State = domain.StateDownloading })
	e.poll(t)
	if st.looks != 0 {
		t.Fatal("good news needs no look")
	}
	st.truth = errAway
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.State = domain.StateFailed })
	e.poll(t)
	if e.state(t, d.ID).State != domain.StateDownloading || st.looks != 1 {
		t.Fatal("the failure came from the lost storage")
	}
	st.truth = nil
	e.poll(t)
	if e.state(t, d.ID).State != domain.StateFailed || st.looks != 2 {
		t.Fatal("a real failure is a failure")
	}
	if err := e.svc.Sweep(ctx); err != nil || st.looks != 2 {
		t.Fatal("a failure that is known needs no look", err, st.looks)
	}
	gone := e.grab(t, "bbb")
	delete(e.dl.snaps, "bbb")
	e.now = e.now.Add(time.Hour)
	st.truth = errAway
	e.poll(t)
	if e.state(t, gone.ID).State != domain.StateQueued {
		t.Fatal("removed because of lost storage")
	}
	st.truth = nil
	e.poll(t)
	if e.state(t, gone.ID).State != domain.StateRemoved {
		t.Fatal("really removed")
	}
}

func TestAFinishedDownloadKeepsItsReason(t *testing.T) {
	e, st := storageEnv(t)
	d := e.grab(t, "aaa")
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.State = domain.StateCompleted })
	e.poll(t)
	if err := e.svc.Transition(ctx, d.ID, domain.StateImportPending, domain.ActorImport, "queued"); err != nil {
		t.Fatal(err)
	}
	st.away = errAway
	e.now = e.now.Add(ReannounceAfter)
	before := len(e.rec.Of(domain.EvDownloadCompleted))
	if err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	e.poll(t)
	if got := e.state(t, d.ID); got.State != domain.StateImportPending || got.StatusReason != "queued" {
		t.Fatalf("%+v", got)
	}
	if len(e.rec.Of(domain.EvDownloadCompleted)) != before {
		t.Fatal("an import that must wait is not handed over")
	}
	st.away = nil
	e.poll(t)
	if len(e.rec.Of(domain.EvDownloadCompleted)) != before+1 {
		t.Fatal("handed over once the storage is back")
	}
}

func TestNoGrabWhileTheStorageIsAway(t *testing.T) {
	e, st := storageEnv(t)
	st.away = errAway
	req := GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release("aaa"), Origin: domain.OriginInteractive}
	if _, err := e.svc.Grab(ctx, req); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
	if len(e.dl.snaps) != 0 || len(e.rec.Of(domain.EvGrabFailed)) != 0 {
		t.Fatal("nothing was sent, and the release did not fail")
	}
}

func TestWhatNeedsTheFilesWaits(t *testing.T) {
	e, dl, srv := controlEnv(t)
	st := &fakeStorage{}
	e.svc.d.Storage = st
	d := e.grab(t, "aaa")
	st.away = errAway
	p := "/api/v1/queue/" + strconv.FormatInt(d.ID, 10)
	before := len(dl.ops)
	run(t, srv, []step{
		{"POST", p + "/resume", "", 503, "storage_away"},
		{"POST", p + "/recheck", "", 503, "/movies is missing"},
		{"POST", p + "/category", `{"category":"x"}`, 503, "storage_away"},
		{"POST", p + "/retry-import", "", 503, "storage_away"},
	})
	if len(dl.ops) != before {
		t.Fatalf("sent %v", dl.ops[before:])
	}
	run(t, srv, []step{{"POST", p + "/reannounce", "", 200, ""}})
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{DeleteFiles: true}); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
	if err := e.svc.RemoveAs(ctx, d.ID, domain.ActorAutomation, "", "", RemoveOptions{DeleteFiles: true}); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{}); err != nil {
		t.Fatal("a removal that keeps the files goes on:", err)
	}
	st.away = nil
	bad := e.grab(t, "bbb")
	st.away = errAway
	if err := e.svc.RemoveAs(ctx, bad.ID, domain.ActorSafety, "", "", RemoveOptions{DeleteFiles: true}); err != nil {
		t.Fatal("the safety removal never waits:", err)
	}
}

func TestTheUsersPauseOutlivesTheOutage(t *testing.T) {
	e, dl, _ := controlEnv(t)
	st := &fakeStorage{}
	e.svc.d.Storage = st
	d := e.grab(t, "aaa")
	st.away = errAway
	if err := e.svc.Pause(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.PauseAll(ctx, "qb"); err != nil {
		t.Fatal(err)
	}
	want := []string{"qb:aaa", "qb:"}
	if !slices.Equal(st.released, want) {
		t.Fatalf("released %q, want %q", st.released, want)
	}
	dl.opErr = errors.New("refused")
	if e.svc.Pause(ctx, d.ID) == nil || e.svc.PauseAll(ctx, "qb") == nil {
		t.Fatal("no error")
	}
	if !slices.Equal(st.released, want) {
		t.Fatalf("nothing was paused, yet released %q", st.released)
	}
}

// A poll in which anything moved keeps the queue polling fast, whatever the
// other downloads do.
func TestWhatCountsAsMovement(t *testing.T) {
	e, st := storageEnv(t)
	for _, away := range []error{nil, errAway} {
		st.away = away
		for name, change := range map[string]func(*plugin.Snapshot){
			"nothing":    nil,
			"progress":   func(s *plugin.Snapshot) { s.Progress = 0.5 },
			"downloaded": func(s *plugin.Snapshot) { s.Downloaded = 7 },
		} {
			for moving := range 2 {
				group := make([]store.StoredDownload, 2)
				snaps := map[string]plugin.Snapshot{}
				for i, id := range []string{"a", "b"} {
					group[i].DownloadID, group[i].Kind, group[i].State, group[i].Size = id, domain.KindMovie, domain.StateDownloading, 9
					sn := plugin.Snapshot{DownloadID: id, State: domain.StateDownloading, Size: 9}
					if i == moving && change != nil {
						change(&sn)
					}
					snaps[id] = sn
				}
				if got := e.svc.applyAll(ctx, e.dl, group, snaps); got != (change != nil) {
					t.Errorf("%s of download %d, away %v: moved %v", name, moving, away, got)
				}
			}
		}
	}
}

func TestOnlyAFailedDownloadThatMayRunAgainMovesBack(t *testing.T) {
	e, st := storageEnv(t)
	at := time.Now()
	failed := store.StoredDownload{Download: domain.Download{Kind: domain.KindMovie, State: domain.StateFailed, CompletedAt: &at}, ContentPath: t.TempDir()}
	held, unfinished, nowhere, gone := failed, failed, failed, failed
	held.Held, unfinished.CompletedAt, nowhere.ContentPath, gone.ContentPath = true, nil, "", "/nowhere/x"
	st.away = errAway
	if again, err := e.svc.retryable(ctx, failed); again || !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(again, err)
	}
	st.away = nil
	if again, err := e.svc.retryable(ctx, failed); !again || err != nil {
		t.Fatal(again, err)
	}
	e.svc.d.PayloadExists = func(p string) bool { return p != "/nowhere/x" }
	for d, want := range map[*store.StoredDownload]error{&held: ErrHeld, &unfinished: ErrNotImportable, &nowhere: ErrNotImportable, &gone: ErrNotImportable} {
		if again, err := e.svc.retryable(ctx, *d); again || !errors.Is(err, want) {
			t.Error(again, err, want)
		}
	}
}

func TestDefaultsOfTheQueue(t *testing.T) {
	d := New(Deps{}).d
	if d.FastPoll != FastPoll || d.SlowPoll != SlowPoll || d.Log == nil || d.UIClients() != 0 || d.Storage.Away("") != nil || d.PayloadExists("/nowhere/x") {
		t.Fatalf("%+v", d)
	}
	log := slog.New(slog.DiscardHandler)
	d = New(Deps{FastPoll: 1, SlowPoll: 1, Log: log, PayloadExists: func(string) bool { return true }}).d
	if d.FastPoll != 1 || d.SlowPoll != 1 || d.Log != log || !d.PayloadExists("/nowhere/x") {
		t.Fatalf("%+v", d)
	}
}
