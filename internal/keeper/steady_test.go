// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// movie lists a finished movie torrent with a media file and an extra.
func (e *env) movie(name string, seed plugin.SeedPhase) torrent {
	return e.addTorrent(name, seed, map[string]string{name + "/m.mkv": content(3000), name + "/m.nfo": "info"})
}

// outcome is what a sync did to one torrent.
type outcome struct {
	removed  []string // client removals
	inClient bool
	cause    string
	kept     []string // files of the torrent still on disk
}

func (e *env) outcome(tr torrent) outcome {
	o := outcome{removed: e.client.removed, inClient: e.record(tr).InClient}
	if rm := e.record(tr).Removal; rm != nil {
		o.cause = rm.Cause
	}
	for _, f := range tr.files {
		if e.exists(filepath.Join(e.save, f.Path)) {
			o.kept = append(o.kept, f.Path)
		}
	}
	return o
}

func TestImportedAndStopped(t *testing.T) {
	for _, tc := range []struct {
		name     string
		setup    func(e *env, tr torrent, d int64)
		removed  string // "<deleteFiles>" or "" when left
		kept     []string
		cause    string
		fileKept int
		removedN int // files deleted
	}{
		{name: "hardlinked: the torrent goes, the file stays, the extra goes", removed: "false", kept: []string{"M/m.mkv"},
			cause: lifecycle.CauseImportedStopped, fileKept: 1, removedN: 1,
			setup: func(e *env, _ torrent, d int64) { e.hardlink("M/m.mkv", d, "M/m.mkv") }},
		{name: "a separate copy: the client deletes every file", removed: "true", cause: lifecycle.CauseImportedStopped, removedN: 2,
			setup: func(e *env, _ torrent, d int64) { e.libraryFile("M/m.mkv", content(3000), d, "M/m.mkv") }},
		{name: "only copy: kept", kept: []string{"M/m.mkv", "M/m.nfo"},
			setup: func(*env, torrent, int64) {}},
		{name: "a library copy that differs: kept", kept: []string{"M/m.mkv", "M/m.nfo"},
			setup: func(e *env, _ torrent, d int64) { e.libraryFile("M/m.mkv", patch(content(3000), 5, "!"), d, "M/m.mkv") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tr := e.movie("M", plugin.SeedStopped)
			d := e.download(tr, domain.StateImported, domain.KindMovie)
			tc.setup(e, tr, d.ID)
			lib := e.libraryState()
			e.sync()
			o := e.outcome(tr)
			want := []string{}
			if tc.removed != "" {
				want = []string{tr.hash + ":" + tc.removed}
			}
			if !slices.Equal(append([]string{}, o.removed...), want) || !slices.Equal(o.kept, tc.kept) || o.cause != tc.cause {
				t.Fatalf("outcome %+v, want removed %v kept %v cause %q", o, want, tc.kept, tc.cause)
			}
			if after := e.libraryState(); after != lib {
				t.Fatalf("the library changed:\n%s\n→\n%s", lib, after)
			}
			if tc.removed == "" {
				return
			}
			ev := e.rec.Of(domain.EvDownloadRemoved)
			data := ev[0].Data.(domain.DownloadEventData)
			if len(ev) != 1 || data.Cause != tc.cause || data.FilesKept != tc.fileKept || data.FilesRemoved != tc.removedN || data.Reason != "imported and stopped" {
				t.Fatalf("history: %+v", ev)
			}
			if n := strings.Count(e.logs.String(), "torrent removed"); n != 1 || strings.Contains(e.logs.String(), "magnet:") {
				t.Fatalf("one log line, no magnet:\n%s", e.logs.String())
			}
			if got, _, _ := e.st.Queue().Download(e.ctx, d.ID); got.State != domain.StateRemoved {
				t.Fatalf("download: %s", got.State)
			}
			if e.record(tr).Magnet == "" {
				t.Fatal("the magnet stays in the archive")
			}
		})
	}
}

func TestTorrentsTheRulesLeave(t *testing.T) {
	for _, tc := range []struct {
		name  string
		seed  plugin.SeedPhase
		state domain.DownloadState
		setup func(e *env, tr torrent, d *domain.Download)
	}{
		{name: "still seeding", seed: plugin.SeedActive, state: domain.StateImported},
		{name: "a keep-seeding category", seed: plugin.SeedStopped, state: domain.StateImported,
			setup: func(e *env, _ torrent, _ *domain.Download) { e.client.snaps[0].Category = "lan" }},
		{name: "partly imported", seed: plugin.SeedStopped, state: domain.StateImportBlocked},
		{name: "held", seed: plugin.SeedStopped, state: domain.StateImported,
			setup: func(_ *env, _ torrent, d *domain.Download) { d.Held = true }},
		{name: "automatic removal off", seed: plugin.SeedStopped, state: domain.StateImported,
			setup: func(e *env, _ torrent, _ *domain.Download) {
				e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: false}}
			}},
		{name: "a kind in shadow mode", seed: plugin.SeedStopped, state: domain.StateImported,
			setup: func(e *env, _ torrent, _ *domain.Download) {
				e.modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
			}},
		{name: "waiting for a seeding slot within the limit", seed: plugin.SeedQueued, state: domain.StateImported,
			setup: func(e *env, _ torrent, _ *domain.Download) { e.client.setup.SeedingTimeLimit = 73 * time.Hour }},
		{name: "a client that cannot be reached", seed: plugin.SeedStopped, state: domain.StateImported,
			setup: func(e *env, _ torrent, _ *domain.Download) { e.client.listErr = errBoom }},
		{name: "given up but held", seed: plugin.SeedNone, state: domain.StateFailed,
			setup: func(_ *env, _ torrent, d *domain.Download) { d.Held = true }},
		{name: "given up in a shadow kind", seed: plugin.SeedNone, state: domain.StateFailed,
			setup: func(e *env, _ torrent, _ *domain.Download) {
				e.modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
			}},
		{name: "removed by lootarr while its client still lists it", seed: plugin.SeedStopped, state: domain.StateRemoved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tr := e.movie("M", tc.seed)
			sd := e.download(tr, tc.state, domain.KindMovie)
			e.hardlink("M/m.mkv", sd.ID, "M/m.mkv")
			if tc.setup != nil {
				tc.setup(e, tr, &sd.Download)
				must(t, e.st.Queue().Save(e.ctx, sd))
			}
			lib := e.libraryState()
			e.sync()
			if len(e.client.removed) != 0 || len(e.q.untracked) != 0 || !e.exists(filepath.Join(e.save, "M/m.nfo")) {
				t.Fatalf("removed: %v %v", e.client.removed, e.q.untracked)
			}
			if e.libraryState() != lib {
				t.Fatal("the library changed")
			}
		})
	}
}

func TestATorrentWaitingForASeedingSlotPastTheLimitGoes(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedQueued) // finished 72h ago
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.hardlink("M/m.mkv", d.ID, "M/m.mkv")
	e.client.setup.SeedingTimeLimit = 72 * time.Hour
	e.sync()
	if o := e.outcome(tr); o.cause != lifecycle.CauseSeedQueueExpired || len(o.removed) != 1 {
		t.Fatalf("outcome: %+v", o)
	}
}

func TestAFixedSeedQueueLimitOverridesTheClients(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedQueued)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.hardlink("M/m.mkv", d.ID, "M/m.mkv")
	limit, err := config.ParseSeedQueueLimit("48h")
	must(t, err)
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: true, SeedQueueLimit: limit}}
	e.sync()
	if o := e.outcome(tr); o.cause != lifecycle.CauseSeedQueueExpired {
		t.Fatalf("outcome: %+v", o)
	}
	if v := e.svc.Lifecycle(e.ctx, "qb"); v.SeedQueueLimit != "48h0m0s" || v.EffectiveSeedQueueLimit != 48*3600 {
		t.Fatalf("view: %+v", v)
	}
	b, err := json.Marshal(e.svc.Lifecycle(e.ctx, "qb"))
	if err != nil || !strings.Contains(string(b), `"effectiveSeedQueueLimit":172800,`) {
		t.Fatalf("the limit travels in seconds: %s %v", b, err)
	}
}

func TestAClientSavingIntoTheLibraryLosesOnlyTheTorrent(t *testing.T) {
	e := newEnv(t)
	e.save = e.library
	tr := e.movie("M", plugin.SeedStopped)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.recordLibrary(filepath.Join(e.library, "M/m.mkv"), 3000, d.ID, "M/m.mkv")
	lib := e.libraryState()
	e.sync()
	if o := e.outcome(tr); !slices.Equal(o.removed, []string{tr.hash + ":false"}) || len(o.kept) != 2 {
		t.Fatalf("outcome: %+v", o)
	}
	if e.libraryState() != lib || !strings.Contains(e.logs.String(), "inside the library") {
		t.Fatalf("the library is untouched and a warning logged:\n%s", e.logs.String())
	}
}

func TestGivenUp(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("G", plugin.SeedNone, map[string]string{"G/part.mkv": content(500), "G/x.nfo": "n",
		"G/shared.mkv": content(700)})
	d := e.download(tr, domain.StateFailed, domain.KindMovie)
	e.hardlink("G/shared.mkv", 0, "G/shared.mkv")
	lib := e.libraryState()
	e.sync()
	o := e.outcome(tr)
	if !slices.Equal(o.removed, []string{tr.hash + ":false"}) || !slices.Equal(o.kept, []string{"G/shared.mkv"}) ||
		o.cause != lifecycle.CauseGivenUp {
		t.Fatalf("outcome: %+v", o)
	}
	ev := e.rec.Of(domain.EvDownloadRemoved)[0].Data.(domain.DownloadEventData)
	if ev.Reason != "lootarr gave up on this download" || ev.FilesRemoved != 2 || ev.FilesKept != 1 || ev.DownloadID != d.ID {
		t.Fatalf("history: %+v", ev)
	}
	if e.libraryState() != lib || e.record(tr).Magnet == "" {
		t.Fatal("the library is untouched and the magnet kept")
	}
	if e.record(tr).Verdict != "" {
		t.Fatal("a given-up check reads no contents and caches no verdict")
	}
}

func TestAGivenUpTorrentWithoutLibraryFilesGoesWithItsFiles(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("G", plugin.SeedNone, map[string]string{"G/part.mkv": content(500)})
	e.download(tr, domain.StateFailed, domain.KindMovie)
	e.sync()
	if o := e.outcome(tr); !slices.Equal(o.removed, []string{tr.hash + ":true"}) || len(o.kept) != 0 {
		t.Fatalf("outcome: %+v", o)
	}
}

func TestAGivenUpTorrentWaitsForItsFileList(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("G", plugin.SeedNone, map[string]string{"G/part.mkv": content(500)})
	e.client.exports[tr.hash] = nil // no metadata yet
	e.download(tr, domain.StateFailed, domain.KindMovie)
	e.sync()
	if len(e.client.removed) != 0 {
		t.Fatalf("removed without knowing its files: %v", e.client.removed)
	}
	e.client.snaps[0].NoMetadata = true // a magnet that never got its metadata has no files at all
	e.sync()
	if !slices.Equal(e.client.removed, []string{tr.hash + ":true"}) {
		t.Fatalf("removed: %v", e.client.removed)
	}
}

func TestATorrentLootarrDidNotGrabIsNeverRemovedByTheSync(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("Hand", plugin.SeedStopped)
	e.hardlink("Hand/m.mkv", 0, "Hand/m.mkv")
	e.sync()
	e.sync()
	if len(e.client.removed) != 0 || !e.record(tr).InClient {
		t.Fatalf("removed: %v", e.client.removed)
	}
}

func TestALibraryChangeIsSeenAtTheNextSync(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedStopped)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	if len(e.client.removed) != 0 || e.record(tr).Verdict != lifecycle.VerdictOnlyCopy {
		t.Fatalf("only copy: %v %s", e.client.removed, e.record(tr).Verdict)
	}
	e.libraryFile("M/m.mkv", content(3000), d.ID, "M/m.mkv")
	e.sync()
	if !slices.Equal(e.client.removed, []string{tr.hash + ":true"}) {
		t.Fatalf("removed: %v", e.client.removed)
	}
}

func TestTwoDownloadsOfOneTorrentBothLeave(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedStopped)
	first := e.download(tr, domain.StateImported, domain.KindMovie)
	second := e.download(tr, domain.StateImported, domain.KindMovie)
	e.hardlink("M/m.mkv", second.ID, "M/m.mkv")
	e.sync()
	for _, id := range []int64{first.ID, second.ID} {
		if d, _, _ := e.st.Queue().Download(e.ctx, id); d.State != domain.StateRemoved {
			t.Fatalf("download %d: %s", id, d.State)
		}
	}
	evs := e.rec.Of(domain.EvDownloadRemoved)
	if len(evs) != 2 || evs[0].Data.(domain.DownloadEventData).DownloadID != second.ID ||
		evs[0].Data.(domain.DownloadEventData).FilesKept != 1 || evs[1].Data.(domain.DownloadEventData).FilesKept != 0 {
		t.Fatalf("history: %+v", evs)
	}
}
