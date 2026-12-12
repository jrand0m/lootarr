// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package configview serves read-only views of the configuration for the
// settings screens: where it comes from and how it was last applied, and
// what the naming templates make of sample titles.
package configview

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// History reads the newest event of some types (store.History implements it).
type History interface {
	Latest(ctx context.Context, types ...domain.EventType) (store.HistoryEntry, bool, error)
}

// Deps wire the views.
type Deps struct {
	Config func() *config.Config
	// History holds the config apply outcomes.
	History History
	// Mode is a media kind's effective mode.
	Mode func(domain.MediaKind) domain.KindMode
	// RuleMode is an automation rule's effective mode.
	RuleMode func(id string) string
}

// View serves the configuration views.
type View struct{ d Deps }

// New builds the views.
func New(d Deps) *View { return &View{d: d} }

// Status is where the configuration comes from and how it was last applied.
type Status struct {
	Source    config.Source `json:"source"`
	Warnings  []string      `json:"warnings"`
	LastApply *LastApply    `json:"lastApply,omitempty"`
}

// LastApply is the newest config apply outcome in History.
type LastApply struct {
	At      time.Time          `json:"at"`
	Outcome string             `json:"outcome"` // applied | failed
	EventID string             `json:"eventId"`
	Detail  domain.ConfigApply `json:"detail"`
}

// Status reads the source and the last apply.
func (v *View) Status(ctx context.Context) (Status, error) {
	cfg := v.d.Config()
	st := Status{Source: cfg.Source, Warnings: append([]string{}, cfg.Warnings...)}
	e, ok, err := v.d.History.Latest(ctx, domain.EvConfigApplied, domain.EvConfigApplyFailed)
	if err != nil || !ok {
		return st, err
	}
	last := &LastApply{At: e.Event.OccurredAt, Outcome: "applied", EventID: e.Event.EventID}
	if e.Event.Type == domain.EvConfigApplyFailed {
		last.Outcome = "failed"
	}
	b, _ := json.Marshal(e.Event.Data) // data read back from History always marshals
	_ = json.Unmarshal(b, &last.Detail)
	st.LastApply = last
	return st, nil
}
