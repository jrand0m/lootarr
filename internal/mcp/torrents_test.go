// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
)

func (f *fakeDownloaders) ClientTorrents(context.Context) (queue.TorrentList, error) {
	return queue.TorrentList{Torrents: []queue.ClientTorrent{
		{Client: "qbit", ID: "a", Name: "Show.S01", State: "downloading", Speed: 2_000_000, Kind: domain.KindTV, Download: 1, Handle: "k7m2"},
		{Client: "qbit", ID: "b", Name: "debian.iso", State: "seeding", UpSpeed: 40_000, Paused: true},
		{Client: "sab", ID: "c", Name: "Film", State: "downloading", Speed: 1_000_000, Stale: true, Download: 2, Handle: "abcd"},
	}, Unreachable: []domain.ObjectKey{"sab", "nzb"}}, nil
}

// Describe names the items as the queue does, a picture for lootarr's, and
// records how many it was given.
func (f *fakeDownloaders) Describe(_ context.Context, items []queue.ClientTorrent) []queue.ClientTorrent {
	f.described = append(f.described, len(items))
	out := make([]queue.ClientTorrent, len(items))
	for i, t := range items {
		d := display.FromRelease(t.Name, t.Kind)
		t.Display = &d
		if t.Download != 0 {
			t.Picture = "https://img.example/" + t.ID
		}
		out[i] = t
	}
	return out
}

// torrentsOf calls list_client_torrents and decodes its output.
func torrentsOf(t *testing.T, h *harness, args map[string]any) ClientTorrentsOut {
	t.Helper()
	out := h.ok(t, "list_client_torrents", args)
	var got ClientTorrentsOut
	b, _ := json.Marshal(out.Data)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func ids(items []queue.ClientTorrent) string {
	var out []string
	for _, t := range items {
		out = append(out, t.ID)
	}
	return strings.Join(out, ",")
}

func TestListClientTorrentsFiltersBeforePaging(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"handle": "k7m2"}, "a"},
		{map[string]any{"handle": " #K7M2 "}, "a"},
		{map[string]any{"handle": "zzzz"}, ""},
		{map[string]any{"downloadIds": []int64{2, 1}}, "a,c"},
		{map[string]any{"downloadIds": []int64{0}}, ""}, // other torrents have no id
		{map[string]any{"downloadIds": []int64{1}, "handle": "abcd"}, ""},
		{map[string]any{"query": "DEBIAN"}, "b"},
		{map[string]any{"query": "show s01"}, "a"}, // the display name
		{map[string]any{"managed": true}, "a,c"},
		{map[string]any{"managed": false}, "b"},
		{map[string]any{"paused": true}, "b"},
		{map[string]any{"paused": false}, "a,c"},
		{map[string]any{"managed": true, "paused": false, "downloader": "sab"}, "c"},
		{map[string]any{"managed": true, "limit": 1, "cursor": "1"}, "c"},
	}
	for _, c := range cases {
		got := torrentsOf(t, h, c.args)
		if ids(got.Items) != c.want || got.Matched != len(got.Items) && c.args["limit"] == nil {
			t.Errorf("%v: %s (matched %d), want %s", c.args, ids(got.Items), got.Matched, c.want)
		}
	}
	got := torrentsOf(t, h, map[string]any{"handle": "k7m2"})
	if got.Total != 3 || got.Counts["downloading"] != 2 || got.DownSpeed != 3_000_000 || got.Matched != 1 {
		t.Fatalf("the summary stays over every torrent: %+v", got)
	}
	got = torrentsOf(t, h, map[string]any{"managed": true, "limit": 1})
	if got.Matched != 2 || got.NextCursor != "1" || len(got.Items) != 1 {
		t.Fatalf("matched counts the filtered list, not the page: %+v", got)
	}
	got = torrentsOf(t, h, map[string]any{"downloader": "qbit", "managed": false})
	if got.Total != 2 || got.Matched != 1 {
		t.Fatalf("the summary follows the client filter: %+v", got)
	}
	h.fails(t, "list_client_torrents", map[string]any{"handle": "k7"}, "handle")
	h.fails(t, "list_client_torrents", map[string]any{"handle": "k7m2!"}, "handle")
	many := make([]int64, 51)
	h.fails(t, "list_client_torrents", map[string]any{"downloadIds": many}, "downloadIds")
	torrentsOf(t, h, map[string]any{"downloadIds": many[:50]})
}

func TestListClientTorrentsDescribesOnlyThePage(t *testing.T) {
	h := newHarness(t)
	h.dl.described = nil
	got := torrentsOf(t, h, map[string]any{"limit": 2})
	if len(h.dl.described) != 1 || h.dl.described[0] != 2 {
		t.Fatalf("labels are read for the listed page only: %v", h.dl.described)
	}
	a, b := got.Items[0], got.Items[1]
	if a.Display == nil || a.Display.String() != "Show S01" || a.Picture == "" || a.Handle != "k7m2" || a.Download != 1 {
		t.Fatalf("lootarr's download: %+v", a)
	}
	if b.Display == nil || b.Picture != "" || b.Handle != "" || b.Download != 0 || !b.Paused {
		t.Fatalf("another torrent: %+v", b)
	}
	for _, tool := range h.s.Tools() {
		if tool.Name == "list_client_torrents" && !strings.Contains(tool.Description, "filter by handle, ids, text, managed or paused") {
			t.Fatalf("description: %s", tool.Description)
		}
	}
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
