// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// watched rebuilds the keeper with a folder that can be taken away.
func (e *env) watched(folder string) *bool {
	gone := true
	e.deps.Storage = testkit.TakeAway(&gone, folder)
	e.svc = New(e.deps)
	return &gone
}

func TestNoTorrentIsRemovedWhileStorageIsAway(t *testing.T) {
	for _, name := range []string{"save folder", "library"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			gone := e.watched(map[string]string{"save folder": e.save, "library": e.library}[name])
			tr, _ := e.season()
			e.sync()
			if _, planned := e.planOf(tr); planned || len(e.client.removed) != 0 || e.record(tr).Verdict != lifecycle.VerdictNone {
				t.Fatalf("judged without its files: %+v", e.record(tr))
			}
			*gone = false
			e.sync()
			if e.record(tr).Removal == nil {
				t.Fatal("removed once the files are there")
			}
		})
	}
}

func TestAPausedTorrentIsNotDoneSeeding(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.season()
	paused := true
	e.deps.Paused = func(c domain.ObjectKey, hash string) bool { return paused && c == "qb" && hash == tr.hash }
	e.svc = New(e.deps)
	e.sync()
	if len(e.client.removed) != 0 {
		t.Fatal("lootarr paused it itself: it only looks stopped")
	}
	paused = false
	e.sync()
	if e.record(tr).Removal == nil {
		t.Fatal("a torrent that really stopped goes")
	}
}

func TestAPendingRemovalWaitsForItsStorage(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.season()
	e.q.removeErr = errBoom
	e.sync()
	e.q.removeErr = nil
	gone := e.watched(e.save)
	e.sync()
	if p, pending := e.planOf(tr); !pending || p.Step != StepPlanned {
		t.Fatalf("%+v %v", p, pending)
	}
	*gone = false
	e.sync()
	if _, pending := e.planOf(tr); pending {
		t.Fatal("goes on when the storage is back")
	}
}

func TestTheCleanupWaitsForItsStorage(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	gone := e.watched(e.save)
	if v := e.view(true); v.Checking != 5 {
		t.Fatalf("nothing can be checked: %d", v.Checking)
	}
	*gone = false
	e.view(true)
	*gone = true
	if _, err := e.svc.ConfirmCleanup(e.ctx, "qb", lifecycle.GroupImportedStopped, 1, nil); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
	if len(e.client.removed) != 0 {
		t.Fatal("removed")
	}
}

func TestTheRepeatReportLeavesOutWhatCannotBeRead(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("M", plugin.SeedStopped, map[string]string{"M/m.mkv": content(3000)})
	e.withShelf(map[string]lifecycle.Coverage{"M": coveredAs("Film (2001)")})
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: false}}
	gone := e.watched(e.save)
	e.sync()
	rep, err := e.svc.Repeats(e.ctx, "")
	must(t, err)
	if len(rep.Torrents) != 0 {
		t.Fatalf("%+v", rep.Torrents)
	}
	*gone = false
	rep, err = e.svc.Repeats(e.ctx, "")
	must(t, err)
	if !slices.ContainsFunc(rep.Torrents, func(r RepeatEntry) bool { return r.Name == "M" }) {
		t.Fatalf("%+v", rep.Torrents)
	}
}
