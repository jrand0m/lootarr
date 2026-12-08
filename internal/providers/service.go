// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugin/schema"
	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Module is an installed profile-provider module as the service sees it.
type Module struct {
	ID      string
	Name    string
	Version string
	Schema  abi.Schema
	Active  bool
}

// Modules finds provider modules and opens a running instance of one.
type Modules interface {
	Providers() []Module
	// Open starts an instance; close releases it.
	Open(id string) (p plugin.ProfileProvider, close func(), err error)
}

// Writer is the profile service: the one writer of formats and profiles.
type Writer interface {
	Objects(ctx context.Context) ([]profiles.ObjectInfo, error)
	ApplyProvider(ctx context.Context, module, version string, ops []profiles.ProviderOp) (profiles.ApplyResult, error)
	Detach(ctx context.Context, t profiles.ObjectType, key string) (profiles.PluginOrigin, error)
}

// Repo persists provider state (store.Providers implements it).
type Repo interface {
	Get(ctx context.Context, moduleID string) (store.ProviderRow, bool, error)
	List(ctx context.Context) ([]store.ProviderRow, error)
	Save(ctx context.Context, p store.ProviderRow, now time.Time) error
}

// Deps wire the service.
type Deps struct {
	Modules  Modules
	Profiles Writer
	Repo     Repo
	Config   func() *config.Config
	Now      func() time.Time
	Log      *slog.Logger
	// Host is the host model (HostModel when nil; tests vary it).
	Host func() abi.HostModel
	// Catalogue lists the providers the plugin catalogue offers (none when nil).
	Catalogue func(ctx context.Context) []CatalogueOffer
	// UIInstall reports whether modules may be installed from the web UI.
	UIInstall func() bool
	// Prefs records the first-run offer as shown.
	Prefs Prefs
	// Reassign moves the series and movies using one profile onto another,
	// through their own services, and returns how many moved.
	Reassign func(ctx context.Context, from, to string) (int, error)
}

// Prefs is the small settings store (store.Settings).
type Prefs interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string) error
}

// Errors the API maps to statuses.
var (
	ErrNotFound = errors.New("no such profile provider")
	ErrLocked   = errors.New("the settings of this provider are set in the config file; change them there")
	ErrNoPlan   = errors.New("no changes are waiting")
)

// SettingsError lists invalid settings.
type SettingsError struct{ Problems schema.Problems }

func (e SettingsError) Error() string { return "invalid settings: " + e.Problems.Error() }

// GenerateError is a module failure or a refused declaration; nothing was
// written.
type GenerateError struct {
	Msg   string      `json:"message"`
	Paths []PathError `json:"problems,omitempty"`
}

func (e GenerateError) Error() string {
	if len(e.Paths) == 0 {
		return e.Msg
	}
	return fmt.Sprintf("%s: %s", e.Msg, Summarise(e.Paths))
}

// Summarise names the first three problems and counts the rest.
func Summarise(ps []PathError) string {
	if len(ps) > 3 {
		return fmt.Sprintf("%v and %d more", ps[:3], len(ps)-3)
	}
	return fmt.Sprint(ps)
}

// PlanChangedError refuses a save or apply whose plan is no longer the one
// previewed; it carries the new preview.
type PlanChangedError struct{ Preview Preview }

func (e PlanChangedError) Error() string {
	return "the changes differ from the preview; review them again"
}

// Preview is what generating with some settings would do.
type Preview struct {
	PlanID      string        `json:"planId"`
	Plan        Plan          `json:"plan"`
	Summary     []string      `json:"summary"`
	Warnings    []abi.Warning `json:"warnings"`
	Explain     []abi.Section `json:"explain"`
	DataVersion string        `json:"dataVersion,omitempty"`
}

// Service is the one writer of provider state; module calls and plans run
// under its lock, writes to formats and profiles go through the Writer.
type Service struct {
	d  Deps
	mu sync.Mutex
}

// New builds the service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Host == nil {
		d.Host = HostModel
	}
	return &Service{d: d}
}

func (s *Service) cfg() *config.Config {
	if s.d.Config == nil {
		return nil
	}
	return s.d.Config()
}

func (s *Service) module(id string) (Module, error) {
	for _, m := range s.d.Modules.Providers() {
		if m.ID == id {
			return m, nil
		}
	}
	return Module{}, ErrNotFound
}

// state reads a module's stored state (a fresh one when it has none).
func (s *Service) state(ctx context.Context, id string) (store.ProviderRow, error) {
	row, ok, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return row, err
	}
	if !ok {
		row = store.ProviderRow{ModuleID: id, ApplyUpdates: "ask"}
	}
	return row, nil
}

// effective is the settings and applyUpdates in force: the config entry
// when there is one (locked), else the saved row.
type effective struct {
	settings     map[string]any
	applyUpdates string
	locked       bool
}

func (s *Service) effective(row store.ProviderRow) effective {
	if p, ok := s.cfg().ProfileProvider(row.ModuleID); ok {
		return effective{settings: p.Settings, applyUpdates: p.ApplyUpdates, locked: true}
	}
	var settings map[string]any
	_ = json.Unmarshal(row.Settings, &settings) // written by Save as a JSON object
	return effective{settings: settings, applyUpdates: orAsk(row.ApplyUpdates)}
}

func orAsk(s string) string {
	if s == "auto" {
		return s
	}
	return "ask"
}

// generation is one module run: the declaration, its plan and texts.
type generation struct {
	mod         Module
	v           Validated
	plan        Plan
	dataVersion string
	host        string
}

func (g generation) preview() Preview {
	return Preview{PlanID: g.plan.ID, Plan: g.plan, Summary: g.v.Summary(), Warnings: g.v.Warnings(), Explain: g.v.Explain(),
		DataVersion: g.dataVersion}
}

// generate validates settings, runs the module and plans the result.
func (s *Service) generate(ctx context.Context, mod Module, row store.ProviderRow, settings map[string]any) (generation, error) {
	if ps := schema.Validate(mod.Schema, settings); len(ps) > 0 {
		return generation{}, SettingsError{Problems: ps}
	}
	if !mod.Active {
		return generation{}, GenerateError{Msg: "the plugin is not active"}
	}
	p, closeFn, err := s.d.Modules.Open(mod.ID)
	if err != nil {
		return generation{}, GenerateError{Msg: "the plugin could not start: " + err.Error()}
	}
	defer closeFn()
	host := s.d.Host()
	g := generation{mod: mod, host: HostHash(host), dataVersion: dataVersion(ctx, p, mod.Schema)}
	v, err := declare(ctx, p, mod, settings, host)
	if err != nil {
		return generation{}, err
	}
	g.v = v
	objs, err := s.d.Profiles.Objects(ctx)
	if err != nil {
		return generation{}, err
	}
	g.plan = Diff(objs, v, State{Detached: row.Detached, Adopted: row.Adopted, ShortName: mod.Name})
	g.plan.Adoption = Candidates(objs, g.plan, mod.Name)
	return g, nil
}

// dataVersion is the module's data version ("" when describe fails).
func dataVersion(ctx context.Context, p plugin.ProfileProvider, sc abi.Schema) string {
	if d, err := p.Describe(ctx); err == nil && len(CheckDescribe(d, sc)) == 0 {
		return d.DataVersion
	}
	return ""
}

// declare runs generate and parses the answer.
func declare(ctx context.Context, p plugin.ProfileProvider, mod Module, settings map[string]any, host abi.HostModel) (Validated, error) {
	raw, err := p.Generate(ctx, abi.GenerateRequest{Settings: schema.ModuleValues(mod.Schema, settings), Host: host})
	if err != nil {
		if fe, ok := fieldError(err, mod.Schema); ok {
			return Validated{}, fe
		}
		return Validated{}, GenerateError{Msg: "the plugin failed to generate: " + err.Error()}
	}
	v, errs := Parse(raw, host, mod.ID)
	if len(errs) > 0 {
		return Validated{}, GenerateError{Msg: "the plugin returned formats or profiles lootarr refuses", Paths: errs}
	}
	return v, nil
}

// fail records a generation error as the provider's health; the managed set
// is left as it was.
func (s *Service) fail(ctx context.Context, row store.ProviderRow, err error) error {
	var ge GenerateError
	if errors.As(err, &ge) {
		row.Error = ge.Error()
		if serr := s.d.Repo.Save(ctx, row, s.d.Now()); serr != nil {
			return serr
		}
		s.d.Log.Warn("profile provider generation failed", "plugin", row.ModuleID, "err", err)
	}
	return err
}

// Preview generates with the given settings (nil: the settings in force)
// and plans the result; nothing is written.
func (s *Service) Preview(ctx context.Context, id string, settings map[string]any) (Preview, error) {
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
	if eff := s.effective(row); settings == nil || eff.locked {
		settings = eff.settings
	}
	g, err := s.generate(ctx, mod, row, settings)
	if err != nil {
		return Preview{}, err
	}
	return g.preview(), nil
}

// SaveRequest is a settings save after a preview.
type SaveRequest struct {
	Settings     map[string]any `json:"settings"`
	ApplyUpdates string         `json:"applyUpdates"`
	PlanID       string         `json:"planId"`
	// Choices are adoption choices made on the same preview.
	Choices []AdoptChoice `json:"choices,omitempty"`
}

// Result is what an apply did.
type Result struct {
	Plan    Plan                 `json:"plan"`
	Applied profiles.ApplyResult `json:"applied"`
}

// Save stores the settings and applies exactly the previewed plan; when the
// plan changed since the preview nothing is saved and the new preview is
// returned in a PlanChangedError.
func (s *Service) Save(ctx context.Context, id string, req SaveRequest) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mod, err := s.module(id)
	if err != nil {
		return Result{}, err
	}
	row, err := s.state(ctx, id)
	if err != nil {
		return Result{}, err
	}
	if s.effective(row).locked {
		return Result{}, ErrLocked
	}
	g, err := s.generate(ctx, mod, row, req.Settings)
	if err != nil {
		return Result{}, s.fail(ctx, row, err)
	}
	if g.plan.ID != req.PlanID {
		return Result{}, PlanChangedError{Preview: g.preview()}
	}
	row.Settings, _ = json.Marshal(orEmpty(req.Settings))
	row.ApplyUpdates = orAsk(req.ApplyUpdates)
	if len(req.Choices) > 0 {
		res, err := s.adoptWith(ctx, mod, row, req.Settings, g, req.Choices)
		return res.Result, err
	}
	return s.apply(ctx, row, g, g.plan)
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// Apply applies the changes waiting for the owner, if the plan is still the
// one shown.
func (s *Service) Apply(ctx context.Context, id, planID string) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mod, err := s.module(id)
	if err != nil {
		return Result{}, err
	}
	row, err := s.state(ctx, id)
	if err != nil {
		return Result{}, err
	}
	g, err := s.generate(ctx, mod, row, s.effective(row).settings)
	if err != nil {
		return Result{}, s.fail(ctx, row, err)
	}
	if g.plan.ID != planID {
		return Result{}, PlanChangedError{Preview: g.preview()}
	}
	return s.apply(ctx, row, g, g.plan)
}

// apply writes plan p (all or part of g's plan) through the profile service
// and records what was applied; a part left out stays waiting.
func (s *Service) apply(ctx context.Context, row store.ProviderRow, g generation, p Plan) (Result, error) {
	var res profiles.ApplyResult
	if !p.Empty() {
		var err error
		if res, err = s.d.Profiles.ApplyProvider(ctx, g.mod.ID, g.mod.Version, p.Ops()); err != nil {
			return Result{}, err
		}
	}
	rest := g.plan.Filter(func(e Entry) bool { return writes(e.Action) && !contains(p, e) })
	row.Pending = nil
	if !rest.Empty() {
		row.Pending, _ = json.Marshal(rest)
	}
	if rest.Empty() {
		row.AppliedHash = g.v.Hash()
	}
	row.AppliedModuleVersion, row.AppliedDataVersion, row.AppliedHostHash = g.mod.Version, g.dataVersion, g.host
	row.AppliedAt, row.Error = s.d.Now(), ""
	if err := s.d.Repo.Save(ctx, row, s.d.Now()); err != nil {
		return Result{}, err
	}
	return Result{Plan: p, Applied: res}, nil
}

func contains(p Plan, e Entry) bool {
	for _, x := range p.Entries {
		if x.Type == e.Type && x.Key == e.Key {
			return writes(x.Action)
		}
	}
	return false
}

// hold records a plan as waiting for the owner.
func (s *Service) hold(ctx context.Context, row store.ProviderRow, p Plan) error {
	row.Pending, _ = json.Marshal(p)
	row.Error = ""
	return s.d.Repo.Save(ctx, row, s.d.Now())
}

// fieldError turns a module's config error naming a setting ("g2Sizes: …")
// into a settings error on that field.
func fieldError(err error, s abi.Schema) (SettingsError, bool) {
	var ae *abi.Error
	if !errors.As(err, &ae) || ae.Class != abi.ClassConfig {
		return SettingsError{}, false
	}
	key, msg, found := strings.Cut(ae.Message, ": ")
	if _, known := schema.FieldOf(s, key); !found || !known {
		return SettingsError{}, false
	}
	return SettingsError{Problems: schema.Problems{{Path: key, Msg: msg}}}, true
}
