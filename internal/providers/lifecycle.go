// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"
	"slices"

	"github.com/jrand0m/lootarr/internal/plugin/schema"
	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/internal/store"
)

type schemaProblem = schema.Problem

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
	ops := releaseOps(objs, id, &row)
	if len(ops) == 0 && len(row.Orphaned) == 0 {
		return nil
	}
	if _, err := s.d.Profiles.ApplyProvider(ctx, id, s.versionOf(id, row), ops); err != nil {
		return err
	}
	row.Pending, row.AppliedHash = nil, ""
	return s.d.Repo.Save(ctx, row, s.d.Now())
}

// releaseOps hands every object of the module to the owner and records the
// keys in the row's orphan list.
func releaseOps(objs []profiles.ObjectInfo, id string, row *store.ProviderRow) []profiles.ProviderOp {
	if row.Orphaned == nil {
		row.Orphaned = map[string]string{}
	}
	var ops []profiles.ProviderOp
	for _, o := range objs {
		if o.Origin == "plugin" && o.Module == id {
			ops = append(ops, profiles.ProviderOp{Type: o.Type, Action: profiles.ActRelease, Key: o.Key})
			row.Orphaned[o.Local] = o.Key
		}
	}
	return ops
}

// versionOf is the module's version for History, else the one last applied.
func (s *Service) versionOf(id string, row store.ProviderRow) string {
	if m, err := s.module(id); err == nil && m.Version != "" {
		return m.Version
	}
	return row.AppliedModuleVersion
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

// Adopt applies the owner's adoption choices: keep changes nothing; adopt
// makes the owner object managed (same key, same items) with the generated
// content; replace moves the items using the old profile onto the generated
// one and leaves the old object as it was. The plan must be the one shown.
func (s *Service) Adopt(ctx context.Context, id string, req AdoptRequest) (AdoptResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mod, err := s.module(id)
	if err != nil {
		return AdoptResult{}, err
	}
	row, err := s.state(ctx, id)
	if err != nil {
		return AdoptResult{}, err
	}
	settings := s.effective(row).settings
	g, err := s.generate(ctx, mod, row, settings)
	if err != nil {
		return AdoptResult{}, s.fail(ctx, row, err)
	}
	if g.plan.ID != req.PlanID {
		return AdoptResult{}, PlanChangedError{Preview: g.preview()}
	}
	return s.adoptWith(ctx, mod, row, settings, g, req.Choices)
}

// adoptWith claims the adopted owner objects, regenerates, applies the plan
// and moves the items of replaced profiles. Callers hold mu and checked g's
// plan id.
func (s *Service) adoptWith(ctx context.Context, mod Module, row store.ProviderRow, settings map[string]any, g generation, choices []AdoptChoice) (AdoptResult, error) {
	sorted, err := sortChoices(g.plan.Adoption, choices)
	if err != nil {
		return AdoptResult{}, err
	}
	claim(&row, sorted.adopt, func(l string) string { return sorted.targets[l] })
	g, err = s.generate(ctx, mod, row, settings)
	if err != nil {
		return AdoptResult{}, s.fail(ctx, row, err)
	}
	res, err := s.apply(ctx, row, g, g.plan)
	if err != nil {
		return AdoptResult{}, err
	}
	out := AdoptResult{Result: res, Moved: map[string]int{}}
	return out, s.moveItems(ctx, row, mod.ID, sorted.replace, out.Moved)
}

// sortedChoices are the owner's choices checked against the candidates.
type sortedChoices struct {
	adopt   []string          // local keys to adopt
	targets map[string]string // local key → adopted owner object
	replace []Candidate
}

func choiceError(msg string) error {
	return SettingsError{Problems: []schemaProblem{{Path: "choices", Msg: msg}}}
}

// sortChoices checks each choice names a candidate and splits them by
// action; keep needs nothing.
func sortChoices(cands []Candidate, choices []AdoptChoice) (sortedChoices, error) {
	valid := map[string]Candidate{}
	for _, c := range cands {
		valid[c.DeclaredKey+"|"+c.TargetKey] = c
	}
	out := sortedChoices{targets: map[string]string{}}
	for _, ch := range choices {
		if err := out.take(valid, ch); err != nil {
			return out, err
		}
	}
	return out, nil
}

// take files one choice; keep needs nothing.
func (sc *sortedChoices) take(valid map[string]Candidate, ch AdoptChoice) error {
	if ch.Action == ChoiceKeep || ch.Action == "" {
		return nil
	}
	c, ok := valid[ch.DeclaredKey+"|"+ch.TargetKey]
	switch {
	case !ok:
		return choiceError("names no adoption candidate (" + ch.TargetKey + ")")
	case ch.Action == ChoiceAdopt:
		sc.adopt, sc.targets[ch.DeclaredKey] = append(sc.adopt, ch.DeclaredKey), ch.TargetKey
	case ch.Action == ChoiceReplace && c.Type == profiles.TypeProfile:
		sc.replace = append(sc.replace, c)
	default:
		return choiceError("replace applies to profiles only")
	}
	return nil
}

// moveItems moves the items of each replaced profile onto the generated one.
func (s *Service) moveItems(ctx context.Context, row store.ProviderRow, id string, replace []Candidate, moved map[string]int) error {
	if len(replace) > 0 && s.d.Reassign == nil {
		return errors.New("moving items between profiles is not available")
	}
	for _, c := range replace {
		n, err := s.d.Reassign(ctx, c.TargetKey, s.storedFor(row, id, c.DeclaredKey))
		if err != nil {
			return err
		}
		moved[c.TargetKey] = n
	}
	return nil
}

func (s *Service) storedFor(row store.ProviderRow, id, local string) string {
	if k, ok := row.Adopted[local]; ok {
		return k
	}
	return StoredKey(id, local)
}
