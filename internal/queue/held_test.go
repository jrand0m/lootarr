// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// An item held after repeated failures gets no automatic grab; a release
// picked by hand still goes through.
func TestHeldItemsGetNoAutomaticGrab(t *testing.T) {
	e := newEnv(t)
	var asked []domain.ItemRef
	e.svc.d.Held = func(_ context.Context, item domain.ItemRef) bool {
		asked = append(asked, item)
		return item == movie.Ref
	}
	other := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 99}}
	for _, o := range []domain.SearchOrigin{domain.OriginAutomatic, domain.OriginRSS} {
		_, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{other, movie}, Release: release("h1"),
			Decision: domain.Decision{Accepted: true}, Origin: o})
		if !errors.Is(err, ErrItemHeld) || len(e.dl.snaps) != 0 || len(e.rec.Of(domain.EvGrabFailed)) != 0 {
			t.Fatalf("%s: %v", o, err)
		}
	}
	if len(asked) != 4 || asked[0] != other.Ref {
		t.Fatalf("every item is checked: %v", asked)
	}
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release("h2"),
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginInteractive})
	if err != nil || g.ID == 0 || len(asked) != 4 {
		t.Fatalf("by hand: %+v %v", g, err)
	}
	g, err = e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{other}, Release: release("h3"),
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic})
	if err != nil || g.ID == 0 {
		t.Fatalf("an item that is not held: %+v %v", g, err)
	}
}
