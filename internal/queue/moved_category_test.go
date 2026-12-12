// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// A download moved to another category in the client stays lootarr's: the
// poll finds it by its id, follows it to completion and never marks it
// removed.
func TestDownloadInAnotherCategoryIsFollowed(t *testing.T) {
	e := newEnv(t)
	e.dl.category = "movies"
	d := e.grab(t, "aaa")
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.Category, s.State, s.Progress = "radarr", domain.StateCompleted, 1 })
	e.now = e.now.Add(MissingGrace + time.Second)
	_ = e.svc.Poll(ctx)
	_ = e.svc.Sweep(ctx)
	got, _ := e.svc.Get(ctx, d.ID)
	if got.State == domain.StateRemoved || got.Category != "radarr" || got.Progress != 1 {
		t.Fatalf("%s %q %v", got.State, got.Category, got.Progress)
	}
	if len(e.rec.Of(domain.EvDownloadRemoved)) != 0 || len(e.rec.Of(domain.EvDownloadCompleted)) == 0 {
		t.Fatal("a moved download completes, it is not removed")
	}
}

// The unfiltered listing runs only when the category listing missed one of
// lootarr's downloads, and adds only lootarr's own downloads.
func TestUnfilteredListingOnlyWhenMissing(t *testing.T) {
	e := newEnv(t)
	e.dl.category = "movies"
	e.grab(t, "aaa")
	e.dl.snaps["zzz"] = plugin.Snapshot{DownloadID: "zzz", Category: "other", State: domain.StateCompleted}
	e.dl.lists = nil
	_ = e.svc.Poll(ctx)
	for _, n := range e.dl.lists {
		if n == 0 {
			t.Fatal("no unfiltered listing while every download is in its category")
		}
	}
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.Category = "radarr" })
	e.dl.lists = nil
	_ = e.svc.Poll(ctx)
	if !slices.Contains(e.dl.lists, 0) {
		t.Fatalf("a missed download is looked up unfiltered: %v", e.dl.lists)
	}
	if list, _ := e.svc.d.Repo.Downloads(ctx, domain.StateQueued, domain.StateCompleted); len(list) != 1 {
		t.Fatalf("the client's other downloads stay out: %d", len(list))
	}
}

// A failing unfiltered listing leaves the download as it was: a hiccup never
// marks it removed.
func TestUnfilteredListingFailureKeepsDownload(t *testing.T) {
	e := newEnv(t)
	e.dl.category = "movies"
	d := e.grab(t, "aaa")
	e.dl.set("aaa", func(s *plugin.Snapshot) { s.Category = "radarr" })
	e.now = e.now.Add(MissingGrace + time.Second)
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: &failAll{e.dl}}}}
	_ = e.svc.Sweep(ctx)
	got, _ := e.svc.Get(ctx, d.ID)
	if got.State == domain.StateRemoved {
		t.Fatal("a failed lookup marks nothing removed")
	}
}

// failAll fails every unfiltered listing.
type failAll struct{ *fakeDL }

func (f *failAll) List(c context.Context, cats []string) ([]plugin.Snapshot, error) {
	if len(cats) == 0 {
		return nil, errors.New("down")
	}
	return f.fakeDL.List(c, cats)
}
