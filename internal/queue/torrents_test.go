// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestClientTorrentsListEveryCategoryAndMarkWhatLootarrManages(t *testing.T) {
	e := newEnv(t)
	d := e.grab(t, "aaaa") // lootarr's own: a movie in its category
	old, recent := time.Unix(1000, 0), time.Unix(2000, 0)
	e.dl.set(strings.ToLower(d.DownloadID), func(s *plugin.Snapshot) {
		s.Name, s.State, s.Progress, s.Speed, s.ETASeconds = "Example.2021", domain.StateDownloading, 0.4, 3e6, 600
	})
	e.dl.set("LINUX", func(s *plugin.Snapshot) { // someone else's, another category
		s.DownloadID, s.Name, s.Category, s.State, s.Progress, s.UpSpeed, s.LastActivityAt = "LINUX", "debian.iso", "isos", domain.StateCompleted, 1, 50_000, &old
	})
	e.dl.set("DONE", func(s *plugin.Snapshot) {
		s.DownloadID, s.Name, s.State, s.Progress, s.LastActivityAt = "DONE", "old.mkv", domain.StateCompleted, 1, &recent
	})
	e.dl.set("WAIT", func(s *plugin.Snapshot) {
		s.DownloadID, s.Name, s.State, s.LastActivityAt = "WAIT", "later.mkv", domain.StateQueued, &old
	})
	broken := newDL()
	broken.listErr = errors.New("connection refused")
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}, {Key: "box", Impl: broken}}}

	got, err := e.svc.ClientTorrents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tr := range got.Torrents {
		names = append(names, tr.Name+"/"+tr.State+"/"+string(tr.Kind))
	}
	// active first (downloading, then seeding), then by last activity, newest first
	want := []string{"Example.2021/downloading/movie", "debian.iso/seeding/", "old.mkv/completed/", "later.mkv/queued/"}
	if len(names) != len(want) {
		t.Fatalf("%v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("%v", names)
		}
	}
	if got.Torrents[0].Client != "qb" || got.Torrents[0].Speed != 3e6 || got.Torrents[0].ETASeconds != 600 || got.Torrents[1].Category != "isos" {
		t.Fatalf("%+v", got.Torrents[:2])
	}
	if len(got.Unreachable) != 1 || got.Unreachable[0] != "box" {
		t.Fatalf("%v", got.Unreachable)
	}
}

func TestAnUnreachableClientShowsLootarrsLastKnownState(t *testing.T) {
	e := newEnv(t)
	d := e.grab(t, "bbbb")
	stored, _, _ := e.st.Queue().Download(ctx, d.ID)
	stored.Title, stored.State, stored.Progress = "Kept", domain.StateDownloading, 0.7
	_ = e.st.Queue().Save(ctx, stored)
	e.dl.listErr = errors.New("timeout")
	got, err := e.svc.ClientTorrents(ctx)
	if err != nil || len(got.Torrents) != 1 || !got.Torrents[0].Stale || got.Torrents[0].Name != "Kept" ||
		got.Torrents[0].Kind != domain.KindMovie || got.Torrents[0].Progress != 0.7 || got.Unreachable[0] != "qb" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestTorrentState(t *testing.T) {
	cases := map[string]plugin.Snapshot{
		"seeding":     {State: domain.StateCompleted, UpSpeed: 1},
		"completed":   {State: domain.StateCompleted},
		"downloading": {State: domain.StateDownloading},
	}
	for want, s := range cases {
		if got := torrentState(s); got != want {
			t.Errorf("%+v → %s", s, got)
		}
	}
}

func TestSortTorrentsByActivity(t *testing.T) {
	recent, old := time.Unix(2000, 0), time.Unix(1000, 0)
	list := []ClientTorrent{
		{Name: "idle-old", State: "queued", LastActivityAt: &old},
		{Name: "idle-new", State: "completed", LastActivityAt: &recent},
		{Name: "seed", State: "completed", UpSpeed: 1, LastActivityAt: &recent},
		{Name: "stalled-moving", State: "stalled", Speed: 1},
		{Name: "dl-still", State: "downloading", LastActivityAt: &old},
		{Name: "idle-b", State: "queued"},
		{Name: "idle-a", State: "queued"},
		{Name: "twin", Client: "first", State: "queued"},
		{Name: "twin", Client: "second", State: "queued"},
	}
	SortTorrents(list)
	var got []string
	for _, x := range list {
		got = append(got, x.Name+string(x.Client))
	}
	want := "dl-still stalled-moving seed idle-new idle-old idle-a idle-b twinfirst twinsecond"
	if strings.Join(got, " ") != want {
		t.Fatalf("%v", got)
	}
}
