// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package music

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

var peerOrigin = domain.ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"}

// musicChanges runs the item-event paths of the service with ctx and returns
// the item events in publish order.
func musicChanges(t *testing.T, f *fixture, ctx context.Context) []domain.Event {
	t.Helper()
	ar, _, err := f.svc.Add(ctx, AddRequest{MBID: "a1", ProfileKey: "lossless"})
	must(t, err)
	f.svc.Stop()
	no := false
	_, err = f.svc.Update(ctx, ar.ID, Patch{Monitored: &no})
	must(t, err)
	_, err = f.svc.SetAlbumsMonitored(ctx, []int64{albumNamed(t, f, "Live Set").ID}, true)
	must(t, err)
	f.svc.Stop()
	must(t, f.svc.Delete(ctx, ar.ID, false))
	f.pub.mu.Lock()
	defer f.pub.mu.Unlock()
	var out []domain.Event
	for _, ev := range f.pub.evs {
		if _, ok := ev.Data.(domain.ItemEventData); ok {
			out = append(out, ev)
		}
	}
	return out
}

func TestItemEventsCarryTheContextOrigin(t *testing.T) {
	f := newFixture(t)
	evs := musicChanges(t, f, domain.WithChangeOrigin(context.Background(), peerOrigin))
	if len(evs) != 4 {
		t.Fatalf("add, update, album monitoring, delete: %d events", len(evs))
	}
	for _, ev := range evs {
		if d := ev.Data.(domain.ItemEventData); ev.Actor != "peer" || d.Origin != "peer" || d.Node != "n1" {
			t.Errorf("%s: %s %+v", ev.Type, ev.Actor, d)
		}
	}
}

func TestItemEventsStayUserWithoutAnOrigin(t *testing.T) {
	f := newFixture(t)
	for _, ev := range musicChanges(t, f, context.Background()) {
		d := ev.Data.(domain.ItemEventData)
		if ev.Actor != "user" || d.Node != "" || (ev.Type != domain.EvItemAdded && d.Origin != "") {
			t.Errorf("%s: %s %+v", ev.Type, ev.Actor, d)
		}
	}
}

func lockFixture(t *testing.T) (*fixture, domain.Album) {
	t.Helper()
	f := newFixture(t)
	f.meta.releases["g1"] = []plugin.ReleaseRecord{edition("r1", 200, 200), edition("r2", 200, 200, 200)}
	f.add(t)
	return f, albumNamed(t, f, "First Album")
}

func TestSetEditionLockLocksAndUnlocksTheCurrentEdition(t *testing.T) {
	f, al := lockFixture(t)
	ctx := domain.WithChangeOrigin(context.Background(), peerOrigin)
	must(t, f.svc.SetEditionLock(ctx, al.ID, "r1"))
	got, err := f.svc.Album(ctx, al.ID)
	must(t, err)
	if !got.EditionLocked || got.EditionMBID != "r1" || got.TrackCount != 2 {
		t.Fatalf("%+v", got)
	}
	ev := f.pub.of(domain.EvItemUpdated)
	last := ev[len(ev)-1]
	d := last.Data.(domain.ItemEventData)
	if len(d.Changed) != 1 || d.Changed[0] != "edition" || last.Items[0].Ref != al.Ref() || last.Actor != "peer" || d.Node != "n1" {
		t.Fatalf("%+v", last)
	}
	must(t, f.svc.SetEditionLock(ctx, al.ID, ""))
	if got, _ = f.svc.Album(ctx, al.ID); got.EditionLocked || got.EditionMBID != "r1" {
		t.Fatalf("%+v", got)
	}
}

func TestSetEditionLockMovesToAnotherEdition(t *testing.T) {
	f, al := lockFixture(t)
	must(t, f.svc.SetEditionLock(context.Background(), al.ID, "r2"))
	got, _ := f.svc.Album(context.Background(), al.ID)
	tracks, _ := f.svc.Tracks(context.Background(), al.ID)
	if !got.EditionLocked || got.EditionMBID != "r2" || len(tracks) != 3 {
		t.Fatalf("%+v %d", got, len(tracks))
	}
	if err := f.svc.SetEditionLock(context.Background(), al.ID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown edition: %v", err)
	}
}

func TestSetEditionLockUnknownAlbumIsNotFound(t *testing.T) {
	f, _ := lockFixture(t)
	n := len(f.pub.of(domain.EvItemUpdated))
	if err := f.svc.SetEditionLock(context.Background(), 999, "r1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if len(f.pub.of(domain.EvItemUpdated)) != n {
		t.Fatal("nothing changed, nothing published")
	}
}
