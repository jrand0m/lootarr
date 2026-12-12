// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
)

// envPlugins are the env's client as the queue sees it.
type envPlugins struct{ e *env }

func (p envPlugins) Indexer(domain.ObjectKey) (plugin.Indexer, bool) { return nil, false }
func (p envPlugins) Downloaders() []queue.Downloader                 { return p.e.clients() }

// withRealQueue drives removals through the queue itself.
func (e *env) withRealQueue() {
	q := queue.New(queue.Deps{Repo: e.st.Queue(), Plugins: envPlugins{e}, Pub: e.rec, Disposer: e.svc,
		Modes: func(k domain.MediaKind) domain.KindMode { return e.modes.Of(k) }, Log: e.svc.d.Log})
	e.svc.d.Queue = q
}

func TestTheSyncRemovesThroughTheQueue(t *testing.T) {
	e := newEnv(t)
	e.withRealQueue()
	tr, d := e.season()
	lib := e.libraryState()
	e.sync()
	if !slices.Equal(e.client.removed, []string{tr.hash + ":false"}) || !slices.Equal(e.outcome(tr).kept, []string{"S/e1.mkv"}) {
		t.Fatalf("removed %v outcome %+v", e.client.removed, e.outcome(tr))
	}
	evs := e.rec.Of(domain.EvDownloadRemoved)
	if len(evs) != 1 {
		t.Fatalf("history: %+v", e.rec.All())
	}
	data := evs[0].Data.(domain.DownloadEventData)
	if data.DownloadID != d.ID || data.Cause != lifecycle.CauseImportedStopped || data.Reason != "imported and stopped" ||
		data.FilesRemoved != 2 || data.FilesKept != 1 || !data.FilesDeleted || evs[0].Actor != "automation" {
		t.Fatalf("history: %+v", data)
	}
	if !strings.Contains(e.logs.String(), "torrent removed") || e.libraryState() != lib {
		t.Fatalf("log:\n%s", e.logs.String())
	}
	if rm := e.record(tr).Removal; rm == nil || rm.FilesRemoved != 2 || rm.FilesKept != 1 {
		t.Fatalf("removal: %+v", rm)
	}
}

func TestAUsersRemovalThroughTheQueueKeepsTheLibrarysFiles(t *testing.T) {
	e := newEnv(t)
	e.withRealQueue()
	tr := e.movie("M", plugin.SeedActive)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.hardlink("M/m.mkv", d.ID, "M/m.mkv")
	e.sync()
	lib := e.libraryState()
	must(t, e.svc.d.Queue.(*queue.Service).Remove(e.ctx, d.ID, queue.RemoveOptions{DeleteFiles: true}))
	if !slices.Equal(e.client.removed, []string{tr.hash + ":false"}) || !slices.Equal(e.outcome(tr).kept, []string{"M/m.mkv"}) ||
		e.libraryState() != lib {
		t.Fatalf("removed %v outcome %+v", e.client.removed, e.outcome(tr))
	}
}
