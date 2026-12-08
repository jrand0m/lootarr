// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
)

// FailureHold is the repeated-failure rule: Limit failed downloads of one
// item within Window stop automatic grabs for it (Limit 0: never).
type FailureHold struct {
	Limit  int
	Window time.Duration
}

// Holds reports whether failure times, oldest first, hold an item: Limit of
// them fall within Window (pure).
func (h FailureHold) Holds(times []time.Time) bool {
	if h.Limit <= 0 {
		return false
	}
	for i := h.Limit - 1; i < len(times); i++ {
		if times[i].Sub(times[i-h.Limit+1]) <= h.Window {
			return true
		}
	}
	return false
}

// HoldHealthType is the health ref type of an item held after repeated failures.
const HoldHealthType = "held"

// HoldRef is the health ref of a held item.
func HoldRef(item domain.ItemRef) domain.IntegrationRef {
	return domain.IntegrationRef{Type: HoldHealthType, Key: domain.ObjectKey(item.String())}
}

// Reporter records health (health.Registry).
type Reporter interface {
	Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth
	Get(ref domain.IntegrationRef) (domain.IntegrationHealth, bool)
}

// Held reports whether automatic grabs for an item stop: its downloads failed
// the configured number of times within the window since its last import that
// worked or its last release grabbed by hand.
func (s *Service) Held(ctx context.Context, item domain.ItemRef) bool {
	if s.d.Failures == nil || s.d.Hold == nil {
		return false
	}
	times, err := s.d.Failures(ctx, item)
	s.warn("failure history", err, "item", item.String())
	return s.d.Hold().Holds(times)
}

// holds checks a failed item before searching for it again; a held item gets
// a Health record that says why lootarr stopped grabbing it.
func (s *Service) holds(ctx context.Context, it domain.EventItem, f failure) bool {
	if !s.Held(ctx, it.Ref) {
		return false
	}
	if s.d.Health != nil {
		h := s.d.Hold()
		s.d.Health.Report(HoldRef(it.Ref), health.Observation{Class: health.ClassRepeatedFailures, Message: fmt.Sprintf(
			"%s: %d downloads failed within %s (last: %s); lootarr stopped grabbing it on its own", titleOf(it), h.Limit, h.Window, f.reason)})
	}
	return true
}

func titleOf(it domain.EventItem) string {
	if it.Title != "" {
		return it.Title
	}
	return it.Ref.String()
}

// ClearHolds clears the Health record of a held item once it imports or a
// release for it is grabbed by hand: both start its failure count again.
func (s *Service) ClearHolds(ev domain.Event) {
	if s.d.Health == nil || !clearsHold(ev) {
		return
	}
	for _, it := range ev.Items {
		ref := HoldRef(it.Ref)
		if h, ok := s.d.Health.Get(ref); ok && h.Status != domain.HealthOK {
			s.d.Health.Report(ref, health.Observation{OK: true})
		}
	}
}

// clearsHold reports an import that worked or a grab by hand (pure).
func clearsHold(ev domain.Event) bool {
	switch d := ev.Data.(type) {
	case domain.ImportEventData:
		return ev.Type == domain.EvImportCompleted
	case domain.GrabEventData:
		return ev.Type == domain.EvGrabSent && d.Origin == domain.OriginInteractive
	}
	return false
}
