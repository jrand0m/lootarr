// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestAStalledEpisodeIsFetchedFromAPeer(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	fn.lib.KnowSeries(1399, map[int]int{1: 2})
	fn.receive(fn.from("ee").Add(key2(t, "tv:tmdb:1399")))
	series, ok := fn.lib.TV().ByTMDB(1399)
	if !ok {
		t.Fatal("series not applied")
	}
	eps, _ := fn.lib.TV().Episodes(bg, series.ID)
	fn.peer.hold("tv:tmdb:1399", "S01E01", "Show.S01E01.1080p")
	d := store.StoredDownload{Download: domain.Download{Downloader: "qbit", DownloadID: "tv", Protocol: domain.ProtoTorrent,
		Kind: domain.KindTV, State: domain.StateStalled, AddedAt: fn.clock.Now().Add(-72 * time.Hour),
		Links: []domain.DownloadLink{{Item: eps[0].Ref(), Status: domain.LinkPending}}}}
	d.ID = fn.q.Put(d, domain.Grab{Kind: domain.KindTV, ItemRefs: []domain.ItemRef{eps[0].Ref()}})
	fn.s.AfterPoll(bg, []store.StoredDownload{d})
	_, grabbed, _ := fn.f.snapshot()
	if len(grabbed) != 1 || grabbed[0].Payload.URL != peerdl.PeerURL("ee", "tv:tmdb:1399", "S01E01", d.ID) {
		t.Fatalf("grabbed %+v", grabbed)
	}
}
