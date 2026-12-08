// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestPreviewWritesNothingAndSaveAppliesIt(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium", "high"}}
	pv, err := e.svc.Preview(ctx, fakeID, settings)
	if err != nil || pv.Plan.Count(ActCreate) != 3 || pv.DataVersion != "d1" || len(pv.Summary) != 1 {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if len(e.managed(t)) != 0 || e.bus.count() != 0 {
		t.Fatal("preview wrote something")
	}
	res, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, PlanID: pv.PlanID})
	if err != nil || len(res.Applied.Created) != 3 {
		t.Fatalf("save %+v %v", res, err)
	}
	m := e.managed(t)
	if m["medium"].Name != "medium · My devices" || m["nosound"].Key != StoredKey(fakeID, "nosound") {
		t.Fatalf("managed %+v", m)
	}
	row, _, _ := e.st.Providers().Get(ctx, fakeID)
	if row.AppliedHash == "" || row.AppliedModuleVersion != "1.0.0" || row.AppliedDataVersion != "d1" || row.Pending != nil || row.AppliedHostHash != HostHash(HostModel()) {
		t.Fatalf("state %+v", row)
	}
	d, err := e.svc.Detail(ctx, fakeID)
	if err != nil || d.State != StateOK || d.Profiles != 2 || d.Formats != 1 || d.Settings["sizes"] == nil || d.SettingsOrigin != "db" {
		t.Fatalf("detail %+v %v", d, err)
	}
}

func TestSaveRefusesAChangedPlan(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium"}}
	pv, _ := e.svc.Preview(ctx, fakeID, settings)
	e.mods.p.extra = "flac" // the module was updated in between
	_, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, PlanID: pv.PlanID})
	var pc PlanChangedError
	if !errors.As(err, &pc) || pc.Preview.PlanID == pv.PlanID {
		t.Fatalf("save: %v", err)
	}
	if len(e.managed(t)) != 0 {
		t.Fatal("a refused save wrote objects")
	}
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, PlanID: pc.Preview.PlanID}); err != nil {
		t.Fatal(err)
	}
}

func TestSaveIsIdempotent(t *testing.T) {
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium"}}
	e.save(t, settings)
	n := e.bus.count()
	res := e.save(t, settings)
	if !res.Applied.Empty() || e.bus.count() != n {
		t.Fatalf("second save wrote %+v (%d events)", res.Applied, e.bus.count()-n)
	}
}

func TestSettingsAreValidated(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Preview(context.Background(), fakeID, map[string]any{"sizes": []any{"giant"}})
	var se SettingsError
	if !errors.As(err, &se) || se.Problems[0].Path != "sizes" {
		t.Fatalf("%v", err)
	}
	if _, err := e.svc.Preview(context.Background(), "nope", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown provider: %v", err)
	}
}

func TestModuleFailureChangesNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	before := e.managed(t)
	for _, mode := range []string{"fail", "garbage"} {
		_, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: map[string]any{"mode": mode}, PlanID: "x"})
		var ge GenerateError
		if !errors.As(err, &ge) {
			t.Fatalf("%s: %v", mode, err)
		}
		if mode == "garbage" && len(ge.Paths) == 0 {
			t.Error("refused declaration must list its reasons")
		}
		if len(e.managed(t)) != len(before) {
			t.Fatalf("%s changed the managed set", mode)
		}
		v, _ := e.svc.List(ctx)
		if v[0].State != StateError || v[0].Error == "" {
			t.Fatalf("%s health %+v", mode, v[0])
		}
	}
	e.mods.openErr = errors.New("compile failed")
	if _, err := e.svc.Preview(ctx, fakeID, nil); err == nil {
		t.Fatal("open error swallowed")
	}
	e.mods.openErr = nil
	e.mods.mods[0].Active = false
	if _, err := e.svc.Preview(ctx, fakeID, nil); err == nil {
		t.Fatal("inactive module generated")
	}
}

func TestConfigSettingsWinAndLock(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    group: Living room\n    sizes: [high]\n")
	pv, err := e.svc.Preview(ctx, fakeID, map[string]any{"sizes": []any{"low"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range pv.Plan.Entries {
		if en.LocalKey == "low" {
			t.Fatal("UI settings used although the config file sets them")
		}
	}
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{PlanID: pv.PlanID}); !errors.Is(err, ErrLocked) {
		t.Fatalf("save under config: %v", err)
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if d.SettingsOrigin != "config" || d.Managed == nil || d.Settings["group"] != "Living room" {
		t.Fatalf("detail %+v", d)
	}
	_ = domain.KindTV
}

// fakeConfig loads a config file with the fake provider registered.
func fakeConfig(t *testing.T, yml string) *config.Config {
	t.Helper()
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: fakeID, Kind: plugin.KindProfiles, APIVersion: plugin.APIVersion, Name: "Fake", Delivery: "module",
		Settings: []plugin.Field{{Key: "group", Type: plugin.FieldText}, {Key: "sizes", Type: plugin.FieldList}, {Key: "mode", Type: plugin.FieldText}}}})
	cfg, err := config.LoadFrom(config.Source{Kind: config.SourceFile, Path: "/c.yml"}, config.Inputs{ReadFile: func(string) ([]byte, error) {
		return []byte(yml), nil
	}}, reg)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestModuleFieldErrorsBecomeSettingsErrors(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Preview(context.Background(), fakeID, map[string]any{"mode": "fielderr"})
	var se SettingsError
	if !errors.As(err, &se) || se.Problems[0].Path != "sizes" || se.Problems[0].Msg != "choose at least one size for Group 2" {
		t.Fatalf("%v", err)
	}
	_, err = e.svc.Preview(context.Background(), fakeID, map[string]any{"mode": "configerr"})
	var ge GenerateError
	if !errors.As(err, &ge) {
		t.Fatalf("a config error without a field stays a provider error: %v", err)
	}
	if _, err := e.svc.Preview(context.Background(), fakeID, map[string]any{"sizes": []any{}}); !errors.As(err, &se) {
		t.Fatalf("empty sizes refused by the schema: %v", err)
	}
}
