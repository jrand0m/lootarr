// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/tvauto"
)

// The federation's hinted searches and grabs, answered by each kind's
// automation: a movie, a TV unit (episode or season pack), an album.

// hintedService is one kind's hinted entry points over its unit type (a
// movie or album id, a TV unit).
type hintedService[U any] interface {
	SearchOne(ctx context.Context, u U, ix domain.ObjectKey) ([]domain.Release, error)
	GrabHinted(ctx context.Context, u U, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error)
	DecideHinted(ctx context.Context, u U, rel domain.Release, replaces int64) (automation.Decided, error)
}

// hintedKind is one kind's automation bound to the target's unit.
type hintedKind interface {
	searchOne(ctx context.Context, ix domain.ObjectKey) ([]domain.Release, error)
	grab(ctx context.Context, rel domain.Release, h automation.HintGrab) (automation.Decided, error)
	decide(ctx context.Context, rel domain.Release, replaces int64) (automation.Decided, error)
}

type bound[U any] struct {
	svc hintedService[U]
	u   U
}

func (b bound[U]) searchOne(ctx context.Context, ix domain.ObjectKey) ([]domain.Release, error) {
	return b.svc.SearchOne(ctx, b.u, ix)
}

func (b bound[U]) grab(ctx context.Context, rel domain.Release, h automation.HintGrab) (automation.Decided, error) {
	_, d, err := b.svc.GrabHinted(ctx, b.u, rel, h)
	return d, err
}

func (b bound[U]) decide(ctx context.Context, rel domain.Release, replaces int64) (automation.Decided, error) {
	return b.svc.DecideHinted(ctx, b.u, rel, replaces)
}

var errNoHintedKind = errors.New("this kind has no hinted grabs")

// kind binds the target's kind automation to its unit.
func (s fedSearch) kind(ctx context.Context, t federation.Target) (hintedKind, error) {
	switch t.Item.Kind {
	case domain.KindMovie:
		return bound[int64]{s.a.Automation, t.Item.ID}, nil
	case domain.KindMusic:
		return bound[int64]{s.a.MusicAuto, t.Item.ID}, nil
	case domain.KindTV:
		u, err := s.tvUnit(ctx, t)
		return bound[tvauto.Unit]{s.a.TVAuto, u}, err
	}
	return nil, errNoHintedKind
}

// tvUnit is the TV unit of a target: a season pack of a series, or an
// episode.
func (s fedSearch) tvUnit(ctx context.Context, t federation.Target) (tvauto.Unit, error) {
	if t.Item.Variant == domain.VariantSeries {
		return tvauto.Unit{SeriesID: t.Item.ID, Season: t.Season}, nil
	}
	e, err := s.a.TV.Episode(ctx, t.Item.ID)
	return tvauto.Unit{SeriesID: e.SeriesID, Season: e.Season, EpisodeID: e.ID}, err
}

func (s fedSearch) SearchOne(ctx context.Context, t federation.Target, ix domain.ObjectKey) ([]domain.Release, error) {
	k, err := s.kind(ctx, t)
	if err != nil {
		return nil, err
	}
	return k.searchOne(ctx, ix)
}

func (s fedSearch) GrabHinted(ctx context.Context, t federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	k, err := s.kind(ctx, t)
	if err != nil {
		return federation.Decision{}, err
	}
	return decisionOf(k.grab(ctx, h.Release, automation.HintGrab{Payload: h.Payload, Replaces: h.Replaces, Downloader: h.Downloader}))
}

func (s fedSearch) DecideHinted(ctx context.Context, t federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	k, err := s.kind(ctx, t)
	if err != nil {
		return federation.Decision{}, err
	}
	return decisionOf(k.decide(ctx, h.Release, h.Replaces))
}

// decisionOf turns a kind's answer into the federation's: a rejection or a
// shadowed grab is a decision with its reasons, anything else an error.
func decisionOf(d automation.Decided, err error) (federation.Decision, error) {
	out := federation.Decision{Accepted: d.Decision.Accepted && err == nil}
	for _, r := range d.Decision.Reasons {
		out.Reasons = append(out.Reasons, r.Message)
	}
	switch {
	case errors.Is(err, automation.ErrShadowed):
		out.Reasons = append(out.Reasons, err.Error())
	case err != nil && !errors.Is(err, automation.ErrHintRejected):
		return federation.Decision{}, err
	}
	return out, nil
}
