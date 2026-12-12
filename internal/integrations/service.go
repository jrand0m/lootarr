// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Repo persists the integrations added in the web UI (store.Integrations
// implements it).
type Repo interface {
	List(ctx context.Context, section string) ([]store.StoredIntegration, error)
	Get(ctx context.Context, section string, key domain.ObjectKey) (store.StoredIntegration, bool, error)
	Save(ctx context.Context, s store.StoredIntegration, now time.Time) error
	Delete(ctx context.Context, section string, key domain.ObjectKey) (bool, error)
}

// Health reads integration health (health.Registry implements it).
type Health interface {
	Get(ref domain.IntegrationRef) (domain.IntegrationHealth, bool)
}

// Publisher records events (events.Bus implements it).
type Publisher interface {
	Publish(ev domain.Event) (domain.Event, error)
}

// Deps wire the service.
type Deps struct {
	Repo    Repo
	Plugins *plugin.Registry
	Config  func() *config.Config
	Health  Health
	Running func(plugin.Kind) []instances.Running
	// Probe tests an unsaved instance without recording health.
	Probe func(ctx context.Context, kind plugin.Kind, inst config.Instance) error
	// Test tests a running instance and records its health.
	Test func(ctx context.Context, kind plugin.Kind, key domain.ObjectKey) error
	// InUse counts the live downloads of a download client.
	InUse func(ctx context.Context, key domain.ObjectKey) (int, error)
	Pub   Publisher
	Apply func() // rebuilds the running instances after a change
	Now   func() time.Time
	Log   *slog.Logger
}

// Service is the single writer of the integrations added in the web UI.
type Service struct {
	d      Deps
	mu     sync.Mutex // serialises writes
	stored atomic.Pointer[[]store.StoredIntegration]
}

// New builds the service; call Load before the first Merged.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &Service{d: d}
	s.stored.Store(&[]store.StoredIntegration{})
	return s
}

// Load reads the stored integrations.
func (s *Service) Load(ctx context.Context) error {
	if err := s.refresh(ctx); err != nil {
		return err
	}
	s.d.Log.Info("stored integrations loaded", "count", len(s.snapshot()))
	return nil
}

func (s *Service) refresh(ctx context.Context) error {
	list, err := s.d.Repo.List(ctx, "")
	if err != nil {
		return err
	}
	s.stored.Store(&list)
	return nil
}

// snapshot is the stored integrations as last read (none before Load).
func (s *Service) snapshot() []store.StoredIntegration { return *s.stored.Load() }

// Entries are the stored integrations as config entries.
func (s *Service) Entries() []config.Entry {
	stored := s.snapshot()
	out := make([]config.Entry, len(stored))
	for i, st := range stored {
		out[i] = entryOf(st)
	}
	return out
}

func entryOf(st store.StoredIntegration) config.Entry {
	values := maps.Clone(st.Settings)
	if values == nil {
		values = map[string]any{}
	}
	maps.Copy(values, st.Secrets)
	return config.Entry{Section: st.Section, Key: st.Key, Plugin: st.PluginID, Name: st.Name, Enabled: st.Enabled, Values: values}
}

// Merged is cfg plus the stored integrations, as the instance manager runs
// them: the config wins on a shared key.
func (s *Service) Merged(cfg *config.Config) *config.Config {
	out, _ := cfg.WithEntries(s.Entries())
	return out
}

// Input is a create or update request; nil fields keep their value on
// update and an empty secret keeps the stored one.
type Input struct {
	Key        domain.ObjectKey `json:"key"`
	Plugin     string           `json:"plugin"`
	Name       *string          `json:"name"`
	Enabled    *bool            `json:"enabled"`
	Settings   map[string]any   `json:"settings"`
	SaveAnyway bool             `json:"saveAnyway"` // keep the change although its test failed
}

// onto is st with the submitted name, enabled state and plugin; what was
// not submitted keeps its value in st.
func (in Input) onto(st store.StoredIntegration) store.StoredIntegration {
	if in.Name != nil {
		st.Name = *in.Name
	}
	if in.Enabled != nil {
		st.Enabled = *in.Enabled
	}
	st.PluginID = cmp.Or(in.Plugin, st.PluginID)
	return st
}

func editable(section string) (Section, error) {
	sec, ok := SectionOf(section)
	if !ok {
		return Section{}, ErrNotFound
	}
	if !sec.Editable {
		return sec, ErrNotEditable
	}
	return sec, nil
}

// Create adds an integration; an enabled one must pass its test first.
func (s *Service) Create(ctx context.Context, section string, in Input) (Row, error) {
	sec, err := editable(section)
	if err != nil {
		return Row{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := domain.ParseObjectKey(string(in.Key)); err != nil {
		return Row{}, invalid("key", err.Error())
	}
	if in.Key == "test" {
		return Row{}, invalid("key", `"test" is reserved; choose another key`)
	}
	if _, ok, err := s.d.Repo.Get(ctx, section, in.Key); err != nil {
		return Row{}, err
	} else if ok || s.d.Config().Defines(section, in.Key) {
		return Row{}, ErrExists
	}
	next := in.onto(store.StoredIntegration{Section: section, Key: in.Key, Enabled: true})
	next.Settings, next.Secrets = s.split(next.PluginID, in.Settings, nil)
	return s.save(ctx, sec, next, in.SaveAnyway, "created", Diff(store.StoredIntegration{Name: next.Name, PluginID: next.PluginID}, next))
}

// Update changes an integration added in the web UI. An identical update
// changes nothing and records nothing.
func (s *Service) Update(ctx context.Context, section string, key domain.ObjectKey, in Input) (Row, error) {
	sec, err := editable(section)
	if err != nil {
		return Row{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Config().Defines(section, key) {
		return Row{}, ErrManaged
	}
	old, ok, err := s.d.Repo.Get(ctx, section, key)
	if err != nil {
		return Row{}, err
	}
	if !ok {
		return Row{}, ErrNotFound
	}
	next := in.onto(old)
	if in.Settings != nil {
		next.Settings, next.Secrets = s.split(next.PluginID, in.Settings, old.Secrets)
	}
	fields := Diff(old, next)
	switch {
	case len(fields) > 0:
		return s.save(ctx, sec, next, in.SaveAnyway, "updated", fields)
	case next.Enabled != old.Enabled:
		return s.save(ctx, sec, next, in.SaveAnyway, map[bool]string{true: "enabled", false: "disabled"}[next.Enabled], nil)
	}
	return s.Get(ctx, section, key)
}

// split sorts submitted values into settings and secrets by the plugin's
// manifest; an empty value is left out, except that an empty secret keeps
// the stored one.
func (s *Service) split(pluginID string, values, prevSecrets map[string]any) (settings, secrets map[string]any) {
	secret := map[string]bool{}
	if reg, ok := s.d.Plugins.Get(pluginID); ok {
		for _, f := range reg.Manifest.Settings {
			secret[f.Key] = f.IsSecret()
		}
	}
	settings, secrets = map[string]any{}, map[string]any{}
	for k, v := range values {
		switch {
		case !empty(v) && secret[k]:
			secrets[k] = v
		case !empty(v):
			settings[k] = v
		case secret[k] && prevSecrets[k] != nil:
			secrets[k] = prevSecrets[k]
		}
	}
	return settings, secrets
}

func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// save validates, tests an enabled entry, stores it, applies it and
// records the change.
func (s *Service) save(ctx context.Context, sec Section, next store.StoredIntegration, anyway bool, action string, fields []string) (Row, error) {
	inst, errs := config.CheckEntry(s.d.Plugins, entryOf(next))
	if len(errs) > 0 {
		inv := &InvalidError{}
		for _, e := range errs {
			inv.Fields = append(inv.Fields, FieldError{Field: e.Path, Msg: e.Msg})
		}
		return Row{}, inv
	}
	test := "skipped"
	if next.Enabled {
		res := s.probe(ctx, sec.Kind, inst)
		test = map[bool]string{true: "passed", false: "failed"}[res.OK]
		if !res.OK && !anyway {
			return Row{}, &InvalidError{Test: &res}
		}
	}
	next.UpdatedBy = "user"
	if err := s.d.Repo.Save(ctx, next, s.d.Now()); err != nil {
		return Row{}, err
	}
	s.publish(next, domain.IntegrationChange{Action: action, Fields: fields, Test: test, SavedAnyway: test == "failed"})
	return s.changed(ctx, sec.ID, next.Key)
}

// Delete removes an integration added in the web UI. A download client
// with live downloads stays: disabling it is always possible.
func (s *Service) Delete(ctx context.Context, section string, key domain.ObjectKey) error {
	sec, err := editable(section)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Config().Defines(section, key) {
		return ErrManaged
	}
	old, ok, err := s.d.Repo.Get(ctx, section, key)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	if err := s.refuseInUse(ctx, sec.Kind, key); err != nil {
		return err
	}
	if _, err := s.d.Repo.Delete(ctx, section, key); err != nil {
		return err
	}
	s.publish(old, domain.IntegrationChange{Action: "deleted"})
	_, err = s.changed(ctx, section, key)
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	return err
}

// refuseInUse refuses to remove a download client that live downloads
// still use.
func (s *Service) refuseInUse(ctx context.Context, kind plugin.Kind, key domain.ObjectKey) error {
	if kind != plugin.KindDownloader {
		return nil
	}
	n, err := s.d.InUse(ctx, key)
	if err != nil {
		return err
	}
	if n > 0 {
		return &InUseError{Downloads: n}
	}
	return nil
}

func (s *Service) publish(st store.StoredIntegration, c domain.IntegrationChange) {
	c.Section, c.Key, c.Name, c.Plugin = st.Section, string(st.Key), st.Name, st.PluginID
	if _, err := s.d.Pub.Publish(domain.Event{Type: domain.EvIntegrationChanged, Actor: "user", Data: c}); err != nil {
		s.d.Log.Warn("record integration change", "section", st.Section, "key", st.Key, "err", err)
	}
}

func (s *Service) changed(ctx context.Context, section string, key domain.ObjectKey) (Row, error) {
	if err := s.refresh(ctx); err != nil {
		return Row{}, err
	}
	s.d.Apply()
	return s.Get(ctx, section, key)
}
