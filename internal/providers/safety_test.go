// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/profiles"
)

// snapshot captures the objects the provider must never touch.
func snapshot(t *testing.T, e *env, keys ...string) map[string]string {
	t.Helper()
	objs, err := e.prof.Objects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, o := range objs {
		for _, k := range keys {
			if o.Key == k {
				b, _ := json.Marshal(o)
				out[k] = string(b)
			}
		}
	}
	return out
}

func TestTwoGenerationsWriteNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium", "high"}}
	e.save(t, settings)
	n := e.bus.count()
	for range 2 {
		e.save(t, settings)
		if err := e.svc.OnModuleChanged(ctx, fakeID, ModUpdated); err != nil {
			t.Fatal(err)
		}
	}
	e.svc.Start(ctx)
	if e.bus.count() != n {
		t.Fatalf("%d History entries for unchanged input", e.bus.count()-n)
	}
}

func TestOwnerDetachedAndConfigObjectsAreNeverWritten(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg = fakeConfig(t, "customFormats:\n  cfgformat:\n    name: \"Won't play on My devices: sound\"\n    conditions:\n      - kind: audio\n        values: [dts]\n")
	e.prof.OnConfig()
	cond := []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"dts", "truehd"}}}
	if _, err := e.prof.CreateFormat(ctx, decide.FormatDoc{Key: "ownerfmt", Name: "Audio - PS5 Incompatible (DTS/TrueHD)", Conditions: cond}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.prof.CreateProfile(ctx, decide.ProfileDoc{Key: "ownerprof", Name: "medium · My devices", Kinds: []domain.MediaKind{domain.KindMovie},
		Groups: []decide.GroupDoc{{Qualities: []decide.QualityID{"webdl-1080p"}}}, Cutoff: "webdl-1080p",
		Formats: []decide.ScoreDoc{{Format: "ownerfmt", Reject: true}}}); err != nil {
		t.Fatal(err)
	}
	first, err := e.svc.Preview(ctx, fakeID, map[string]any{"sizes": []any{"medium", "high", "low"}})
	if err != nil {
		t.Fatal(err)
	}
	matches := map[string]string{}
	for _, c := range first.Plan.Adoption {
		matches[c.TargetKey] = c.Match
	}
	if matches["ownerfmt"] != MatchContent || matches["ownerprof"] != MatchName {
		t.Errorf("adoption candidates %+v", first.Plan.Adoption)
	}
	e.save(t, map[string]any{"sizes": []any{"medium", "high", "low"}})
	if _, err := e.svc.Detach(ctx, profiles.TypeProfile, StoredKey(fakeID, "low")); err != nil {
		t.Fatal(err)
	}
	guarded := []string{"ownerfmt", "ownerprof", "cfgformat", StoredKey(fakeID, "low")}
	before := snapshot(t, e, guarded...)
	// update (new module data), retire (fewer sizes), and an adoption list
	e.mods.p.extra = "flac"
	pv, _ := e.svc.Preview(ctx, fakeID, map[string]any{"sizes": []any{"medium", "low"}})
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: map[string]any{"sizes": []any{"medium", "low"}}, PlanID: pv.PlanID}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUpdated); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUninstalled); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, e, guarded...)
	for _, k := range guarded {
		if before[k] != after[k] {
			t.Errorf("%s changed:\n before %s\n after  %s", k, before[k], after[k])
		}
	}
	// the generated format whose name an owner object uses got the short name
	f, err := e.prof.Format(StoredKey(fakeID, "nosound"))
	if err != nil || f.Name == "Won't play on My devices: sound" {
		t.Fatalf("name collision not resolved: %+v %v", f, err)
	}
}
