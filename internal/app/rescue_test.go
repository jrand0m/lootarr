// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestRescueIsWiredAndIdleWithNothingPrioritised(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	found := false
	for _, j := range f.jobs.List() {
		if j.Name == rescuer.Job {
			found = true
			if j.Enabled || j.Interval != time.Minute {
				t.Fatalf("watch = %+v", j)
			}
		}
	}
	if !found {
		t.Fatal("the watch is not registered")
	}
	if f.a.rescued() == nil || len(f.a.rescued()) != 0 {
		t.Fatalf("rescued = %v", f.a.rescued())
	}
	if (&App{}).rescued() != nil {
		t.Fatal("no rescuer, nothing rescued")
	}
	for _, j := range f.a.rescueJobs() {
		if err := j.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRescueQueueAndKinds(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	st := f.a.d.Store
	movie := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	_, d, err := st.Queue().CreateGrab(ctx, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{movie}, Downloader: "a",
		DownloadID: "h", Decision: domain.Decision{Resolution: 2160}},
		domain.Download{Downloader: "a", DownloadID: "h", Kind: domain.KindMovie, State: domain.StateQueued, Protocol: domain.ProtoTorrent,
			AddedAt: time.Now(), Links: []domain.DownloadLink{{Item: movie, Status: domain.LinkPending}}})
	if err != nil {
		t.Fatal(err)
	}
	rec := f.bus.Subscribe(16, func(et domain.EventType) bool { return et == domain.EvDownloadRemoved })
	defer rec.Close()
	q, k := rescueQueue{f.a}, rescueKinds{f.a}
	if got, ok, err := q.Download(ctx, d.ID); err != nil || !ok || got.ID != d.ID {
		t.Fatalf("download = %v %v", ok, err)
	}
	if all, err := q.Unfinished(ctx); err != nil || len(all) != 1 {
		t.Fatalf("unfinished = %v %v", all, err)
	}
	if l, err := q.Level(ctx, d); err != nil || l != (rescue.Level{Name: "2160p", Rank: 4}) {
		t.Fatalf("level = %+v %v", l, err)
	}
	u, item, err := k.Unit(ctx, d)
	if err != nil || !reflect.DeepEqual(u, rescue.Unit{Kind: domain.KindMovie, MovieID: 1}) || item.Ref != movie {
		t.Fatalf("unit = %+v %+v %v", u, item, err)
	}
	if err := q.Supersede(ctx, d.ID, "imported first"); err != nil {
		t.Fatal(err)
	}
	if all, _ := q.Unfinished(ctx); len(all) != 0 {
		t.Fatalf("the loser stayed: %v", all)
	}
	wait, cancel := context.WithTimeout(ctx, 30*time.Second) // only a bound for a failing test
	defer cancel()
	ev, err := rec.Next(wait)
	if data, _ := ev.Data.(domain.DownloadEventData); err != nil || !data.FilesDeleted || data.Blocklist || data.Cause != queue.CauseSuperseded {
		t.Fatalf("removed = %+v %v", ev.Data, err)
	}

	music := d
	music.Kind = domain.KindMusic
	if u, _, err := k.Unit(ctx, music); err != nil || u.AlbumID != 1 || u.Kind != domain.KindMusic {
		t.Fatalf("album unit = %+v %v", u, err)
	}
	book := d
	book.Kind = domain.KindBook
	if _, _, err := k.Unit(ctx, book); !errors.Is(err, errNoRescueKind) {
		t.Fatalf("book: %v", err)
	}
	if _, _, err := k.Unit(ctx, store.StoredDownload{}); !errors.Is(err, errNoRescueKind) {
		t.Fatalf("no links: %v", err)
	}
	if _, _, err := k.Search(ctx, rescue.Unit{Kind: domain.KindBook}, 0, false); !errors.Is(err, errNoRescueKind) {
		t.Fatalf("search a book: %v", err)
	}
	if _, _, err := k.Grab(ctx, rescue.Unit{Kind: domain.KindBook}, domain.Release{}, automation.HintGrab{}); !errors.Is(err, errNoRescueKind) {
		t.Fatalf("grab a book: %v", err)
	}
	for _, u := range []rescue.Unit{{Kind: domain.KindMovie, MovieID: 99}, {Kind: domain.KindMusic, AlbumID: 99},
		{Kind: domain.KindTV, EpisodeID: 99}, {Kind: domain.KindTV, SeriesID: 99, Season: 1}} {
		if _, _, err := k.Search(ctx, u, 0, true); err == nil {
			t.Errorf("search of a missing %+v", u)
		}
		if _, _, err := k.Grab(ctx, u, domain.Release{Title: "x"}, automation.HintGrab{}); err == nil {
			t.Errorf("grab of a missing %+v", u)
		}
	}
}

func TestRescueTVUnits(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	ctx := context.Background()
	ser, _, err := f.a.d.Store.TV().AddSeries(ctx, domain.Series{TMDBID: 1, Title: "Show", RootFolder: "/tv", Path: "/tv/Show", ProfileKey: "any",
		Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll, Tags: []string{}}, nil,
		[]domain.Episode{{Season: 1, Number: 1}, {Season: 1, Number: 2}, {Season: 2, Number: 1}})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := f.a.d.Store.TV().Episodes(ctx, ser.ID)
	if err != nil || len(eps) != 3 {
		t.Fatalf("episodes %v %v", eps, err)
	}
	dl := func(ids ...int64) store.StoredDownload {
		d := store.StoredDownload{Download: domain.Download{Kind: domain.KindTV}}
		for _, id := range ids {
			d.Links = append(d.Links, domain.DownloadLink{Item: domain.ItemRef{Kind: domain.KindTV, ID: id}})
		}
		return d
	}
	k := rescueKinds{f.a}
	u, item, err := k.Unit(ctx, dl(eps[0].ID))
	if err != nil || !reflect.DeepEqual(u, rescue.Unit{Kind: domain.KindTV, SeriesID: ser.ID, Season: 1, EpisodeID: eps[0].ID}) ||
		item.Title != "Show S01E01" {
		t.Fatalf("episode = %+v %+v %v", u, item, err)
	}
	u, item, err = k.Unit(ctx, dl(eps[0].ID, eps[1].ID))
	if err != nil || !reflect.DeepEqual(u, rescue.Unit{Kind: domain.KindTV, SeriesID: ser.ID, Season: 1}) || item.Title != "Show" {
		t.Fatalf("season = %+v %+v %v", u, item, err)
	}
	u, _, err = k.Unit(ctx, dl(eps[2].ID, eps[0].ID))
	if err != nil || !reflect.DeepEqual(u, rescue.Unit{Kind: domain.KindTV, SeriesID: ser.ID, Season: 1, Seasons: []int{1, 2}}) {
		t.Fatalf("multi-season = %+v %v", u, err)
	}
	if _, _, err := k.Unit(ctx, dl(424242)); err == nil {
		t.Fatal("a missing episode")
	}
	for _, u := range []rescue.Unit{{Kind: domain.KindTV, EpisodeID: eps[0].ID}, {Kind: domain.KindTV, SeriesID: ser.ID, Season: 1}} {
		if _, _, err := k.Search(ctx, u, 0, false); err != nil {
			t.Errorf("search %+v: %v", u, err)
		}
	}
}

func TestCollectedKeepsDecidedReleases(t *testing.T) {
	var c collected
	_ = c.Record("not a release")
	_ = c.Record(automation.Decided{Release: domain.Release{ID: "r"}})
	if len(c.ds) != 1 || c.ds[0].Release.ID != "r" || c.Error("ix", errors.New("x")) != nil {
		t.Fatalf("collected = %+v", c.ds)
	}
}

func TestTheAssistantToolsReachTheRescue(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	res, err := f.a.MCP.Invoke(context.Background(), "chatbot:phone", "list_priorities", nil)
	if err != nil || res.Data.(rescuer.Listing).Max != 3 {
		t.Fatalf("list = %+v %v", res, err)
	}
}
