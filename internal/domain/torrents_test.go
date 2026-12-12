// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTorrentEventsGoToHistoryAndTheStream(t *testing.T) {
	for typ, name := range map[EventType]string{EvTorrentRemoved: "torrent.removed", EvRedownloadOffered: "torrent.redownload_offered"} {
		if string(typ) != name || !typ.Known() || !typ.Persisted() || !typ.Streamed() {
			t.Errorf("%s: known %v, history %v, stream %v", name, typ.Known(), typ.Persisted(), typ.Streamed())
		}
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTorrentEventDataShape(t *testing.T) {
	got := jsonOf(t, TorrentEventData{TorrentID: 7, Client: "qb", InfoHash: "ab", Name: "Album", Reason: "imported and stopped",
		Cause: "cleanup", By: "user", FilesRemoved: 2, FilesKept: 3})
	want := `{"torrentId":7,"client":"qb","infoHash":"ab","name":"Album","reason":"imported and stopped","cause":"cleanup",` +
		`"by":"user","filesRemoved":2,"filesKept":3}`
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestRedownloadOfferDataShape(t *testing.T) {
	got := jsonOf(t, RedownloadOfferData{Offer: 4, TorrentID: 7, Name: "Album", Item: ItemRef{Kind: KindMusic, ID: 9},
		Path: "/music/a.flac"})
	want := `{"offerId":4,"torrentId":7,"name":"Album","item":` + jsonOf(t, ItemRef{Kind: KindMusic, ID: 9}) +
		`,"path":"/music/a.flac"}`
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestDownloadEventDataCountsFiles(t *testing.T) {
	if got := jsonOf(t, DownloadEventData{}); strings.Contains(got, "filesRemoved") || strings.Contains(got, "filesKept") {
		t.Fatalf("empty counts are shown: %s", got)
	}
	got := jsonOf(t, DownloadEventData{FilesRemoved: 1, FilesKept: 2})
	if !strings.Contains(got, `"filesRemoved":1`) || !strings.Contains(got, `"filesKept":2`) {
		t.Fatalf("counts missing: %s", got)
	}
}
