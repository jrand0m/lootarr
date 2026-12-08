// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package movies

import (
	"context"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

var peerOrigin = domain.ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"}

func lastItem(t *testing.T, e *env, typ domain.EventType) (domain.Event, domain.ItemEventData) {
	t.Helper()
	evs := e.rec.Of(typ)
	if len(evs) == 0 {
		t.Fatalf("no %s event", typ)
	}
	ev := evs[len(evs)-1]
	return ev, ev.Data.(domain.ItemEventData)
}

func TestItemEventsCarryTheContextOrigin(t *testing.T) {
	e := newEnv(t)
	pctx := domain.WithChangeOrigin(context.Background(), peerOrigin)
	m, _, err := e.svc.Add(pctx, AddRequest{TMDBID: 603})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	if _, err := e.svc.Update(pctx, m.ID, Patch{Monitored: &no}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(pctx, m.ID, false); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []domain.EventType{domain.EvItemAdded, domain.EvItemUpdated, domain.EvItemDeleted} {
		ev, d := lastItem(t, e, typ)
		if ev.Actor != "peer" || d.Origin != "peer" || d.Node != "n1" {
			t.Errorf("%s: %s %+v", typ, ev.Actor, d)
		}
	}
}

func TestItemEventsStayUserWithoutAnOrigin(t *testing.T) {
	e := newEnv(t)
	m, _, err := e.svc.Add(ctx, AddRequest{TMDBID: 603})
	if err != nil {
		t.Fatal(err)
	}
	no := false
	if _, err := e.svc.Update(ctx, m.ID, Patch{Monitored: &no}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(ctx, m.ID, false); err != nil {
		t.Fatal(err)
	}
	ev, d := lastItem(t, e, domain.EvItemAdded)
	if ev.Actor != "user" || d.Origin != "user" || d.Node != "" {
		t.Errorf("added: %s %+v", ev.Actor, d)
	}
	for _, typ := range []domain.EventType{domain.EvItemUpdated, domain.EvItemDeleted} {
		ev, d := lastItem(t, e, typ)
		if ev.Actor != "user" || d.Origin != "" || d.Node != "" {
			t.Errorf("%s: %s %+v", typ, ev.Actor, d)
		}
	}
}
