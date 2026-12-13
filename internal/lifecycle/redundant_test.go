// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// repeat is a finished, stopped torrent of a download the import skipped.
func repeat() lifecycle.Torrent {
	return lifecycle.Torrent{
		Record: lifecycle.Record{ID: 2, Client: "qbt", InfoHash: hexHash, Name: "Show.S01E02.720p", Category: "tv",
			SavePath: "/downloads", Size: 100, Phase: lifecycle.PhaseStopped, CompletedOn: at(72 * time.Hour)},
		Downloads: []lifecycle.DownloadView{dl(10, domain.StateImportBlocked)},
	}
}

func repeatSettings() lifecycle.ClientSettings {
	s := settings()
	s.RemoveRedundant = true
	s.KindCategories = map[string]domain.MediaKind{"tv": domain.KindTV, "movies": domain.KindMovie, "music": domain.KindMusic}
	return s
}

func TestRedundantCandidate(t *testing.T) {
	check := lifecycle.Decision{Action: lifecycle.ActCheck, Cause: lifecycle.CauseRedundant}
	for _, tc := range []struct {
		name string
		edit func(*lifecycle.Torrent, *lifecycle.ClientSettings)
		want lifecycle.Decision
		kind domain.MediaKind
	}{
		{"a skipped repeat is checked", nil, check, domain.KindTV},
		{"a torrent lootarr did not grab is checked", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads, t.Category = nil, "music"
		}, check, domain.KindMusic},
		{"still seeding is checked too", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseSeeding },
			check, domain.KindTV},
		{"waiting for a seeding slot is checked too", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseSeedQueued },
			check, domain.KindTV},
		{"client not supported", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.Supported = false },
			leave("the client cannot report torrents"), ""},
		{"automatic removal off", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.AutoRemove = false },
			leave("automatic removal is off"), ""},
		{"repeat removal off", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.RemoveRedundant = false },
			leave("repeat removal is off"), ""},
		{"the lan category", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Category = "lan" },
			leave("kept seeding"), ""},
		{"a category lootarr files nothing under", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Category = "radarr" },
			leave("not in a media category of lootarr"), ""},
		{"held", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Downloads[0].Held = true },
			leave("on hold"), ""},
		{"kind not active", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Downloads[0].KindActive = false },
			leave("media kind not active"), ""},
		{"not finished", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseStalled },
			leave("not finished in the client"), ""},
		{"imported", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Downloads[0].State = domain.StateImported },
			leave("not skipped by the import"), ""},
		{"one of two downloads importing", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateImporting))
		}, leave("not skipped by the import"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr, s := repeat(), repeatSettings()
			if tc.edit != nil {
				tc.edit(&tr, &s)
			}
			got, kind := lifecycle.RedundantCandidate(tr, s)
			if got != tc.want || kind != tc.kind {
				t.Fatalf("got %+v %q, want %+v %q", got, kind, tc.want, tc.kind)
			}
		})
	}
}

func covered() lifecycle.Coverage {
	return lifecycle.Coverage{State: lifecycle.CoverCovered, Items: []string{"Show S01E02"}, Why: "the library has webdl-1080p, as good as hdtv-720p"}
}

func TestRedundantVerdict(t *testing.T) {
	remove := lifecycle.Decision{Action: lifecycle.ActRemoveRedundant, Cause: lifecycle.CauseRedundant,
		Reason: "repeat download of Show S01E02: the library has webdl-1080p, as good as hdtv-720p"}
	rule := lifecycle.SeedRule{Tracker: "tracker.example", Time: 72 * time.Hour, Ratio: 1}
	for _, tc := range []struct {
		name  string
		edit  func(*lifecycle.Torrent, *lifecycle.Coverage, *lifecycle.ClientSettings)
		want  lifecycle.Decision
		group lifecycle.RepeatGroup
	}{
		{"covered and public: removed", nil, remove, lifecycle.RepeatRemove},
		{"covered, public, still seeding: removed", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			t.Phase = lifecycle.PhaseSeeding
		}, remove, lifecycle.RepeatRemove},
		{"several items are named", func(_ *lifecycle.Torrent, c *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			c.Items = []string{"Show S01E01", "Show S01E02"}
		}, lifecycle.Decision{Action: lifecycle.ActRemoveRedundant, Cause: lifecycle.CauseRedundant,
			Reason: "repeat download of Show S01E01, Show S01E02: the library has webdl-1080p, as good as hdtv-720p"}, lifecycle.RepeatRemove},
		{"not covered: kept with the reason", func(_ *lifecycle.Torrent, c *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			c.State, c.Why = lifecycle.CoverNotCovered, "bluray-1080p is better than the library's webdl-1080p"
		}, leave("bluray-1080p is better than the library's webdl-1080p"), lifecycle.RepeatKept},
		{"unmatched: needs assignment", func(_ *lifecycle.Torrent, c *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			c.State, c.Why = lifecycle.CoverUnmatched, "the name matches no library item"
		}, leave("the name matches no library item"), lifecycle.RepeatAssign},
		{"ambiguous: needs assignment", func(_ *lifecycle.Torrent, c *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			c.State, c.Why = lifecycle.CoverAmbiguous, "the name matches 2 library items"
		}, leave("the name matches 2 library items"), lifecycle.RepeatAssign},
		{"private, no rule, seeding: waits for the client", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			t.Private, t.Phase = true, lifecycle.PhaseSeeding
		}, leave("private torrent: waiting for its client to stop seeding it"), lifecycle.RepeatWaiting},
		{"private, no rule, stopped: removed", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, _ *lifecycle.ClientSettings) {
			t.Private = true
		}, remove, lifecycle.RepeatRemove},
		{"a rule not met", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers, t.SeedingTime, t.Ratio = []string{"udp://tracker.example:6969"}, 10*time.Hour, 0.4
			s.SeedRules = []lifecycle.SeedRule{rule}
		}, leave("seeding obligation of tracker.example: seeded 10h0m0s of 72h0m0s, ratio 0.40 of 1.00"), lifecycle.RepeatWaiting},
		{"a rule met by time", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers, t.SeedingTime = []string{"udp://tracker.example:6969"}, 72*time.Hour
			s.SeedRules = []lifecycle.SeedRule{rule}
		}, remove, lifecycle.RepeatRemove},
		{"a rule met by ratio", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers, t.Ratio = []string{"https://tracker.example/announce"}, 1
			s.SeedRules = []lifecycle.SeedRule{rule}
		}, remove, lifecycle.RepeatRemove},
		{"a rule of a sub-domain applies", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers = []string{"udp://bt.tracker.example:80"}
			s.SeedRules = []lifecycle.SeedRule{{Tracker: "tracker.example", Time: time.Hour}}
		}, leave("seeding obligation of tracker.example: seeded 0s of 1h0m0s"), lifecycle.RepeatWaiting},
		{"any seeding time sets the rule", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers = []string{"udp://tracker.example:1"}
			s.SeedRules = []lifecycle.SeedRule{{Tracker: "tracker.example", Time: time.Nanosecond}}
		}, leave("seeding obligation of tracker.example: seeded 0s of 1ns"), lifecycle.RepeatWaiting},
		{"a rule with only a ratio", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers, t.SeedingTime = []string{"udp://tracker.example:1"}, 1000*time.Hour
			s.SeedRules = []lifecycle.SeedRule{{Tracker: "tracker.example", Ratio: 2}}
		}, leave("seeding obligation of tracker.example: ratio 0.00 of 2.00"), lifecycle.RepeatWaiting},
		{"a rule with neither", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers, t.Private, t.Phase = []string{"udp://tracker.example:1"}, true, lifecycle.PhaseSeeding
			s.SeedRules = []lifecycle.SeedRule{{Tracker: "tracker.example"}}
		}, remove, lifecycle.RepeatRemove},
		{"a rule of another tracker does not apply", func(t *lifecycle.Torrent, _ *lifecycle.Coverage, s *lifecycle.ClientSettings) {
			t.Trackers = []string{"udp://nottracker.example:1", "::bad"}
			s.SeedRules = []lifecycle.SeedRule{rule}
		}, remove, lifecycle.RepeatRemove},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr, cov, s := repeat(), covered(), repeatSettings()
			if tc.edit != nil {
				tc.edit(&tr, &cov, &s)
			}
			got := lifecycle.RedundantVerdict(tr, cov, s)
			if got != tc.want {
				t.Fatalf("got %+v\nwant %+v", got, tc.want)
			}
			if g := lifecycle.RepeatGroupOf(got, cov); g != tc.group {
				t.Fatalf("group %q, want %q", g, tc.group)
			}
		})
	}
}

func TestSpare(t *testing.T) {
	inUse := func(rel string) bool { return rel == "S/shared.mkv" }
	for _, tc := range []struct {
		name      string
		in        lifecycle.Disposal
		mode      lifecycle.Mode
		del, kept []string
	}{
		{"nothing in use: unchanged", lifecycle.Disposal{Mode: lifecycle.ModeClientDeletes, Delete: []fv{media("S/a.mkv", none)}},
			lifecycle.ModeClientDeletes, []string{"S/a.mkv"}, []string{}},
		{"a file in use is kept, the client no longer deletes", lifecycle.Disposal{Mode: lifecycle.ModeClientDeletes,
			Delete: []fv{media("S/shared.mkv", none), extra("S/a.nfo", none)}},
			lifecycle.ModeOwnDeletes, []string{"S/a.nfo"}, []string{"S/shared.mkv"}},
		{"the only file in use: torrent only", lifecycle.Disposal{Mode: lifecycle.ModeClientDeletes, Delete: []fv{media("S/shared.mkv", none)}},
			lifecycle.ModeTorrentOnly, []string{}, []string{"S/shared.mkv"}},
		{"a missing file stops the client deleting", lifecycle.Disposal{Mode: lifecycle.ModeOwnDeletes, Delete: []fv{media("S/a.mkv", none)}},
			lifecycle.ModeOwnDeletes, []string{"S/a.mkv"}, []string{}},
		{"keep stays keep", lifecycle.Disposal{Mode: lifecycle.ModeKeep, Kept: []fv{media("S/shared.mkv", none)}, Why: "x"},
			lifecycle.ModeKeep, []string{}, []string{"S/shared.mkv"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := lifecycle.Spare(tc.in, inUse)
			if got.Mode != tc.mode || !slices.Equal(paths(got.Delete), tc.del) || !slices.Equal(paths(got.Kept), tc.kept) {
				t.Fatalf("%+v", got)
			}
		})
	}
}
