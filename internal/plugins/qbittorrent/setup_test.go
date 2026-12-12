// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package qbittorrent

import (
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestRecheckingAFinishedTorrentIsNotComplete(t *testing.T) {
	f := newFake(t, "v5.0.1")
	f.put("c1", map[string]any{"name": "Checking", "category": "movies", "state": "checkingUP", "progress": 1,
		"save_path": "/dl", "content_path": "/dl/Checking"})
	f.put("c2", map[string]any{"name": "Resuming", "category": "movies", "state": "checkingResumeData", "progress": 1,
		"save_path": "/dl", "content_path": "/dl/Resuming"})
	snaps, err := newClient(t, f, nil).List(t.Context(), []string{"movies"})
	if err != nil || len(snaps) != 2 {
		t.Fatal(err, snaps)
	}
	for _, s := range snaps {
		if s.State != domain.StateDownloading || len(s.Files) != 0 {
			t.Errorf("%s: state %s files %v, want downloading with no files to import", s.DownloadID, s.State, s.Files)
		}
	}
}

func TestSetupNamesTheLimitThatRemovesTorrents(t *testing.T) {
	cases := []struct {
		name  string
		prefs map[string]any
		want  string // RemovesAtLimit; "" = never removes
	}{
		{"ratio, remove", map[string]any{"max_ratio_enabled": true, "max_ratio": 2.25, "max_ratio_act": 1}, "ratio 2.25"},
		{"seeding time, remove with files", map[string]any{"max_seeding_time_enabled": true, "max_seeding_time": 1440, "max_ratio_act": 3}, "a seeding time of 1440 minutes"},
		{"inactive time, remove", map[string]any{"max_inactive_seeding_time_enabled": true, "max_inactive_seeding_time": 60, "max_ratio_act": 1}, "an inactive seeding time of 60 minutes"},
		{"two limits, remove", map[string]any{"max_ratio_enabled": true, "max_ratio": 1.0, "max_seeding_time_enabled": true, "max_seeding_time": 30, "max_ratio_act": 1}, "ratio 1 or a seeding time of 30 minutes"},
		{"ratio, pause", map[string]any{"max_ratio_enabled": true, "max_ratio": 2.0, "max_ratio_act": 0}, ""},
		{"ratio, super seeding", map[string]any{"max_ratio_enabled": true, "max_ratio": 2.0, "max_ratio_act": 2}, ""},
		{"no limit, remove", map[string]any{"max_ratio_act": 1}, ""},
	}
	for _, tc := range cases {
		f := newFake(t, "v5.0.1")
		f.prefs = tc.prefs
		cs, err := newClient(t, f, nil).Setup(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if cs.RemovesAtLimit != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, cs.RemovesAtLimit, tc.want)
		}
	}
}

func TestSetupListsTheSavePathsInLootarrsView(t *testing.T) {
	f := newFake(t, "v5.0.1")
	f.prefs = map[string]any{"save_path": "/downloads"}
	f.categories["tv"] = "/downloads/tv"
	f.categories["movies"] = ""
	f.categories["other"] = "/elsewhere"
	cs, err := newClient(t, f, plugin.Settings{"pathMap": []any{"/downloads=/mnt/dl"}}).Setup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cs.SavePaths, ",") != "/mnt/dl,/mnt/dl/tv" {
		t.Errorf("save paths %v", cs.SavePaths)
	}
}

func TestSetupFailsWhenThePreferencesCannotBeRead(t *testing.T) {
	f := newFake(t, "v5.0.1")
	if _, err := newClient(t, f, nil).Setup(t.Context()); err == nil {
		t.Fatal("unreadable preferences must be an error")
	}
}

func TestTrackerlessMagnetIsRefusedWhileDHTIsOff(t *testing.T) {
	trackerless := magnetPayload()
	withTracker := plugin.Payload{Kind: "magnet", URL: trackerless.URL + "&tr=udp%3A%2F%2Ftracker.example%3A1337"}
	cases := []struct {
		name    string
		prefs   map[string]any
		payload plugin.Payload
		refused bool
	}{
		{"dht off, no tracker", map[string]any{"dht": false}, trackerless, true},
		{"dht off, tracker", map[string]any{"dht": false}, withTracker, false},
		{"dht on, no tracker", map[string]any{"dht": true}, trackerless, false},
		{"preferences unreadable", nil, trackerless, false},
	}
	for _, tc := range cases {
		f := newFake(t, "v5.0.1")
		f.prefs = tc.prefs
		_, err := newClient(t, f, nil).Add(t.Context(), plugin.AddRequest{Payload: tc.payload})
		if tc.refused != (err != nil) || tc.refused != (len(f.forms) == 0) {
			t.Errorf("%s: err %v, forms sent %d", tc.name, err, len(f.forms))
		}
		if tc.refused && (plugin.ClassOf(err) != plugin.ClassConfig || !strings.Contains(err.Error(), "DHT")) {
			t.Errorf("%s: %v, want a config error naming DHT", tc.name, err)
		}
	}
}

func TestSetupReadsTheSeedingTimeLimit(t *testing.T) {
	cases := []struct {
		name  string
		prefs map[string]any
		want  time.Duration
	}{
		{"on", map[string]any{"max_seeding_time_enabled": true, "max_seeding_time": 1440}, 24 * time.Hour},
		{"on, one minute", map[string]any{"max_seeding_time_enabled": true, "max_seeding_time": 1}, time.Minute},
		{"on, no limit value", map[string]any{"max_seeding_time_enabled": true, "max_seeding_time": -1}, 0},
		{"off", map[string]any{"max_seeding_time_enabled": false, "max_seeding_time": 1440}, 0},
		{"absent", map[string]any{}, 0},
	}
	for _, tc := range cases {
		f := newFake(t, "v5.0.1")
		f.prefs = tc.prefs
		cs, err := newClient(t, f, nil).Setup(t.Context())
		if err != nil || cs.SeedingTimeLimit != tc.want {
			t.Errorf("%s: %v %v, want %v", tc.name, cs.SeedingTimeLimit, err, tc.want)
		}
	}
}
