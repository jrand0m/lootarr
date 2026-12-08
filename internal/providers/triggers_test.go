// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func pendingCount(t *testing.T, e *env) int {
	t.Helper()
	v, err := e.svc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return v[0].Waiting
}

func TestModuleUpdateHoldsChangesByDefault(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModInstalled); err != nil || len(e.managed(t)) != 0 {
		t.Fatalf("a fresh install with nothing configured creates nothing: %v", err)
	}
	e.save(t, map[string]any{"sizes": []any{"medium", "high"}})
	before := e.managed(t)["nosound"].Hash
	e.mods.p.extra = "flac"
	e.mods.mods[0].Version = "1.1.0"
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUpdated); err != nil {
		t.Fatal(err)
	}
	if e.managed(t)["nosound"].Hash != before {
		t.Fatal("ask: the update applied without the owner")
	}
	v, _ := e.svc.List(ctx)
	if v[0].State != StateChangesWaiting || v[0].Waiting != 1 {
		t.Fatalf("%+v", v[0])
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if d.Pending == nil || d.Pending.Count(ActUpdate) != 1 {
		t.Fatalf("pending %+v", d.Pending)
	}
	if _, err := e.svc.Apply(ctx, fakeID, d.Pending.ID); err != nil {
		t.Fatal(err)
	}
	if e.managed(t)["nosound"].Hash == before || pendingCount(t, e) != 0 {
		t.Fatal("apply did not apply")
	}
	if err := e.svc.OnModuleChanged(ctx, "notaprovider", ModUpdated); err != nil {
		t.Fatal(err)
	}
}

func TestAutoAppliesUpdatesButHoldsRetires(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium", "high"}}
	pv, _ := e.svc.Preview(ctx, fakeID, settings)
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, ApplyUpdates: "auto", PlanID: pv.PlanID}); err != nil {
		t.Fatal(err)
	}
	// the module now declares only one tier and a changed format
	e.mods.p.extra = "flac"
	e.mods.mods[0].Schema = fakeSchema
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModRolledBack); err != nil {
		t.Fatal(err)
	}
	if e.managed(t)["nosound"].Hash == "" {
		t.Fatal("format gone")
	}
	row, _, _ := e.st.Providers().Get(ctx, fakeID)
	if row.Pending != nil {
		t.Fatalf("nothing to hold: %s", row.Pending)
	}
	// drop a tier through a data change: simulated by changing the saved settings directly
	row.Settings = []byte(`{"sizes":["medium"]}`)
	_ = e.st.Providers().Save(ctx, row, e.svc.d.Now())
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUpdated); err != nil {
		t.Fatal(err)
	}
	if _, kept := e.managed(t)["high"]; !kept {
		t.Fatal("auto applied a retire")
	}
	if pendingCount(t, e) != 1 {
		t.Fatalf("retire not held")
	}
}

func TestStartRegeneratesOnHostChangeOnly(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	calls := e.mods.p.calls
	e.svc.Start(ctx)
	if e.mods.p.calls != calls {
		t.Fatal("start regenerated with nothing changed")
	}
	e.svc.d.Host = func() abi.HostModel {
		h := HostModel()
		h.Conditions["audio"] = append(h.Conditions["audio"], "mpegh")
		return h
	}
	e.svc.Start(ctx)
	if e.mods.p.calls != calls+1 {
		t.Fatalf("start did not check once after an upgrade (%d calls)", e.mods.p.calls-calls)
	}
	e.svc.Start(ctx) // host hash recorded: no further run
	if e.mods.p.calls != calls+1 {
		t.Fatal("start ran again")
	}
}

func TestConfigManagedSettingsApplyAtConfigApply(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [low, high]\n")
	e.svc.OnConfigApplied(ctx)
	m := e.managed(t)
	if _, ok := m["low"]; !ok || len(m) != 3 {
		t.Fatalf("config settings not applied: %v", m)
	}
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [low]\n")
	e.svc.OnConfigApplied(ctx)
	if _, ok := e.managed(t)["high"]; ok {
		t.Fatal("config change (a retire) must apply without asking")
	}
}
