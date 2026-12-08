// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"context"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

var peerOrigin = domain.ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"}

// tvChanges runs every item-event path of the service with ctx and returns
// the events in publish order.
func tvChanges(t *testing.T, h *harness, ctx context.Context) []domain.Event {
	t.Helper()
	s, _, err := h.svc.Add(ctx, AddRequest{TMDBID: 77, Monitor: "all"})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	if _, err := h.svc.Update(ctx, s.ID, Patch{Monitored: &no}); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.SetSeasonMonitored(ctx, s.ID, 1, false); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.Detail(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetEpisodesMonitored(ctx, []int64{d.Episodes[len(d.Episodes)-1].ID}, false); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Delete(ctx, s.ID, false); err != nil {
		t.Fatal(err)
	}
	h.pub.mu.Lock()
	defer h.pub.mu.Unlock()
	return append([]domain.Event(nil), h.pub.evs...)
}

func TestItemEventsCarryTheContextOrigin(t *testing.T) {
	h := newHarness(t)
	evs := tvChanges(t, h, domain.WithChangeOrigin(context.Background(), peerOrigin))
	var n int
	for _, ev := range evs {
		d, ok := ev.Data.(domain.ItemEventData)
		if !ok {
			continue
		}
		n++
		if ev.Actor != "peer" || d.Origin != "peer" || d.Node != "n1" {
			t.Errorf("%s: %s %+v", ev.Type, ev.Actor, d)
		}
	}
	if n < 5 {
		t.Fatalf("expected add, update, season, episode and delete events, got %d", n)
	}
}

func TestItemEventsStayUserWithoutAnOrigin(t *testing.T) {
	h := newHarness(t)
	for _, ev := range tvChanges(t, h, context.Background()) {
		d, ok := ev.Data.(domain.ItemEventData)
		if ok && (ev.Actor != "user" || d.Node != "" || (ev.Type != domain.EvItemAdded && d.Origin != "")) {
			t.Errorf("%s: %s %+v", ev.Type, ev.Actor, d)
		}
	}
}
