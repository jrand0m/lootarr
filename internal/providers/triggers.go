// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/store"
)

// Module change actions (the plugin admin's History actions).
const (
	ModInstalled   = "installed"
	ModUpdated     = "updated"
	ModRolledBack  = "rolledback"
	ModUninstalled = "uninstalled"
)

// maintained reports whether a provider has anything to keep in sync: a
// config entry, or settings the owner applied before.
func (s *Service) maintained(row store.ProviderRow) bool {
	return s.effective(row).locked || row.AppliedHash != "" || len(row.Pending) > 0
}

// OnModuleChanged regenerates after a provider module was installed,
// updated or rolled back, and hands its objects to the owner when it was
// uninstalled. A freshly installed provider with nothing configured waits
// for onboarding or its settings page.
func (s *Service) OnModuleChanged(ctx context.Context, id, action string) error {
	if action == ModUninstalled {
		return s.OnUninstall(ctx, id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	mod, err := s.module(id)
	if err != nil {
		return nil // not a profile provider
	}
	return s.refresh(ctx, mod)
}

// refresh regenerates one provider without the owner: config-managed
// settings apply at once (the config file is the approval); otherwise
// changes wait for the owner, except creates and updates when applyUpdates
// is auto. Callers hold mu.
func (s *Service) refresh(ctx context.Context, mod Module) error {
	row, err := s.state(ctx, mod.ID)
	if err != nil || !s.maintained(row) {
		return err
	}
	eff := s.effective(row)
	g, err := s.generate(ctx, mod, row, eff.settings)
	if err != nil {
		return s.fail(ctx, row, err)
	}
	switch {
	case eff.locked || g.plan.Empty():
		_, err = s.apply(ctx, row, g, g.plan)
	case eff.applyUpdates == "auto":
		_, err = s.apply(ctx, row, g, g.plan.Filter(func(e Entry) bool { return e.Action == ActCreate || e.Action == ActUpdate }))
	default:
		err = s.hold(ctx, row, g.plan)
	}
	return err
}

// OnConfigApplied applies the providers whose settings the config file
// sets, after a config change.
func (s *Service) OnConfigApplied(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, mod := range s.d.Modules.Providers() {
		if _, ok := s.cfg().ProfileProvider(mod.ID); ok && mod.Active {
			if err := s.refresh(ctx, mod); err != nil {
				s.d.Log.Warn("profile provider not applied after the config change", "plugin", mod.ID, "err", err)
			}
		}
	}
}

// Start checks each maintained provider once: when lootarr's host model or
// the module version changed since the last apply, it regenerates (no
// polling afterwards; changes come as events).
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	host := HostHash(s.d.Host())
	for _, mod := range s.d.Modules.Providers() {
		if !s.needsRefresh(ctx, mod, host) {
			continue
		}
		if err := s.refresh(ctx, mod); err != nil && !errors.Is(err, ErrNotFound) {
			s.d.Log.Warn("profile provider check at start", "plugin", mod.ID, "err", err)
		}
	}
}

// needsRefresh reports whether a maintained provider was applied with
// another host model or module version, or has config-managed settings.
func (s *Service) needsRefresh(ctx context.Context, mod Module, host string) bool {
	row, err := s.state(ctx, mod.ID)
	if err != nil || !mod.Active {
		return false // refresh skips providers with nothing to maintain
	}
	return row.AppliedHostHash != host || row.AppliedModuleVersion != mod.Version || s.effective(row).locked
}
