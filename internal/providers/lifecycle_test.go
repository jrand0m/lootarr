// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/profiles"
)

func TestDetachThenReattach(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium"}}
	e.save(t, settings)
	key := StoredKey(fakeID, "nosound")
	po, err := e.svc.Detach(ctx, profiles.TypeFormat, key)
	if err != nil || po.LocalKey != "nosound" {
		t.Fatalf("%+v %v", po, err)
	}
	// the owner edits it; later generations leave it alone
	doc := decide.FormatDoc{Name: "Mine now", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"dts"}}}}
	if _, err := e.prof.UpdateFormat(ctx, key, doc); err != nil {
		t.Fatal(err)
	}
	e.mods.p.extra = "flac"
	pv, err := e.svc.Preview(ctx, fakeID, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range pv.Plan.Entries {
		if en.LocalKey == "nosound" && en.Action != ActDetached {
			t.Fatalf("detached format planned as %s", en.Action)
		}
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if !slices.Contains(d.Detached, "nosound") {
		t.Fatalf("detached list %v", d.Detached)
	}
	// re-attach shows a plan first, then applies it
	rp, err := e.svc.Reattach(ctx, fakeID, []string{"nosound"})
	if err != nil || rp.Plan.Count(ActUpdate) != 1 {
		t.Fatalf("reattach %+v %v", rp.Plan.Entries, err)
	}
	if f, _ := e.prof.Format(key); f.Name != "Mine now" {
		t.Fatal("re-attach wrote before the owner applied")
	}
	if _, err := e.svc.Apply(ctx, fakeID, rp.PlanID); err != nil {
		t.Fatal(err)
	}
	if f, _ := e.prof.Format(key); f.Origin != "plugin" || f.Name != "Won't play on My devices: sound" {
		t.Fatalf("after re-attach %+v", f)
	}
	if _, err := e.svc.Detach(ctx, profiles.TypeFormat, "ghost"); !errors.Is(err, profiles.ErrNotManaged) {
		t.Fatalf("detach of an unmanaged key: %v", err)
	}
}

func TestUninstallKeepsObjectsAndReinstallOffersReattach(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, map[string]any{"sizes": []any{"medium", "high"}})
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUninstalled); err != nil {
		t.Fatal(err)
	}
	objs, _ := e.prof.Objects(ctx)
	if len(objs) != 3 {
		t.Fatalf("objects lost: %d", len(objs))
	}
	for _, o := range objs {
		if o.Origin != "database" {
			t.Fatalf("%s still %s", o.Key, o.Origin)
		}
	}
	row, _, _ := e.st.Providers().Get(ctx, fakeID)
	if len(row.Orphaned) != 3 || string(row.Settings) == "{}" {
		t.Fatalf("orphans/settings %+v", row)
	}
	// reinstall: nothing is overwritten; the detail offers re-attach
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModInstalled); err != nil {
		t.Fatal(err)
	}
	pv, _ := e.svc.Preview(ctx, fakeID, nil)
	if pv.Plan.Count(ActDetached) != 3 || !pv.Plan.Empty() {
		t.Fatalf("reinstall plan %+v", pv.Plan.Entries)
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if len(d.Reattachable) != 3 {
		t.Fatalf("reattachable %v", d.Reattachable)
	}
	rp, err := e.svc.Reattach(ctx, fakeID, d.Reattachable)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Apply(ctx, fakeID, rp.PlanID); err != nil {
		t.Fatal(err)
	}
	if m := e.managed(t); len(m) != 3 {
		t.Fatalf("re-attached %d", len(m))
	}
	// uninstalling a provider that maintains nothing is a no-op
	if err := e.svc.OnUninstall(ctx, "nothing"); err != nil {
		t.Fatal(err)
	}
}

func TestDetachRoutes(t *testing.T) {
	e := newEnv(t)
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	do := serve(t, e)
	if code, body := do("POST", "/api/v1/qualityprofiles/"+StoredKey(fakeID, "medium")+"/detach", ""); code != 200 || body["localKey"] != "medium" {
		t.Fatalf("%d %v", code, body)
	}
	if code, _ := do("POST", "/api/v1/customformats/ghost/detach", ""); code != 409 {
		t.Fatalf("%d", code)
	}
	if code, body := do("POST", "/api/v1/profile-providers/fakeprov/reattach", `{"keys":["medium"]}`); code != 200 || body["planId"] == nil || body["planId"] == "" {
		t.Fatalf("reattach %d %v", code, body)
	}
}
