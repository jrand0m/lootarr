// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestUncheckedVerdicts(t *testing.T) {
	for v, want := range map[lifecycle.Verdict]bool{lifecycle.VerdictNone: true, lifecycle.VerdictChecking: true,
		lifecycle.VerdictInLibrary: false, lifecycle.VerdictOnlyCopy: false, lifecycle.VerdictUnknown: false} {
		if unchecked(v) != want {
			t.Errorf("%q: %v", v, !want)
		}
	}
}

// listed stores a record of the client's only torrent as a sync would,
// without its magnet when bare, and answers it with the survey of the
// client.
func (e *env) listed(bare bool) (store.TorrentRecord, survey) {
	e.t.Helper()
	sn := e.client.snaps[0]
	seen := seenOf(sn)
	if bare {
		seen.Magnet = ""
	}
	ids, err := e.st.Torrents().Upsert(e.ctx, "qb", []store.TorrentSeen{seen}, e.now)
	must(e.t, err)
	rec, err := e.svc.Torrent(e.ctx, ids[seen.InfoHash])
	must(e.t, err)
	return rec, survey{c: e.clients()[0], arch: e.client, snaps: map[string]plugin.Snapshot{seen.InfoHash: sn}}
}

func TestTheCleanupArchivesAMissingMagnetWithoutExportingAgain(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedStopped)
	rec, sv := e.listed(true)
	must(t, e.st.Torrents().PutMetadata(e.ctx, rec.ID, metainfo(tr.files), false, e.now))
	must(t, e.st.Torrents().SetFiles(e.ctx, rec.ID, tr.files))
	rec, err := e.svc.Torrent(e.ctx, rec.ID)
	must(t, err)
	got, why := e.svc.archiveFirst(e.ctx, sv, rec)
	if why != "" || got.Magnet == "" || len(e.client.exported) != 0 {
		t.Fatalf("why %q, magnet %q, exported %v", why, got.Magnet, e.client.exported)
	}
}

func TestTheCleanupExportsMissingMetadata(t *testing.T) {
	e := newEnv(t)
	e.movie("M", plugin.SeedStopped)
	rec, sv := e.listed(false)
	got, why := e.svc.archiveFirst(e.ctx, sv, rec)
	if why != "" || len(got.Files) == 0 || len(e.client.exported) != 1 {
		t.Fatalf("why %q, files %v, exported %v", why, got.Files, e.client.exported)
	}
}

func TestTheOutcomeReadsTheRecordedRemoval(t *testing.T) {
	e := newEnv(t)
	e.movie("M", plugin.SeedStopped)
	rec, _ := e.listed(false)
	rm := store.TorrentRemoval{At: e.now, FilesRemoved: 2}
	must(t, e.st.Torrents().RecordRemoval(e.ctx, rec.ID, rm))
	if o := e.svc.outcomeOf(e.ctx, CleanupOutcome{TorrentID: rec.ID}); o.Outcome != OutcomeKept {
		t.Fatalf("still in its client: %+v", o)
	}
	must(t, e.st.Torrents().MarkRemoved(e.ctx, rec.ID, rm))
	if o := e.svc.outcomeOf(e.ctx, CleanupOutcome{TorrentID: rec.ID}); o.Outcome != OutcomeRemoved || o.FilesRemoved != 2 || o.FilesKept != 0 {
		t.Fatalf("removed, every file deleted: %+v", o)
	}
}
