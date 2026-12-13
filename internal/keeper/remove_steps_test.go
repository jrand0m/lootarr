// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestARecheckSeesASizeChangeUnderTheSameTime(t *testing.T) {
	e := newEnv(t)
	path := filepath.Join(e.save, "M/m.nfo")
	e.write(path, "info")
	info, err := os.Lstat(path)
	must(t, err)
	f := lifecycle.FileVerdict{Path: "M/m.nfo", Size: info.Size() + 1, ModTime: info.ModTime()}
	if why := e.svc.recheck(e.ctx, e.save, path, f, nil); why != "changed since it was checked" {
		t.Fatalf("another size: %q", why)
	}
	f.Size = info.Size()
	if why := e.svc.recheck(e.ctx, e.save, path, f, nil); why != "" {
		t.Fatalf("unchanged: %q", why)
	}
}

func TestPruningLeavesAFolderWithAFileAndAMissingOne(t *testing.T) {
	e := newEnv(t)
	w := e.watchFS()
	e.write(filepath.Join(e.save, "M/Sub/x.nfo"), "n")
	e.svc.prune(filepath.Join(e.save, "M/Sub"), e.save, nil)
	e.svc.prune(filepath.Join(e.save, "Gone/Sub"), e.save, nil)
	if len(w.removes) != 0 {
		t.Fatalf("removed %q", w.removes)
	}
}

func TestAnUntrackedRemovalCountsAFileFailingTheRecheckAsKept(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Hand", plugin.SeedStopped, map[string]string{"Hand/m.mkv": content(3000), "Hand/m.nfo": "n"})
	e.hardlink("Hand/m.mkv", 0, "Hand/m.mkv")
	e.sync()
	rec := e.record(tr)
	files := e.svc.identify(e.ctx, &pass{budget: 1 << 30}, rec, nil, checkFull)
	disp := lifecycle.Dispose(files, false, []string{e.library}, rec.SavePath)
	p := newPlan(lifecycle.Decision{Cause: lifecycle.CauseCleanup, Reason: "cleanup"}, disp, 0, ByUser, e.now)
	e.write(filepath.Join(e.save, "Hand/m.nfo"), "changed") // fails the re-check
	must(t, e.svc.remove(e.ctx, rec, p, nil))
	evs := e.rec.Of(domain.EvTorrentRemoved)
	if len(evs) != 1 {
		t.Fatalf("history: %+v", evs)
	}
	if data := evs[0].Data.(domain.TorrentEventData); data.FilesRemoved != 0 || data.FilesKept != 2 {
		t.Fatalf("event: %+v", data)
	}
}
