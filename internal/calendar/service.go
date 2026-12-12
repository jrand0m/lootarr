// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"context"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

// TVSource lists the monitored episodes of monitored series airing in a
// window (tv.Service).
type TVSource interface {
	Upcoming(ctx context.Context, from, to time.Time) ([]tv.CalendarItem, error)
}

// MovieSource streams the movies with a release date in a window
// (store.Movies).
type MovieSource interface {
	ReleasingBetween(ctx context.Context, from, to time.Time, fn func(domain.Movie) error) error
}

// LiveSource lists the items of a kind a live download covers (store.Queue).
type LiveSource interface {
	LiveItems(ctx context.Context, kind domain.MediaKind) (map[int64]bool, error)
}

// Deps are the calendar's sources.
type Deps struct {
	TV     TVSource
	Movies MovieSource
	Queue  LiveSource
	Modes  domain.Modes
	Now    func() time.Time
}

// Entries reads the window [from, to) from every kind that is not disabled.
func (d Deps) Entries(ctx context.Context, from, to time.Time) ([]Entry, error) {
	in := Input{From: from, To: to, Now: d.Now(), Live: map[domain.MediaKind]map[int64]bool{}}
	for _, k := range []struct {
		kind domain.MediaKind
		load func() error
	}{
		{domain.KindTV, func() (err error) { in.Episodes, err = d.TV.Upcoming(ctx, from, to); return err }},
		{domain.KindMovie, func() error {
			return d.Movies.ReleasingBetween(ctx, from, to, func(m domain.Movie) error { in.Movies = append(in.Movies, m); return nil })
		}},
	} {
		if d.Modes.Of(k.kind) == domain.ModeDisabled {
			continue
		}
		live, err := d.Queue.LiveItems(ctx, k.kind)
		in.Live[k.kind] = live
		if err = errors.Join(err, k.load()); err != nil {
			return nil, err
		}
	}
	return Build(in), nil
}
