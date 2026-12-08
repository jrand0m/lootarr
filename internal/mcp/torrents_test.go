// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
)

func (f *fakeDownloaders) ClientTorrents(context.Context) (queue.TorrentList, error) {
	return queue.TorrentList{Torrents: []queue.ClientTorrent{
		{Client: "qbit", ID: "a", Name: "Show.S01", State: "downloading", Speed: 2_000_000, Kind: domain.KindTV},
		{Client: "qbit", ID: "b", Name: "debian.iso", State: "seeding", UpSpeed: 40_000},
		{Client: "sab", ID: "c", Name: "Film", State: "downloading", Speed: 1_000_000, Stale: true},
	}, Unreachable: []domain.ObjectKey{"sab", "nzb"}}, nil
}

func TestListClientTorrentsPagesAndSummarisesEveryTorrent(t *testing.T) {
	h := newHarness(t)
	out := h.ok(t, "list_client_torrents", map[string]any{"limit": 2}, "3 torrents in the download clients (more: pass cursor \"2\")")
	var got ClientTorrentsOut
	b, _ := json.Marshal(out.Data)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.NextCursor != "2" || got.Total != 3 || got.Counts["downloading"] != 2 || got.Counts["seeding"] != 1 ||
		got.DownSpeed != 3_000_000 || got.UpSpeed != 40_000 || len(got.Unreachable) != 2 || got.Items[0].Kind != domain.KindTV {
		t.Fatalf("%+v", got)
	}
	out = h.ok(t, "list_client_torrents", map[string]any{"downloader": "sab"}, "1 torrents in the download clients")
	b, _ = json.Marshal(out.Data)
	got = ClientTorrentsOut{}
	_ = json.Unmarshal(b, &got)
	if got.Total != 1 || got.Items[0].Name != "Film" || !got.Items[0].Stale || got.Counts["seeding"] != 0 || got.NextCursor != "" || got.Items[0].Kind != "" ||
		len(got.Unreachable) != 1 || got.Unreachable[0] != "sab" {
		t.Fatalf("filtered: %+v", got)
	}
	h.fails(t, "list_client_torrents", map[string]any{"cursor": "x"}, "cursor")
}
