// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestOnlyResearchingFailuresSearchAgain(t *testing.T) {
	f := newFixture(t)
	ar, _ := f.mus.Artist(ctx, f.artID)
	albums, _ := f.mus.Albums(ctx, f.artID)
	item := albums[0].EventItem(ar.Name)
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{item}})
	if f.searches() != 0 {
		t.Fatalf("an event that is no failure searched: %d", f.searches())
	}
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{item},
		Data: domain.DownloadEventData{Reason: "stalled"}})
	if f.searches() != 1 {
		t.Fatalf("a failed download searches again: %d", f.searches())
	}
}
