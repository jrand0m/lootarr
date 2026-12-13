// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestLinkedItemsNameEachItemOnce(t *testing.T) {
	a, b := domain.ItemRef{Kind: domain.KindMovie, ID: 7}, domain.ItemRef{Kind: domain.KindTV, ID: 8}
	ds := []store.StoredDownload{{Download: domain.Download{Links: []domain.DownloadLink{{Item: a}, {Item: b}}}},
		{Download: domain.Download{Links: []domain.DownloadLink{{Item: a}}}}}
	if got := linkedItems(ds); !slices.Equal(got, []domain.ItemRef{a, b}) {
		t.Fatalf("items %v", got)
	}
}

func TestTheRepeatReportNeedsAShelfAndSkipsAPlannedRemoval(t *testing.T) {
	e := newEnv(t)
	tr, _ := e.skipped("Gone")
	e.sync()
	report := func() []RepeatEntry {
		rep, err := e.svc.Repeats(e.ctx, "")
		must(t, err)
		return rep.Torrents
	}
	if got := report(); len(got) != 0 {
		t.Fatalf("without a shelf: %+v", got)
	}
	e.withShelf(map[string]lifecycle.Coverage{"Gone": coveredAs("Film (2001)")})
	if got := report(); len(got) != 1 {
		t.Fatalf("with a shelf: %+v", got)
	}
	must(t, e.st.Torrents().SetPlan(e.ctx, e.record(tr).ID, []byte(`{"step":"planned"}`)))
	if got := report(); len(got) != 0 {
		t.Fatalf("a removal under way: %+v", got)
	}
}

func TestTheRepeatReportCoversEveryClient(t *testing.T) {
	e := newEnv(t)
	other := &archClient{plainClient: &plainClient{}, exports: map[string][]byte{}, exportErr: map[string]error{},
		files: map[string][]plugin.FileEntry{}}
	e.deps.Clients = func() []queue.Downloader {
		return []queue.Downloader{{Key: "qb", Impl: e.client}, {Key: "tr", Impl: other}}
	}
	e.withShelf(nil)
	rep, err := e.svc.Repeats(e.ctx, "")
	must(t, err)
	if len(rep.Clients) != 2 || rep.Clients[1].Client != "tr" {
		t.Fatalf("clients %+v", rep.Clients)
	}
}
