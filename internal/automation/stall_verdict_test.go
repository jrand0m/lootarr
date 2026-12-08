// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

var stallNow = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func at(h time.Duration) *time.Time { t := stallNow.Add(-h); return &t }

func stalledDownload(idle time.Duration) store.StoredDownload {
	return store.StoredDownload{Download: domain.Download{State: domain.StateStalled, Protocol: domain.ProtoTorrent,
		Size: 4e9, AddedAt: stallNow.Add(-90 * 24 * time.Hour), LastActivityAt: at(idle)}}
}

func magnetNoMetadata(age time.Duration) store.StoredDownload {
	return store.StoredDownload{Download: domain.Download{State: domain.StateDownloading, Protocol: domain.ProtoTorrent,
		AddedAt: stallNow.Add(-age)}}
}

func TestStallVerdict(t *testing.T) {
	lim := StallLimits{Stalled: 48 * time.Hour, Metadata: 24 * time.Hour}
	held := stalledDownload(72 * time.Hour)
	held.Held = true
	held2 := stalledDownload(72 * time.Hour)
	held2.Category = domain.HoldCategory
	withSeeders := stalledDownload(72 * time.Hour)
	withSeeders.Seeders = 1
	withPeers := stalledDownload(72 * time.Hour)
	withPeers.Peers = 2
	unknown := stalledDownload(72 * time.Hour)
	unknown.Seeders = -1
	incomplete := stalledDownload(72 * time.Hour)
	incomplete.State = domain.StateDownloading
	noActivity := stalledDownload(0)
	noActivity.LastActivityAt = nil
	noActivity.AddedAt = stallNow.Add(-50 * time.Hour)
	young := stalledDownload(0)
	young.LastActivityAt = nil
	young.AddedAt = stallNow.Add(-10 * time.Hour)
	usenet := magnetNoMetadata(30 * time.Hour)
	usenet.Protocol = domain.ProtoUsenet
	heldMagnet := magnetNoMetadata(30 * time.Hour)
	heldMagnet.Held = true
	activeMagnet := magnetNoMetadata(30 * time.Hour)
	activeMagnet.LastActivityAt = at(2 * time.Hour)
	future := stalledDownload(72 * time.Hour)
	future.LastActivityAt = at(-time.Hour)

	cases := []struct {
		name  string
		d     store.StoredDownload
		rule  string
		since time.Time
		ok    bool
	}{
		{"stalled with no activity for 72h", stalledDownload(72 * time.Hour), "stalled", stallNow.Add(-72 * time.Hour), true},
		{"stalled exactly at the limit", stalledDownload(48 * time.Hour), "stalled", stallNow.Add(-48 * time.Hour), true},
		{"stalled just under the limit", stalledDownload(48*time.Hour - time.Second), "", time.Time{}, false},
		{"activity resets the clock", stalledDownload(time.Hour), "", time.Time{}, false},
		{"no activity ever: counted from when it was added", noActivity, "stalled", stallNow.Add(-50 * time.Hour), true},
		{"no activity and young", young, "", time.Time{}, false},
		{"held flag", held, "", time.Time{}, false},
		{"hold category", held2, "", time.Time{}, false},
		{"a seeder is connected", withSeeders, "", time.Time{}, false},
		{"a peer is connected", withPeers, "", time.Time{}, false},
		{"connection counts unknown", unknown, "", time.Time{}, false},
		{"not stalled", incomplete, "", time.Time{}, false},
		{"activity in the future is ambiguous", future, "", time.Time{}, false},
		{"magnet without metadata for 30h", magnetNoMetadata(30 * time.Hour), "metadatatimeout", stallNow.Add(-30 * time.Hour), true},
		{"magnet without metadata for 23h", magnetNoMetadata(23 * time.Hour), "", time.Time{}, false},
		{"magnet without metadata, activity resets", activeMagnet, "", time.Time{}, false},
		{"held magnet", heldMagnet, "", time.Time{}, false},
		{"usenet has no metadata phase", usenet, "", time.Time{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, ok := StallVerdict(c.d, stallNow, lim)
			if ok != c.ok || v.Rule != c.rule || !v.Since.Equal(c.since) {
				t.Fatalf("got %+v %v, want %q since %v %v", v, ok, c.rule, c.since, c.ok)
			}
		})
	}
}

func TestStallVerdictDefaultsMissingLimits(t *testing.T) {
	if _, ok := StallVerdict(stalledDownload(49*time.Hour), stallNow, StallLimits{}); !ok {
		t.Fatal("zero stalled limit must mean the 48h default")
	}
	if _, ok := StallVerdict(magnetNoMetadata(25*time.Hour), stallNow, StallLimits{}); !ok {
		t.Fatal("zero metadata limit must mean the 24h default")
	}
	if _, ok := StallVerdict(stalledDownload(47*time.Hour), stallNow, StallLimits{}); ok {
		t.Fatal("47h is under the default")
	}
}

func TestPeerFallbackRemovalHasNoFollowUp(t *testing.T) {
	ev := func(cause string) domain.Event {
		return domain.Event{Type: domain.EvDownloadRemoved, Data: domain.DownloadEventData{Cause: cause, Blocklist: true, Research: true}}
	}
	if _, ok := failureOf(ev("peer_fallback")); ok {
		t.Fatal("a peer fallback removal must not blocklist or re-search")
	}
	if _, ok := failureOf(ev("user")); !ok {
		t.Fatal("a user removal with options still follows up")
	}
}
