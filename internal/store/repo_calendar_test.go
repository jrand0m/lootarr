// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestMoviesReleasingBetween(t *testing.T) {
	s := open(t, t.TempDir())
	from := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 7)
	at := func(d time.Duration) *time.Time { v := from.Add(d); return &v }
	add := func(tmdb int64, cinemas, digital, physical *time.Time) int64 {
		m, _, err := s.Movies().Add(ctx, domain.Movie{TMDBID: tmdb, Title: "M", MinAvailability: domain.AvailReleased, ProfileKey: "any",
			InCinemas: cinemas, Digital: digital, Physical: physical})
		must(t, err)
		return m.ID
	}
	both := add(1, nil, at(24*time.Hour), at(48*time.Hour)) // two dates in the window: listed once
	add(2, nil, nil, nil)
	add(3, at(-time.Millisecond), at(7*24*time.Hour), nil) // just before and exactly at the end
	first := add(4, at(0), nil, nil)                         // exactly at the start
	last := add(5, nil, nil, at(7*24*time.Hour-time.Millisecond))
	var got []int64
	must(t, s.Movies().ReleasingBetween(ctx, from, to, func(m domain.Movie) error { got = append(got, m.ID); return nil }))
	if !slices.Equal(got, []int64{both, first, last}) {
		t.Fatalf("got %v", got)
	}
}

func TestQueueLiveItems(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Queue()
	put := func(hash string, kind domain.MediaKind, state domain.DownloadState, items ...int64) {
		g, d := newGrab(items[0], hash)
		d.Kind, d.Links = kind, nil
		for _, id := range items {
			d.Links = append(d.Links, domain.DownloadLink{Item: domain.ItemRef{Kind: kind, ID: id}, Status: domain.LinkPending})
		}
		_, sd, err := r.CreateGrab(ctx, g, d)
		must(t, err)
		sd.State = state
		must(t, r.Save(ctx, sd))
	}
	put("a", domain.KindMovie, domain.StateQueued, 1)
	put("b", domain.KindMovie, domain.StateFailed, 2)
	put("c", domain.KindMovie, domain.StateImported, 3)
	put("d", domain.KindMovie, domain.StateRemoved, 4)
	put("e", domain.KindTV, domain.StateDownloading, 5)
	put("f", domain.KindMovie, domain.StateDownloading, 6, 7)
	live, err := r.LiveItems(ctx, domain.KindMovie)
	must(t, err)
	if got := slices.Sorted(maps.Keys(live)); !slices.Equal(got, []int64{1, 6, 7}) {
		t.Fatalf("got %v", got)
	}
	if tv, err := r.LiveItems(ctx, domain.KindTV); err != nil || len(tv) != 1 || !tv[5] {
		t.Fatalf("tv %v %v", tv, err)
	}
}
