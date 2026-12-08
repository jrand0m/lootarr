// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// fakeProvider declares, per tier in the "sizes" setting, one profile scoring
// one "sound" format; "fail" and "garbage" settings misbehave.
type fakeProvider struct {
	mu          sync.Mutex
	calls       int
	extra       string // a codec added to the format, to simulate a data update ("renamed" renames the profiles)
	badDescribe bool
}

var fakeSchema = abi.Schema{Fields: []abi.Field{
	{Key: "group", Type: abi.TypeString, Label: "Group", Default: "My devices"},
	{Key: "sizes", Type: abi.TypeListEnum, Label: "Sizes", MinItems: 1, Default: []any{"medium"},
		Options: []abi.Option{{Value: "low", Label: "Low"}, {Value: "medium", Label: "Medium"}, {Value: "high", Label: "High"}}},
	{Key: "mode", Type: abi.TypeString, Label: "Mode"},
}}

func (f *fakeProvider) Describe(context.Context) (abi.Describe, error) {
	if f.badDescribe {
		return abi.Describe{DataVersion: "d1", Onboarding: &abi.Onboarding{Title: "Set up", Steps: []abi.OnboardingStep{{Title: "S", Fields: []string{"ghost"}}}}}, nil
	}
	return abi.Describe{DataVersion: "d1", Onboarding: &abi.Onboarding{Title: "Set up", Steps: []abi.OnboardingStep{{Title: "Sizes", Fields: []string{"sizes"}}}}}, nil
}

func (f *fakeProvider) Generate(_ context.Context, r abi.GenerateRequest) (json.RawMessage, error) {
	f.mu.Lock()
	f.calls++
	extra := f.extra
	f.mu.Unlock()
	switch r.Settings["mode"] {
	case "fail":
		return nil, errors.New("trap")
	case "fielderr":
		return nil, &abi.Error{Class: abi.ClassConfig, Message: "sizes: choose at least one size for Group 2"}
	case "configerr":
		return nil, &abi.Error{Class: abi.ClassConfig, Message: "something else"}
	case "unknownfield":
		return nil, &abi.Error{Class: abi.ClassConfig, Message: "nope: not a setting"}
	case "garbage":
		return json.RawMessage(`{"formats":[{"key":"x","name":"X","conditions":[{"kind":"subtitle","values":["pgs"]}]}],"profiles":[]}`), nil
	}
	name, _ := r.Settings["group"].(string)
	audio := []string{"dts", "truehd"}
	if extra != "" && extra != "renamed" {
		audio = append(audio, extra)
	}
	d := abi.Declaration{Formats: []abi.FormatDecl{{Key: "nosound", Name: "Won't play on " + name + ": sound",
		Conditions: []abi.ConditionDecl{{Kind: "audio", Values: audio}}}}, Summary: []string{"summary"}}
	sizes, _ := r.Settings["sizes"].([]any)
	for _, sz := range sizes {
		s := sz.(string)
		pname := s + " · " + name
		if extra == "renamed" {
			pname += " 2"
		}
		d.Profiles = append(d.Profiles, abi.ProfileDecl{Key: s, Name: pname, Kinds: []string{"tv", "movie"},
			Groups: []abi.GroupDecl{{Name: "1080p", Qualities: []string{"webdl-1080p"}}}, Cutoff: "1080p", Upgrades: true,
			Scores: []abi.ScoreDecl{{Format: "nosound", Reject: true}}})
	}
	return json.Marshal(d)
}

type fakeModules struct {
	mods    []Module
	p       *fakeProvider
	openErr error
	opened  int
}

func (m *fakeModules) Providers() []Module { return m.mods }

func (m *fakeModules) Open(string) (plugin.ProfileProvider, func(), error) {
	if m.openErr != nil {
		return nil, nil, m.openErr
	}
	m.opened++
	return m.p, func() {}, nil
}

type fakeBus struct {
	mu     sync.Mutex
	events []domain.Event
}

func (b *fakeBus) Publish(ev domain.Event) (domain.Event, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, ev)
	return ev, nil
}

func (b *fakeBus) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events)
}

type env struct {
	svc  *Service
	prof *profiles.Service
	st   *store.Store
	mods *fakeModules
	bus  *fakeBus
	cfg  *config.Config
}

const fakeID = "fakeprov"

func newEnv(t *testing.T) *env {
	t.Helper()
	t.Cleanup(decide.WithCatalog(nil))
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e := &env{st: st, bus: &fakeBus{}, mods: &fakeModules{p: &fakeProvider{},
		mods: []Module{{ID: fakeID, Name: "Fake provider", Version: "1.0.0", Schema: fakeSchema, Active: true}}}}
	cfgFn := func() *config.Config { return e.cfg }
	e.prof = profiles.New(profiles.Deps{Repo: st.Quality(), Config: cfgFn, Pub: e.bus, Log: slog.New(slog.DiscardHandler)})
	if err := e.prof.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	e.svc = New(Deps{Modules: e.mods, Profiles: e.prof, Repo: st.Providers(), Config: cfgFn, Log: slog.New(slog.DiscardHandler),
		Now: func() time.Time { return clock }})
	return e
}

// save previews then saves settings, failing the test on error.
func (e *env) save(t *testing.T, settings map[string]any) Result {
	t.Helper()
	ctx := context.Background()
	pv, err := e.svc.Preview(ctx, fakeID, settings)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, PlanID: pv.PlanID})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (e *env) managed(t *testing.T) map[string]profiles.ObjectInfo {
	t.Helper()
	objs, err := e.prof.Managed(context.Background(), fakeID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]profiles.ObjectInfo{}
	for _, o := range objs {
		out[o.Local] = o
	}
	return out
}
