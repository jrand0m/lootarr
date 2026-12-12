// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Every tool's hints as clients see them in tools/list: W write (not read-only),
// D destructive, I idempotent, O open world (reaches providers or indexers).
var wantHints = map[string]string{
	"find_media": "---O", "get_media_details": "---O", "request_movie": "W-IO", "request_show": "W-IO", "request_music": "W-IO",
	"request_book": "W-I-", "request_status": "----", "cancel_request": "WDI-",
	"search_library": "----", "get_item": "----", "list_wanted": "----", "get_calendar": "----",
	"get_history": "----", "get_health": "----", "search_releases": "---O", "list_profiles": "----",
	"list_root_folders": "----", "set_monitored": "W-I-", "start_search": "W---", "rescan_item": "W-IO",
	"list_downloaders": "----", "get_queue": "----", "list_client_torrents": "----", "get_download": "----",
	"set_download_priority": "W-I-", "set_download_category": "W-I-", "remove_download": "WDI-",
	"set_speed_limits": "W-I-", "toggle_alt_speed": "W---", "test_downloader": "----", "test_indexer": "---O", "check_root_folders": "----",
	"grab_release": "W--O", "add_download_url": "W--O", "pause_download": "W-I-", "resume_download": "W-I-",
	"recheck_download": "W-I-", "reannounce_download": "W-I-", "retry_import": "W-I-",
	"pause_all": "W-I-", "resume_all": "W-I-", "list_plugins": "----", "list_profile_providers": "----", "get_federation_status": "----",
	"downplay_stalled": "W---", "list_priorities": "----", "prioritize_download": "W-I-", "stop_priority": "W-I-",
	"answer_priority": "W---", "list_priority_releases": "----", "grab_priority_release": "W--O",
	"list_torrent_archive": "----", "get_torrent": "----", "torrent_cleanup": "----", "confirm_torrent_cleanup": "WD--",
	"redownload_release": "W---", "list_redownload_offers": "----", "answer_redownload_offer": "W---",
}

func TestToolHintsAsListed(t *testing.T) {
	h := newHarness(t)
	var r struct {
		Tools []struct {
			Name        string `json:"name"`
			Annotations struct {
				ReadOnly    bool `json:"readOnlyHint"`
				Destructive bool `json:"destructiveHint"`
				Idempotent  bool `json:"idempotentHint"`
				OpenWorld   bool `json:"openWorldHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(h.rpc(t, "tools/list", nil).Result, &r); err != nil {
		t.Fatal(err)
	}
	flag := func(on bool, c string) string {
		if on {
			return c
		}
		return "-"
	}
	got := map[string]string{}
	for _, tl := range r.Tools {
		a := tl.Annotations
		w := !a.ReadOnly
		if !w && !a.Idempotent {
			t.Errorf("%s: a read-only tool is idempotent", tl.Name)
		}
		got[tl.Name] = flag(w, "W") + flag(a.Destructive, "D") + flag(w && a.Idempotent, "I") + flag(a.OpenWorld, "O")
	}
	for name, want := range wantHints {
		if got[name] != want {
			t.Errorf("%s: hints %q, want %q", name, got[name], want)
		}
	}
	if len(got) != len(wantHints) {
		t.Errorf("%d tools listed, %d expected", len(got), len(wantHints))
	}
}

func TestInitializeCapabilitiesExactly(t *testing.T) {
	h := newHarness(t)
	var r struct {
		Capabilities map[string]map[string]bool `json:"capabilities"`
		ServerInfo   map[string]string          `json:"serverInfo"`
	}
	if err := json.Unmarshal(h.rpc(t, "initialize", map[string]any{"protocolVersion": "2025-06-18"}).Result, &r); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]bool{
		"tools":     {"listChanged": false},
		"resources": {"subscribe": true, "listChanged": false},
		"prompts":   {"listChanged": false},
	}
	if !reflect.DeepEqual(r.Capabilities, want) {
		t.Fatalf("capabilities %v", r.Capabilities)
	}
	if r.ServerInfo["name"] != "lootarr" || r.ServerInfo["title"] != "lootarr" {
		t.Fatalf("serverInfo %v", r.ServerInfo)
	}
}
