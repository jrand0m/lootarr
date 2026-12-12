// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Row is one integration as a settings screen lists it. It never holds a
// secret value: SecretsSet names the secrets that have one.
type Row struct {
	Section    string                    `json:"section"`
	Key        domain.ObjectKey          `json:"key"`
	Name       string                    `json:"name"`
	Plugin     string                    `json:"plugin"`
	PluginName string                    `json:"pluginName"`
	Kind       plugin.Kind               `json:"kind"`
	Source     string                    `json:"source"`              // config | ui
	ManagedBy  *config.Managed           `json:"managedBy,omitempty"` // where the config sets it
	Shadowed   bool                      `json:"shadowed,omitempty"`  // a copy saved in the web UI is hidden by the config entry
	Editable   bool                      `json:"editable"`
	Enabled    bool                      `json:"enabled"`
	Running    bool                      `json:"running"`
	Settings   map[string]any            `json:"settings"`
	SecretsSet []string                  `json:"secretsSet"`
	Health     *domain.IntegrationHealth `json:"health,omitempty"`
	Problem    string                    `json:"problem,omitempty"` // a stored entry that no longer loads
}

// List returns the integrations of a section ("" for every section) from
// the config file and the web UI, sorted by section order and key.
func (s *Service) List(_ context.Context, section string) ([]Row, error) {
	secs := Sections
	if section != "" {
		sec, ok := SectionOf(section)
		if !ok {
			return nil, ErrNotFound
		}
		secs = []Section{sec}
	}
	cfg := s.d.Config()
	merged, problems := cfg.WithEntries(s.Entries())
	b := rowBuilder{reg: s.d.Plugins, health: s.d.Health, cfg: cfg, stored: map[string]store.StoredIntegration{}}
	for _, st := range s.snapshot() {
		b.stored[st.Section+"."+string(st.Key)] = st
	}
	var out []Row
	for _, sec := range secs {
		running := map[domain.ObjectKey]bool{}
		for _, r := range s.d.Running(sec.Kind) {
			running[r.Key] = true
		}
		var rows []Row
		for key, inst := range merged.Instances[sec.ID] {
			rows = append(rows, b.row(sec, inst, running[key]))
		}
		for _, p := range problems {
			if p.Section == sec.ID {
				rows = append(rows, b.problem(sec, b.stored[p.Section+"."+string(p.Key)], p.Error()))
			}
		}
		slices.SortFunc(rows, func(a, b Row) int { return cmp.Compare(a.Key, b.Key) })
		out = append(out, rows...)
	}
	return out, nil
}

// Get returns one integration row.
func (s *Service) Get(ctx context.Context, section string, key domain.ObjectKey) (Row, error) {
	rows, err := s.List(ctx, section)
	if err != nil {
		return Row{}, err
	}
	for _, r := range rows {
		if r.Key == key {
			return r, nil
		}
	}
	return Row{}, ErrNotFound
}

type rowBuilder struct {
	reg    *plugin.Registry
	health Health
	cfg    *config.Config
	stored map[string]store.StoredIntegration
}

func (b rowBuilder) base(sec Section, key domain.ObjectKey, pluginID, name string, enabled bool) Row {
	r := Row{Section: sec.ID, Key: key, Name: cmp.Or(name, string(key)), Plugin: pluginID, PluginName: pluginID, Kind: sec.Kind,
		Source: "ui", Editable: sec.Editable, Enabled: enabled, Settings: map[string]any{}, SecretsSet: []string{}}
	if reg, ok := b.reg.Get(pluginID); ok {
		r.PluginName = reg.Manifest.Name
	}
	if h, ok := b.health.Get(instances.RefOf(sec.Kind, key)); ok {
		r.Health = &h
	}
	return r
}

func (b rowBuilder) row(sec Section, inst config.Instance, running bool) Row {
	r := b.base(sec, inst.Key, inst.Type, inst.Name, inst.Enabled)
	r.Running = running
	if b.cfg.Defines(sec.ID, inst.Key) {
		r.Source, r.Editable = "config", false
		r.ManagedBy = config.ManagedAt(sec.ID+"."+string(inst.Key), inst.Loc)
		_, r.Shadowed = b.stored[sec.ID+"."+string(inst.Key)]
	}
	secret := b.secretFields(inst.Type)
	for k, v := range inst.Settings {
		switch {
		case !secret[k]:
			r.Settings[k] = shown(v)
		case !empty(v):
			r.SecretsSet = append(r.SecretsSet, k)
		}
	}
	sort.Strings(r.SecretsSet)
	return r
}

// problem is the row of a stored entry that no longer loads (its plugin
// is gone): it shows what was stored and why it does not run.
func (b rowBuilder) problem(sec Section, st store.StoredIntegration, why string) Row {
	r := b.base(sec, st.Key, st.PluginID, st.Name, st.Enabled)
	r.Problem = why
	for k, v := range st.Settings {
		r.Settings[k] = v
	}
	for k := range st.Secrets {
		r.SecretsSet = append(r.SecretsSet, k)
	}
	sort.Strings(r.SecretsSet)
	return r
}

func (b rowBuilder) secretFields(pluginID string) map[string]bool {
	out := map[string]bool{}
	if reg, ok := b.reg.Get(pluginID); ok {
		for _, f := range reg.Manifest.Settings {
			out[f.Key] = f.IsSecret()
		}
	}
	return out
}

// shown is a setting in the form the config file writes it.
func shown(v any) any {
	if d, ok := v.(time.Duration); ok {
		return d.String()
	}
	return v
}
