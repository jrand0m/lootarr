// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Provider states.
const (
	StateOK             = "ok"
	StateChangesWaiting = "changesWaiting"
	StateError          = "error"
)

// View is one installed provider in the list.
type View struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Version        string          `json:"version"`
	Active         bool            `json:"active"`
	DataVersion    string          `json:"dataVersion,omitempty"`
	SettingsOrigin string          `json:"settingsOrigin"` // db | config
	Managed        *config.Managed `json:"managed,omitempty"`
	State          string          `json:"state"`
	Error          string          `json:"error,omitempty"`
	Waiting        int             `json:"waiting"`
	Formats        int             `json:"formats"`
	Profiles       int             `json:"profiles"`
}

// Detail is one provider's full state.
type Detail struct {
	View
	Settings     map[string]any `json:"settings"`
	ApplyUpdates string         `json:"applyUpdates"`
	Schema       abi.Schema     `json:"schema"`
	Pending      *Plan          `json:"pending,omitempty"`
	Detached     []string       `json:"detached"`
	Reattachable []string       `json:"reattachable"`
	AppliedHash  string         `json:"appliedHash,omitempty"`
	AppliedAt    *time.Time     `json:"appliedAt,omitempty"`
	AppliedOn    string         `json:"appliedModuleVersion,omitempty"`
}

// List describes every installed provider.
func (s *Service) List(ctx context.Context) ([]View, error) {
	objs, err := s.d.Profiles.Objects(ctx)
	if err != nil {
		return nil, err
	}
	out := []View{}
	for _, m := range s.d.Modules.Providers() {
		row, err := s.state(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		v := s.view(m, row)
		for _, o := range objs {
			if o.Origin == "plugin" && o.Module == m.ID {
				if o.Type == "profile" {
					v.Profiles++
				} else {
					v.Formats++
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func pendingOf(row store.ProviderRow) *Plan {
	var p Plan
	if json.Unmarshal(row.Pending, &p) != nil {
		return nil
	}
	return &p
}

func (s *Service) view(m Module, row store.ProviderRow) View {
	v := View{ID: m.ID, Name: m.Name, Version: m.Version, Active: m.Active, DataVersion: row.AppliedDataVersion,
		SettingsOrigin: "db", State: StateOK}
	if p, ok := s.cfg().ProfileProvider(m.ID); ok {
		v.SettingsOrigin = "config"
		v.Managed = s.cfg().ManagedBy(config.ProfileProvidersSection + "." + string(p.Key))
	}
	if p := pendingOf(row); p != nil {
		v.State, v.Waiting = StateChangesWaiting, p.Count(ActCreate, ActUpdate, ActRetire, ActRetireKeep)
	}
	if row.Error != "" {
		v.State, v.Error = StateError, row.Error
	}
	return v
}

// Detail describes one provider.
func (s *Service) Detail(ctx context.Context, id string) (Detail, error) {
	m, err := s.module(id)
	if err != nil {
		return Detail{}, err
	}
	views, err := s.List(ctx)
	if err != nil {
		return Detail{}, err
	}
	row, err := s.state(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	eff := s.effective(row)
	d := Detail{Settings: orEmpty(eff.settings), ApplyUpdates: eff.applyUpdates, Schema: m.Schema, Pending: pendingOf(row),
		Detached: nonNil(row.Detached), AppliedHash: row.AppliedHash, AppliedOn: row.AppliedModuleVersion}
	for _, v := range views {
		if v.ID == id {
			d.View = v
		}
	}
	for local := range row.Orphaned {
		d.Reattachable = append(d.Reattachable, local)
	}
	d.Reattachable = nonNil(d.Reattachable)
	if !row.AppliedAt.IsZero() {
		d.AppliedAt = &row.AppliedAt
	}
	return d, nil
}

// nonNil turns a nil list into an empty one (JSON [] instead of null).
func nonNil(s []string) []string { return append([]string{}, s...) }

// Describe returns the module's validated describe result.
func (s *Service) Describe(ctx context.Context, id string) (abi.Describe, error) {
	m, err := s.module(id)
	if err != nil {
		return abi.Describe{}, err
	}
	p, closeFn, err := s.d.Modules.Open(id)
	if err != nil {
		return abi.Describe{}, GenerateError{Msg: "the plugin could not start: " + err.Error()}
	}
	defer closeFn()
	d, err := p.Describe(ctx)
	if err != nil {
		return abi.Describe{}, GenerateError{Msg: "the plugin failed to describe itself: " + err.Error()}
	}
	if errs := CheckDescribe(d, m.Schema); len(errs) > 0 {
		return abi.Describe{}, GenerateError{Msg: "the plugin's onboarding is invalid", Paths: errs}
	}
	return d, nil
}
