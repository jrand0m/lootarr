// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func (f *fedApp) syncJob(t *testing.T) domain.JobState {
	t.Helper()
	for _, j := range f.jobs.List() {
		if j.Name == keeper.SyncJob {
			return j
		}
	}
	t.Fatalf("job %s not registered", keeper.SyncJob)
	return domain.JobState{}
}

func TestTheTorrentSyncIsWired(t *testing.T) {
	cfg := federationConfig(t.TempDir(), false)
	cfg.TorrentLifecycle = config.TorrentLifecycle{Interval: time.Minute} // below the floor
	f := startFedApp(t, cfg)
	j := f.syncJob(t)
	if !j.Heavy || j.Interval != keeper.MinInterval {
		t.Fatalf("job: %+v", j)
	}
	testkit.Eventually(t, 2*time.Second, "the sync runs once at start", func() bool {
		return f.syncJob(t).LastFinish != nil
	})
	if f.syncJob(t).LastError != "" {
		t.Fatalf("a client without the capability is skipped: %+v", f.syncJob(t))
	}
	f.reconfigure(func(c *config.Config) { c.TorrentLifecycle.Interval = 20 * time.Minute })
	if j := f.syncJob(t); j.Interval != 20*time.Minute {
		t.Fatalf("the interval follows the config: %v", j.Interval)
	}
	next := *f.syncJob(t).NextRun
	f.reconfigure(func(*config.Config) {})
	if j := f.syncJob(t); !j.NextRun.Equal(next) {
		t.Fatalf("an unchanged interval keeps the next run: %v, was %v", j.NextRun, next)
	}
	first := *f.syncJob(t).LastFinish
	_, _ = f.bus.Publish(domain.Event{Type: domain.EvDownloadCompleted, Actor: "downloader",
		Data: domain.DownloadEventData{DownloadID: 424242}})
	testkit.Eventually(t, 2*time.Second, "a completed download runs the sync", func() bool {
		return f.syncJob(t).LastFinish.After(first)
	})
	if v := f.a.lifecycleOf(context.Background(), "a"); v.(keeper.LifecycleView).Supported {
		t.Fatalf("lifecycle view: %+v", v)
	}
	if code, body := testkit.Do(t, f.srv, "GET", "/api/v1/torrents", ""); code != 200 || body != "{\"items\":[]}\n" {
		t.Fatalf("the archive routes are mounted: %d %s", code, body)
	}
	if code, _ := testkit.Do(t, f.srv, "GET", "/api/v1/torrents/offers", ""); code != 200 {
		t.Fatalf("the offer routes are mounted: %d", code)
	}
}

func TestTheQueueAsksTheKeeper(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	d := store.StoredDownload{Download: domain.Download{ID: 1, Downloader: "a", DownloadID: "abc", State: domain.StateImported}}
	handled, _, err := disposer{f.a}.Prepare(ctx, d, domain.ActorUser)
	if err != nil || handled {
		t.Fatalf("a torrent the archive does not know: %v %v", handled, err)
	}
	if removed, kept, err := (disposer{f.a}).Finish(ctx, d); removed != 0 || kept != 0 || err != nil {
		t.Fatal("nothing to finish")
	}
	if _, ok := f.a.torrentOf(ctx, 1); ok {
		t.Fatal("no torrent record")
	}
	ids, err := f.a.d.Store.Torrents().Upsert(ctx, "a", []store.TorrentSeen{{InfoHash: "abc", Name: "x", Magnet: "magnet:?xt=urn:btih:abc",
		Private: true}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	must(t, f.a.d.Store.Torrents().Link(ctx, ids["abc"], 1))
	ref, ok := f.a.torrentOf(ctx, 1)
	if !ok || ref.ID != ids["abc"] || !ref.MagnetAvailable || !ref.Private || ref.Removal != nil {
		t.Fatalf("torrent ref: %+v %v", ref, ok)
	}
	must(t, f.a.d.Store.Torrents().MarkRemoved(ctx, ids["abc"], store.TorrentRemoval{Reason: "r"}))
	if ref, _ := f.a.torrentOf(ctx, 1); ref.Removal == nil {
		t.Fatalf("the removal travels: %+v", ref)
	}
}

func TestMediaFilesAreImportable(t *testing.T) {
	for _, tc := range []struct {
		rel  string
		want bool
	}{{"M/m.mkv", true}, {"A/01.flac", true}, {"B/book.epub", true}, {"M/sample.mkv", false}, {"M/m.nfo", false},
		{"M/m.srt", false}, {"A/booklet.pdf", false}, {"A/cover.jpg", false}} {
		if got := importableMedia(tc.rel, 10, 1000); got != tc.want {
			t.Errorf("%s: %v", tc.rel, got)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
