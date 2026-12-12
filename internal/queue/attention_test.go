// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func stuck(kind domain.MediaKind, state domain.DownloadState, category string, linked bool) store.StoredDownload {
	d := store.StoredDownload{Download: domain.Download{ID: 1, Kind: kind, State: state, Category: category}}
	if linked {
		d.Links = []domain.DownloadLink{{Item: domain.ItemRef{Kind: kind, ID: 9}}}
	}
	return d
}

func TestTriageNamesWhyLootarrWillNotProcessADownload(t *testing.T) {
	blocked := stuck(domain.KindMovie, domain.StateImportBlocked, "movies", true)
	blocked.StatusReason = "no video file inside"
	bare := stuck(domain.KindMovie, domain.StateImportBlocked, "movies", true)
	held := stuck(domain.KindMovie, domain.StateQueued, "radarr", false)
	held.Held = true
	cases := []struct {
		name string
		d    store.StoredDownload
		own  string
		mode domain.KindMode
		want *Attention
	}{
		{"healthy", stuck(domain.KindMovie, domain.StateDownloading, "movies", true), "movies", domain.ModeActive, nil},
		{"shadow kind", stuck(domain.KindMovie, domain.StateQueued, "radarr", false), "movies", domain.ModeShadow,
			&Attention{Reason: ReasonKindOff, Message: "Movies are in shadow mode: lootarr watches this download and imports nothing"}},
		{"disabled kind", stuck(domain.KindTV, domain.StateQueued, "tv", true), "tv", domain.ModeDisabled,
			&Attention{Reason: ReasonKindOff, Message: "TV is turned off: lootarr leaves this download alone"}},
		{"unlinked", stuck(domain.KindMovie, domain.StateCompleted, "radarr", false), "movies", domain.ModeActive,
			&Attention{Reason: ReasonUnlinked, Message: "Not linked to a library item: lootarr cannot import it", Assignable: true}},
		{"no kind", stuck("", domain.StateQueued, "misc", false), "", domain.ModeActive,
			&Attention{Reason: ReasonUnlinked, Message: "Not linked to a library item: lootarr cannot import it", Assignable: true}},
		{"foreign category", stuck(domain.KindMusic, domain.StateQueued, "lidarr", true), "music", domain.ModeActive,
			&Attention{Reason: ReasonForeignCategory, Message: "In the client's “lidarr” category; lootarr files music under “music”", Assignable: true}},
		{"no own category", stuck(domain.KindMusic, domain.StateQueued, "lidarr", true), "", domain.ModeActive, nil},
		{"import blocked", blocked, "movies", domain.ModeActive,
			&Attention{Reason: ReasonImportBlocked, Message: "Import blocked: no video file inside", Assignable: true}},
		{"import blocked without reason", bare, "movies", domain.ModeActive,
			&Attention{Reason: ReasonImportBlocked, Message: "Import blocked", Assignable: true}},
		{"held", held, "movies", domain.ModeActive, nil},
		{"importing", stuck(domain.KindMovie, domain.StateImporting, "radarr", false), "movies", domain.ModeActive, nil},
		{"imported", stuck(domain.KindMovie, domain.StateImported, "radarr", false), "movies", domain.ModeActive, nil},
		{"removed", stuck(domain.KindMovie, domain.StateRemoved, "radarr", false), "movies", domain.ModeActive, nil},
	}
	for _, c := range cases {
		got := Triage(c.d, c.own, c.mode)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestKindNames(t *testing.T) {
	for k, want := range map[domain.MediaKind]string{domain.KindMovie: "Movies", domain.KindTV: "TV", domain.KindMusic: "Music", domain.KindBook: "Books", "": "This kind"} {
		if got := kindName(k); got != want {
			t.Errorf("%q: %q", k, got)
		}
	}
	if lowerName(domain.KindTV) != "TV" || lowerName(domain.KindMovie) != "movies" {
		t.Error("lower names")
	}
	if are(domain.KindBook) != "are" || are(domain.KindMovie) != "are" || are(domain.KindMusic) != "is" || are(domain.KindTV) != "is" {
		t.Error("agreement")
	}
}
