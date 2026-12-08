// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func episode(id int64) domain.EventItem {
	return domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindTV, ID: id}, Series: "Example Show"}
}

// grabTV sends a TV release for the episodes; supersede marks a pack grab.
func (e *env) grabTV(t *testing.T, hash string, supersede bool, ids ...int64) int64 {
	t.Helper()
	var items []domain.EventItem
	for _, id := range ids {
		items = append(items, episode(id))
	}
	rel := release(hash)
	rel.Title = "Example.Show." + hash
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindTV, Items: items, Release: rel,
		Decision: domain.Decision{Accepted: true, Quality: "WEBDL-1080p"}, Origin: domain.OriginAutomatic, Supersede: supersede})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued)
	for _, d := range list {
		if d.GrabID == g.ID {
			return d.ID
		}
	}
	t.Fatal("download not created")
	return 0
}

func (e *env) live(t *testing.T) []string {
	t.Helper()
	list, err := e.st.Queue().Downloads(ctx, activeStates...)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range list {
		out = append(out, d.DownloadID)
	}
	slices.Sort(out)
	return out
}

func TestAPackSupersedesTheSinglesItCoversThatHaveNotStarted(t *testing.T) {
	e := newEnv(t)
	e.grabTV(t, "e1", false, 1) // not started
	e.grabTV(t, "e2", false, 2) // under way
	held := e.grabTV(t, "e3", false, 3)
	e.grabTV(t, "e9", false, 9)      // outside the pack
	e.grabTV(t, "e4e9", false, 4, 9) // only partly inside the pack
	e.dl.set("e2", func(s *plugin.Snapshot) { s.State, s.Progress, s.Downloaded = domain.StateDownloading, 0.1, 1e8 })
	if err := e.svc.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Hold(ctx, held, true); err != nil {
		t.Fatal(err)
	}

	e.grabTV(t, "s01", true, 1, 2, 3, 4)

	if got := e.live(t); !slices.Equal(got, []string{"e2", "e3", "e4e9", "e9", "s01"}) {
		t.Fatalf("only the single that had not started leaves: %v", got)
	}
	if del, ok := e.dl.removed["e1"]; !ok || !del || len(e.dl.removed) != 1 {
		t.Fatalf("removed from the client with its files: %v", e.dl.removed)
	}
	rm := e.rec.Of(domain.EvDownloadRemoved)
	if len(rm) != 1 {
		t.Fatalf("one removal: %+v", rm)
	}
	data := rm[0].Data.(domain.DownloadEventData)
	if data.Cause != CauseSuperseded || data.Blocklist || data.Research || data.Reason != "superseded by Example.Show.s01" {
		t.Fatalf("superseded, no blocklist, no new search: %+v", data)
	}
}

func TestOnlyAGrabThatAsksSupersedes(t *testing.T) {
	e := newEnv(t)
	e.grabTV(t, "e1", false, 1)
	e.grabTV(t, "s01", false, 1, 2)
	if got := e.live(t); len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestAFailedSupersedeLeavesThePackInTheQueue(t *testing.T) {
	e := newEnv(t)
	e.grabTV(t, "e1", false, 1)
	e.dl.opErr = errors.New("client says no")
	e.grabTV(t, "s01", true, 1, 2)
	if got := e.live(t); !slices.Equal(got, []string{"e1", "s01"}) {
		t.Fatalf("%v", got)
	}
}

func TestSuperseded(t *testing.T) {
	ref := func(id int64) domain.ItemRef { return domain.ItemRef{Kind: domain.KindTV, ID: id} }
	dl := func(id int64, kind domain.MediaKind, items ...int64) store.StoredDownload {
		d := store.StoredDownload{}
		d.ID, d.Kind, d.State = id, kind, domain.StateQueued
		for _, it := range items {
			d.Links = append(d.Links, domain.DownloadLink{Item: domain.ItemRef{Kind: kind, ID: it}})
		}
		return d
	}
	started := dl(4, domain.KindTV, 1)
	started.Downloaded = 1
	moving := dl(5, domain.KindTV, 2)
	moving.Progress = 0.01
	held := dl(6, domain.KindTV, 2)
	held.Held = true
	list := []store.StoredDownload{
		dl(1, domain.KindTV, 1),    // taken over
		dl(2, domain.KindTV, 1, 2), // taken over: every link inside
		dl(3, domain.KindMovie, 1), // another kind
		started, moving, held,
		dl(7, domain.KindTV),       // links nothing
		dl(8, domain.KindTV, 1, 3), // a link outside
		dl(9, domain.KindTV, 1, 2), // the new download itself
	}
	var got []int64
	for _, d := range superseded([]int64{9, 0}, domain.KindTV, []domain.ItemRef{ref(1), ref(2)}, list) {
		got = append(got, d.ID)
	}
	if !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("superseded %v", got)
	}
}

func TestAGrabNeverSupersedesTheDownloadItReplaces(t *testing.T) {
	e := newEnv(t)
	old := e.grabTV(t, "s01a", false, 1, 2)
	e.grabTV(t, "e1", false, 1)
	rel := release("s01b")
	_, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindTV, Items: []domain.EventItem{episode(1), episode(2)}, Release: rel,
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic, Supersede: true, Replaces: old})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.live(t); !slices.Equal(got, []string{"s01a", "s01b"}) {
		t.Fatalf("the replaced pack keeps racing, the single goes: %v", got)
	}
}
