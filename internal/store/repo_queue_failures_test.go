// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestFailuresOfAnItemSinceItsLastSuccessOrManualGrab(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Queue()
	t0 := time.UnixMilli(1_700_000_000_000).UTC()
	item := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	download := func(itemID int64, hash string, origin domain.SearchOrigin, sent time.Time) int64 {
		g, d := newGrab(itemID, hash)
		g.Origin, g.SentAt = origin, sent
		_, sd, err := r.CreateGrab(ctx, g, d)
		must(t, err)
		return sd.ID
	}
	to := func(id int64, state domain.DownloadState, at time.Time) {
		must(t, r.AddTransition(ctx, id, Transition{From: domain.StateImporting, To: state, Actor: domain.ActorImport, At: at}))
	}
	if got, err := r.FailuresOf(ctx, item); err != nil || len(got) != 0 {
		t.Fatalf("none yet: %v %v", got, err)
	}
	a := download(1, "a", domain.OriginAutomatic, t0)
	to(a, domain.StateImported, t0.Add(time.Minute)) // an import that worked: older failures no longer count
	b := download(1, "b", domain.OriginAutomatic, t0.Add(time.Hour))
	to(b, domain.StateFailed, t0.Add(2*time.Hour))
	c := download(1, "c", domain.OriginRSS, t0.Add(3*time.Hour))
	to(c, domain.StateFailed, t0.Add(4*time.Hour))
	unsafe := download(1, "u", domain.OriginAutomatic, t0.Add(3*time.Hour))
	must(t, r.AddTransition(ctx, unsafe, Transition{From: domain.StateCompleted, To: domain.StateRemoved, Actor: domain.ActorSafety, At: t0.Add(4*time.Hour + time.Minute)}))
	gone := download(1, "g", domain.OriginAutomatic, t0.Add(3*time.Hour))
	must(t, r.AddTransition(ctx, gone, Transition{From: domain.StateQueued, To: domain.StateRemoved, Actor: domain.ActorUser, At: t0.Add(4*time.Hour + 2*time.Minute)}))
	other := download(2, "d", domain.OriginAutomatic, t0)
	to(other, domain.StateFailed, t0.Add(5*time.Hour)) // another item
	got, err := r.FailuresOf(ctx, item)
	if err != nil || len(got) != 3 || !got[0].Equal(t0.Add(2*time.Hour)) || !got[1].Equal(t0.Add(4*time.Hour)) ||
		!got[2].Equal(t0.Add(4*time.Hour+time.Minute)) {
		t.Fatalf("failures (and unsafe payloads) since the import: %v %v", got, err)
	}
	m := download(1, "m", domain.OriginInteractive, t0.Add(6*time.Hour)) // picked by hand: counting starts again
	if got, err := r.FailuresOf(ctx, item); err != nil || len(got) != 0 {
		t.Fatalf("after a manual grab: %v %v", got, err)
	}
	to(m, domain.StateFailed, t0.Add(7*time.Hour))
	if got, _ := r.FailuresOf(ctx, item); len(got) != 1 || !got[0].Equal(t0.Add(7*time.Hour)) {
		t.Fatalf("the hand-picked download's own failure counts: %v", got)
	}
}
