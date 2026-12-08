// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

type pollSeen struct{ calls [][]store.StoredDownload }

func (p *pollSeen) hook(_ context.Context, active []store.StoredDownload) {
	p.calls = append(p.calls, active)
}

func withAfterPoll(t *testing.T) (*env, *pollSeen) {
	t.Helper()
	e := newEnv(t)
	seen := &pollSeen{}
	e.svc = New(Deps{Repo: e.st.Queue(), Plugins: &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}}},
		Pub: e.rec, Jobs: e.jobs, Now: func() time.Time { return e.now }, AfterPoll: seen.hook,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return e, seen
}

func TestAfterPollRunsOncePerPollWithTheActiveDownloads(t *testing.T) {
	e, seen := withAfterPoll(t)
	d := e.grab(t, "aaaa")
	e.dl.set("aaaa", func(s *plugin.Snapshot) { s.State = domain.StateDownloading; s.Seeders = 3 })

	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if len(seen.calls) != 1 || len(seen.calls[0]) != 1 {
		t.Fatalf("calls = %v", seen.calls)
	}
	got := seen.calls[0][0]
	if got.ID != d.ID || got.State != domain.StateDownloading || got.Seeders != 3 {
		t.Fatalf("hook saw %+v, want the polled download", got.Download)
	}
	_ = e.svc.Poll(ctx)
	if len(seen.calls) != 2 {
		t.Fatalf("second poll: %d calls", len(seen.calls))
	}
}

func TestAfterPollNeverRunsWhilePollingIsOff(t *testing.T) {
	e, seen := withAfterPoll(t)
	_ = e.svc.Poll(ctx) // nothing active: polling goes off
	if len(seen.calls) != 0 {
		t.Fatalf("hook ran with nothing to poll: %v", seen.calls)
	}
	if e.jobs.enabled == nil || *e.jobs.enabled {
		t.Fatal("polling should be off")
	}
}

func TestPollWithoutAfterPollStillWorks(t *testing.T) {
	e := newEnv(t)
	e.grab(t, "bbbb")
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
}
