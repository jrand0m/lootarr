// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestNewFillsDefaults(t *testing.T) {
	st := testkit.Store(t)
	svc := New(Deps{Torrents: st.Torrents(), Library: st.Library(), Downloads: st.Queue()})
	if err := svc.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc.OnEvent(context.Background(), domain.Event{Type: domain.EvDownloadCompleted}) // no scheduler: nothing to run
	v := svc.Lifecycle(context.Background(), "qb")
	if v.Supported || !v.AutoRemove || v.SeedQueueLimit != "client" || len(v.KeepSeeding) != 2 {
		t.Fatalf("defaults: %+v", v)
	}
	if svc.d.Blocks != DefaultBlocks || svc.d.BlockSize != DefaultBlockSize || svc.d.MissingGrace != queue.MissingGrace {
		t.Fatalf("comparison defaults: %d %d %v", svc.d.Blocks, svc.d.BlockSize, svc.d.MissingGrace)
	}
	if !svc.d.Importable("x.nfo", 1, 2) || svc.d.Roots() != nil || svc.d.Clients() != nil {
		t.Fatal("edges must default to harmless stand-ins")
	}
}

func TestDefaultConfigAndInterval(t *testing.T) {
	c := DefaultConfig()
	if c.Interval != 15*time.Minute || c.CompareRate != 64<<20 || c.CompareBudget != 32<<30 || c.ExportsPerRun != 100 {
		t.Fatalf("defaults: %+v", c)
	}
	for _, tc := range []struct{ in, want time.Duration }{{0, MinInterval}, {MinInterval - 1, MinInterval},
		{MinInterval, MinInterval}, {time.Hour, time.Hour}} {
		if got := Interval(config.TorrentLifecycle{Interval: tc.in}); got != tc.want {
			t.Errorf("Interval(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestDownloadCompletedRunsTheSyncNow(t *testing.T) {
	e := newEnv(t)
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadCompleted})
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvItemAdded})
	if len(e.jobs.ran) != 1 || e.jobs.ran[0] != SyncJob {
		t.Fatalf("jobs run: %v", e.jobs.ran)
	}
}

func TestEventsNamesTheHandledTypes(t *testing.T) {
	for _, tc := range []struct {
		t    domain.EventType
		want bool
	}{{domain.EvDownloadCompleted, true}, {domain.EvDownloadRemoved, true}, {domain.EvFileDeleted, true},
		{domain.EvDownloadFailed, false}} {
		if Events(tc.t) != tc.want {
			t.Errorf("Events(%s) = %v", tc.t, !tc.want)
		}
	}
	e := newEnv(t)
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvFileDeleted}) // the offers' hook: nothing yet
}

func TestSyncIsANoOpForClientsThatCannotArchive(t *testing.T) {
	e := newEnv(t)
	e.plain = true
	e.addTorrent("Plain", plugin.SeedStopped, map[string]string{"Plain/a.mkv": "aaaa"})
	e.sync()
	if e.client.lists != 0 {
		t.Fatalf("a client without the capability must not be listed: %d", e.client.lists)
	}
	recs, err := e.st.Torrents().ByClient(e.ctx, "qb")
	if err != nil || len(recs) != 0 {
		t.Fatalf("records: %v %v", recs, err)
	}
	if v := e.svc.Lifecycle(e.ctx, "qb"); v.Supported {
		t.Fatalf("view: %+v", v)
	}
}

func TestTorrentOfDownload(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Mine", plugin.SeedActive, map[string]string{"Mine/a.mkv": "aaaa"})
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	if _, err := e.svc.TorrentOfDownload(e.ctx, d.ID); err != ErrNotFound {
		t.Fatalf("before the sync: %v", err)
	}
	e.sync()
	rec, err := e.svc.TorrentOfDownload(e.ctx, d.ID)
	if err != nil || rec.InfoHash != tr.hash {
		t.Fatalf("after the sync: %+v %v", rec, err)
	}
}

func TestPacerHoldsReadsToTheRate(t *testing.T) {
	now := t0
	var slept []time.Duration
	p := &Pacer{Rate: func() int64 { return 100 }, Now: func() time.Time { return now },
		Sleep: func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }}
	ctx := context.Background()
	must(t, p.Wait(ctx, 100)) // 1 s worth, at once
	now = now.Add(500 * time.Millisecond)
	must(t, p.Wait(ctx, 50))        // due at 1.5 s, now 0.5 s
	now = now.Add(10 * time.Second) // idle: no credit carries over
	must(t, p.Wait(ctx, 100))
	if len(slept) != 3 || slept[0] != time.Second || slept[1] != time.Second || slept[2] != time.Second {
		t.Fatalf("sleeps: %v", slept)
	}
	off := &Pacer{Rate: func() int64 { return 0 }, Now: func() time.Time { return now },
		Sleep: func(context.Context, time.Duration) error { t.Fatal("no limit must not sleep"); return nil }}
	must(t, off.Wait(ctx, 1<<30))
}

func TestSleepStopsWithTheContext(t *testing.T) {
	must(t, sleep(context.Background(), -time.Second))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleep(ctx, time.Hour); err == nil {
		t.Fatal("a cancelled sleep must fail")
	}
}

func TestPacerHoldsEvenTheSlowestRate(t *testing.T) {
	var slept []time.Duration
	p := &Pacer{Rate: func() int64 { return 1 }, Now: func() time.Time { return t0 },
		Sleep: func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }}
	must(t, p.Wait(context.Background(), 2))
	if len(slept) != 1 || slept[0] != 2*time.Second {
		t.Fatalf("sleeps: %v", slept)
	}
}

func TestAnUnknownClientIsNotSupported(t *testing.T) {
	e := newEnv(t)
	if v := e.svc.Lifecycle(e.ctx, "other"); v.Supported {
		t.Fatal("a client that is not configured has no lifecycle")
	}
}
