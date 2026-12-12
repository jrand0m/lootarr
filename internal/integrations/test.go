// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// TestResult is what a connection test found.
type TestResult struct {
	OK      bool   `json:"ok"`
	Class   string `json:"class,omitempty"`
	Message string `json:"message"`
	Elapsed int64  `json:"elapsedMs"`
	// Warnings name accepted settings that are likely to cause trouble.
	Warnings []string `json:"warnings,omitempty"`
}

// TestDraft tests unsaved settings without recording health. An empty
// secret of a stored entry tests with the stored value.
func (s *Service) TestDraft(ctx context.Context, section string, in Input) (TestResult, error) {
	sec, err := editable(section)
	if err != nil {
		return TestResult{}, err
	}
	key := in.Key
	if key == "" {
		key = "draft"
	}
	prev, _, _ := s.d.Repo.Get(ctx, section, key)
	next := store.StoredIntegration{Section: section, Key: key, PluginID: cmp.Or(in.Plugin, prev.PluginID), Enabled: true}
	next.Settings, next.Secrets = s.split(next.PluginID, in.Settings, prev.Secrets)
	inst, errs := config.CheckEntry(s.d.Plugins, entryOf(next))
	if len(errs) > 0 {
		return TestResult{}, invalid(errs[0].Path, errs[0].Msg)
	}
	return s.probe(ctx, sec.Kind, inst), nil
}

// TestSaved tests a running integration and records its health.
func (s *Service) TestSaved(ctx context.Context, section string, key domain.ObjectKey) (TestResult, error) {
	sec, ok := SectionOf(section)
	if !ok {
		return TestResult{}, ErrNotFound
	}
	inst, ok := s.Merged(s.d.Config()).Instances[section][key]
	if !ok {
		return TestResult{}, ErrNotFound
	}
	start := time.Now()
	return s.result(s.d.Test(ctx, sec.Kind, key), inst, start), nil
}

func (s *Service) probe(ctx context.Context, kind plugin.Kind, inst config.Instance) TestResult {
	start := time.Now()
	return s.result(s.d.Probe(ctx, kind, inst), inst, start)
}

func (s *Service) result(err error, inst config.Instance, start time.Time) TestResult {
	res := TestResult{OK: true, Message: "connected"}
	if err != nil {
		res = TestResult{Class: classOf(err), Message: err.Error()}
	}
	res.Elapsed = time.Since(start).Milliseconds()
	if reg, ok := s.d.Plugins.Get(inst.Type); ok {
		for _, w := range reg.Manifest.Warnings(inst.Settings) {
			res.Warnings = append(res.Warnings, w.Label+": "+w.Message)
		}
	}
	return res
}

func classOf(err error) string {
	if c := plugin.ClassOf(err); c != "" {
		return string(c)
	}
	if errors.Is(err, context.Canceled) {
		return string(plugin.ClassTimeout)
	}
	return string(plugin.ClassifyTransport(err))
}
