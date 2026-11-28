package providers

import (
	"context"
	"slices"

	"github.com/jrand0m/corsarr/internal/profiles"
	"github.com/jrand0m/corsarr/internal/store"
)

// OnUninstall hands every object the module maintains to the owner (kept,
// deciding, editable) and remembers their keys so a reinstall can offer to
// re-attach them; the settings stay.
func (s *Service) OnUninstall(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, err := s.state(ctx, id)
	if err != nil {
		return err
	}
	objs, err := s.d.Profiles.Objects(ctx)
	if err != nil {
		return err
	}
	var ops []profiles.ProviderOp
	if row.Orphaned == nil {
		row.Orphaned = map[string]string{}
	}
	for _, o := range objs {
		if o.Origin == "plugin" && o.Module == id {
			ops = append(ops, profiles.ProviderOp{Type: o.Type, Action: profiles.ActRelease, Key: o.Key})
			row.Orphaned[o.Local] = o.Key
		}
	}
	if len(ops) == 0 && len(row.Orphaned) == 0 {
		return nil
	}
	version := row.AppliedModuleVersion
	if m, err := s.module(id); err == nil && m.Version != "" {
		version = m.Version
	}
	if len(ops) > 0 {
		if _, err := s.d.Profiles.ApplyProvider(ctx, id, version, ops); err != nil {
			return err
		}
	}
	row.Pending, row.AppliedHash = nil, ""
	return s.d.Repo.Save(ctx, row, s.d.Now())
}

// Detach hands one managed object to the owner in place and records its
// local key as detached for the module that maintained it.
func (s *Service) Detach(ctx context.Context, t profiles.ObjectType, key string) (profiles.PluginOrigin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	po, err := s.d.Profiles.Detach(ctx, t, key)
	if err != nil {
		return po, err
	}
	row, err := s.state(ctx, po.Module)
	if err != nil {
		return po, err
	}
	if !slices.Contains(row.Detached, po.LocalKey) {
		row.Detached = append(row.Detached, po.LocalKey)
	}
	return po, s.d.Repo.Save(ctx, row, s.d.Now())
}

// Reattach puts detached or orphaned objects back under the module: the
// keys stop being skipped and the plan that overwrites them with the
// generated content is held for the owner to review and apply.
func (s *Service) Reattach(ctx context.Context, id string, locals []string) (Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mod, err := s.module(id)
	if err != nil {
		return Preview{}, err
	}
	row, err := s.state(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	claim(&row, locals, func(local string) string {
		if k, ok := row.Orphaned[local]; ok {
			return k
		}
		return StoredKey(id, local)
	})
	g, err := s.generate(ctx, mod, row, s.effective(row).settings)
	if err != nil {
		return Preview{}, s.fail(ctx, row, err)
	}
	if err := s.hold(ctx, row, g.plan); err != nil {
		return Preview{}, err
	}
	return g.preview(), nil
}

// claim maps local keys onto owner objects the module is to maintain again.
func claim(row *store.ProviderRow, locals []string, keyOf func(string) string) {
	if row.Adopted == nil {
		row.Adopted = map[string]string{}
	}
	for _, l := range locals {
		row.Adopted[l] = keyOf(l)
		delete(row.Orphaned, l)
		row.Detached = slices.DeleteFunc(row.Detached, func(d string) bool { return d == l })
	}
}
