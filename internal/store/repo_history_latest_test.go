// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestHistoryLatestReturnsTheNewestOfTheTypes(t *testing.T) {
	s := open(t, t.TempDir())
	ctx := context.Background()
	h := s.History()
	if _, ok, err := h.Latest(ctx, domain.EvConfigApplied, domain.EvConfigApplyFailed); ok || err != nil {
		t.Fatal("found in an empty history", err)
	}
	t0 := time.Unix(1_700_000_000, 0).UTC()
	for i, typ := range []domain.EventType{domain.EvConfigApplied, domain.EvConfigApplyFailed, domain.EvGrabSent} {
		must(t, h.Append(ctx, domain.Event{EventID: string(rune('a' + i)), Type: typ, OccurredAt: t0.Add(time.Duration(i) * time.Minute), Actor: "system"}))
	}
	got, ok, err := h.Latest(ctx, domain.EvConfigApplied, domain.EvConfigApplyFailed)
	if err != nil || !ok || got.Event.EventID != "b" || got.Event.Type != domain.EvConfigApplyFailed || got.ID == 0 {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	got, ok, _ = h.Latest(ctx, domain.EvConfigApplied)
	if !ok || got.Event.EventID != "a" {
		t.Fatalf("%+v", got)
	}
	if _, ok, _ := h.Latest(ctx); ok {
		t.Fatal("no types matched something")
	}
}
