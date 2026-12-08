// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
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

func TestLootarrsDownloadsCarryTheirIdHandleAndPausedState(t *testing.T) {
	e := newEnv(t)
	d := e.grab(t, "aaaa")
	e.dl.set(d.DownloadID, func(s *plugin.Snapshot) { // the client writes the hash in its own case
		s.DownloadID, s.Name, s.State, s.Paused = strings.ToLower(d.DownloadID), "Example.2021.1080p.WEB-DL-GRP", domain.StateDownloading, true
	})
	e.dl.set("OTHER", func(s *plugin.Snapshot) { s.DownloadID, s.Name, s.State = "OTHER", "debian.iso", domain.StateQueued })
	got, err := e.svc.ClientTorrents(ctx)
	if err != nil || len(got.Torrents) != 2 {
		t.Fatal(got, err)
	}
	byName := map[string]ClientTorrent{}
	for _, tr := range got.Torrents {
		byName[tr.Name] = tr
	}
	mine, other := byName["Example.2021.1080p.WEB-DL-GRP"], byName["debian.iso"]
	if mine.Download != d.ID || mine.Handle != d.Handle || mine.Handle == "" || !mine.Paused || mine.Kind != domain.KindMovie {
		t.Fatalf("%+v", mine)
	}
	if other.Download != 0 || other.Handle != "" || other.Paused {
		t.Fatalf("%+v", other)
	}
	e.dl.listErr = errors.New("timeout")
	got, _ = e.svc.ClientTorrents(ctx)
	if len(got.Torrents) != 1 || !got.Torrents[0].Stale || got.Torrents[0].Download != d.ID || got.Torrents[0].Handle != d.Handle {
		t.Fatalf("a stale row keeps what opens its card: %+v", got.Torrents)
	}
}

// labeler answers labels for downloads by id and records what it was asked.
type labeler struct {
	labels map[int64]display.Labels
	err    error
	asked  []int64
}

func (l *labeler) Labels(_ context.Context, d store.StoredDownload) (display.Labels, string, error) {
	l.asked = append(l.asked, d.ID)
	if l.err != nil {
		return display.Labels{}, "", l.err
	}
	return l.labels[d.ID], fmt.Sprintf("/img/%d", d.ID), nil
}

// failingRepo cannot read a download.
type failingRepo struct{ Repo }

func (failingRepo) Download(context.Context, int64) (store.StoredDownload, bool, error) {
	return store.StoredDownload{}, true, errors.New("disk gone")
}

func TestDescribeNamesTheGivenDownloads(t *testing.T) {
	e := newEnv(t)
	a, b := e.grab(t, "aaaa"), e.grab(t, "bbbb")
	l := &labeler{labels: map[int64]display.Labels{a.ID: {Title: "Example", Year: 2021}}}
	e.svc.d.Labels = l
	items := []ClientTorrent{
		{Name: "Example.2020.1080p.WEB-DL-GRP", Kind: domain.KindMovie, Download: a.ID},
		{Name: "Some.Show.S02E07.720p.WEB.h264-GRP"},
	}
	got := e.svc.Describe(ctx, items)
	if got[0].Display.String() != "Example (2021)" || got[0].Picture != fmt.Sprintf("/img/%d", a.ID) {
		t.Fatalf("lootarr's download by the library's labels: %+v %s", got[0], got[0].Display)
	}
	if got[1].Display.String() != "Some Show S02E07" || got[1].Picture != "" {
		t.Fatalf("another torrent by its release: %+v", got[1])
	}
	if len(l.asked) != 1 || l.asked[0] != a.ID {
		t.Fatalf("labels only for the given managed items: %v (not %d)", l.asked, b.ID)
	}
	if items[0].Display != nil {
		t.Fatal("the given items are not changed")
	}
	l.err = errors.New("library busy")
	if got := e.svc.Describe(ctx, items[:1]); got[0].Display.String() != "Example (2020)" || got[0].Picture != "" {
		t.Fatalf("a labels failure falls back to the release: %+v", got[0])
	}
	e.svc.d.Labels = nil
	if got := e.svc.Describe(ctx, items[:1]); got[0].Display.String() != "Example (2020)" {
		t.Fatalf("no labeler: %+v", got[0])
	}
	e.svc.d.Labels = &labeler{labels: map[int64]display.Labels{0: {Title: "Wrong"}}}
	if got := e.svc.Describe(ctx, []ClientTorrent{{Name: "X.2020", Download: 999}}); got[0].Display.String() != "X (2020)" || got[0].Picture != "" {
		t.Fatalf("a download gone from the queue: %+v", got[0])
	}
	e.svc.d.Repo = failingRepo{e.svc.d.Repo}
	if got := e.svc.Describe(ctx, items[:1]); got[0].Display.String() != "Example (2020)" || got[0].Picture != "" {
		t.Fatalf("the queue cannot be read: %+v", got[0])
	}
}
