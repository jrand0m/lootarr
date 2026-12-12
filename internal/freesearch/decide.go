// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"errors"
	"fmt"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Decider decides a recent release for one item of a kind, as that kind's
// grab would.
type Decider func(ctx context.Context, itemID int64, releaseID string) (automation.Decided, error)

// Item names the library item a release is grabbed for: a movie, a series
// or an album.
type Item struct {
	Kind domain.MediaKind `json:"kind"`
	ID   int64            `json:"id"`
}

// GrabCall is the existing grab request that sends a decided release.
type GrabCall struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Body   map[string]any `json:"body"`
}

// Answer is a release's decision for an item and how to grab it.
type Answer struct {
	Decision automation.Decided `json:"decision"`
	Grab     GrabCall           `json:"grab"`
	Mode     domain.KindMode    `json:"mode"`
}

// Errors of a decision.
var (
	ErrExpired     = errors.New("this result is no longer kept; search again")
	ErrUnsupported = errors.New("releases of this kind can't be grabbed from Search yet")
)

// Decide decides a kept free-search release for a library item. The release
// is copied into the recent releases the grab paths read, so the answer's
// grab call sends it. Repeating it gives the same answer.
func (s *Service) Decide(ctx context.Context, releaseID string, it Item) (Answer, error) {
	mode := s.d.Modes.Of(it.Kind)
	if mode == domain.ModeDisabled {
		return Answer{}, domain.ModeError{Kind: it.Kind, Mode: mode}
	}
	decide, ok := s.d.Deciders[it.Kind]
	if !ok {
		return Answer{}, ErrUnsupported
	}
	rel, ok := s.results.Get(releaseID)
	if !ok {
		return Answer{}, ErrExpired
	}
	now := s.d.Now()
	if err := s.d.Recent.PutMany(ctx, []domain.Release{rel}, now, now.Add(-automation.RecentTTL), automation.RecentMax); err != nil {
		return Answer{}, err
	}
	d, err := decide(ctx, it.ID, releaseID)
	if err != nil {
		return Answer{}, err
	}
	s.d.Log.Info("free search release decided", "release", releaseID, "kind", it.Kind, "item", it.ID, "accepted", d.Decision.Accepted)
	return Answer{Decision: d, Grab: grabCall(it, releaseID), Mode: mode}, nil
}

// grabCall is the kind's own grab request for an item.
func grabCall(it Item, releaseID string) GrabCall {
	c := GrabCall{Method: "POST", Body: map[string]any{"releaseId": releaseID}}
	switch it.Kind {
	case domain.KindMovie:
		c.Path, c.Body["movieId"] = "/api/v1/grabs", it.ID
	case domain.KindTV:
		c.Path = fmt.Sprintf("/api/v1/series/%d/grabs", it.ID)
	default:
		c.Path = fmt.Sprintf("/api/v1/albums/%d/grabs", it.ID)
	}
	return c
}
