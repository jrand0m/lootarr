// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// prepare asks Prepare and fails unless it answers handled and
// clientDeletes as wanted, without an error.
func (e *env) prepare(d store.StoredDownload, handled, clientDeletes bool) {
	e.t.Helper()
	h, cd, err := e.svc.Prepare(e.ctx, d, domain.ActorUser)
	if err != nil || h != handled || cd != clientDeletes {
		e.t.Fatalf("Prepare: handled %v clientDeletes %v err %v, want %v %v", h, cd, err, handled, clientDeletes)
	}
}

// finish asks Finish and fails unless it answers removed and kept without an
// error.
func (e *env) finish(d store.StoredDownload, removed, kept int) {
	e.t.Helper()
	r, k, err := e.svc.Finish(e.ctx, d)
	if err != nil || r != removed || k != kept {
		e.t.Fatalf("Finish: %d removed %d kept err %v, want %d %d", r, k, err, removed, kept)
	}
}

func TestPrepareAndFinishReadOnlyTheDownloadsOwnClient(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedActive)
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	ids, err := e.st.Torrents().Upsert(e.ctx, "sab", []store.TorrentSeen{{InfoHash: tr.hash, Name: tr.name}}, t0)
	must(t, err)
	must(t, e.svc.savePlan(e.ctx, ids[tr.hash], RemovalPlan{Mode: lifecycle.ModeClientDeletes, Download: d.ID,
		Step: StepFilesDeleted, Removed: 5}))
	e.prepare(d, false, false) // another client's record and plan are not this download's
	e.finish(d, 0, 0)
	e.sync()
	e.prepare(d, false, false) // its own record, but the download did not reach the import
}

func TestFinishCountsOnlyThePlansOwnDownload(t *testing.T) {
	e := newEnv(t)
	e.cfg.Clients = nil
	tr := e.movie("M", plugin.SeedActive)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	must(t, e.svc.savePlan(e.ctx, e.record(tr).ID, RemovalPlan{Download: d.ID, Step: StepFilesDeleted,
		Removed: 2, Kept: 1, Failed: 1}))
	other := d
	other.ID = d.ID + 1
	e.finish(other, 0, 0)
	e.finish(d, 2, 2)
}

func TestFilesOfPrefersTheStoredList(t *testing.T) {
	e := newEnv(t)
	e.client.files["h"] = []plugin.FileEntry{{Path: "/b.mkv", Size: 2}}
	c := e.clients()[0]
	stored := []lifecycle.File{{Path: "a.mkv", Size: 1}}
	if got := e.svc.filesOf(e.ctx, c, store.TorrentRecord{InfoHash: "h", Files: stored}); !slices.Equal(got, stored) {
		t.Fatalf("one stored file: %+v", got)
	}
	if got := e.svc.filesOf(e.ctx, c, store.TorrentRecord{InfoHash: "h"}); !slices.Equal(got, []lifecycle.File{{Path: "b.mkv", Size: 2}}) {
		t.Fatalf("none stored: %+v", got)
	}
}
