// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
)

// imported sets up objects an owner imported from another tool.
func imported(t *testing.T, e *env) {
	t.Helper()
	ctx := context.Background()
	cond := []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"truehd", "dts"}}}
	if _, err := e.prof.CreateFormat(ctx, decide.FormatDoc{Key: "audiops5", Name: "Audio - PS5 Incompatible (DTS/TrueHD)", Conditions: cond}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.prof.CreateProfile(ctx, decide.ProfileDoc{Key: "mediumps5", Name: "Medium ~3GB/h - PS5", Kinds: []domain.MediaKind{domain.KindMovie, domain.KindTV},
		Groups: []decide.GroupDoc{{Name: "1080p", Qualities: []decide.QualityID{"webdl-1080p"}}}, Cutoff: "webdl-1080p", Upgrades: true,
		Formats: []decide.ScoreDoc{{Format: "audiops5", Reject: true}}}); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptionKeepChangesNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	imported(t, e)
	before := snapshot(t, e, "audiops5", "mediumps5")
	pv, _ := e.svc.Preview(ctx, fakeID, map[string]any{"sizes": []any{"medium"}})
	matches := map[string]string{}
	for _, c := range pv.Plan.Adoption {
		matches[c.TargetKey] = c.Match
	}
	if matches["audiops5"] != MatchContent || matches["mediumps5"] != MatchContent {
		t.Fatalf("candidates %+v", pv.Plan.Adoption)
	}
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	pv, _ = e.svc.Preview(ctx, fakeID, nil)
	if _, err := e.svc.Adopt(ctx, fakeID, AdoptRequest{PlanID: pv.PlanID, Choices: []AdoptChoice{{DeclaredKey: "nosound", TargetKey: "audiops5", Action: ChoiceKeep}}}); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, e, "audiops5", "mediumps5"); after["audiops5"] != before["audiops5"] || after["mediumps5"] != before["mediumps5"] {
		t.Fatal("keep changed an imported object")
	}
}

func TestSaveWithAdoptionChoices(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	imported(t, e)
	settings := map[string]any{"sizes": []any{"medium"}}
	pv, _ := e.svc.Preview(ctx, fakeID, settings)
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, PlanID: pv.PlanID,
		Choices: []AdoptChoice{{DeclaredKey: "nosound", TargetKey: "audiops5", Action: ChoiceAdopt}}}); err != nil {
		t.Fatal(err)
	}
	if f, _ := e.prof.Format("audiops5"); f.Origin != "plugin" {
		t.Fatalf("not adopted %+v", f)
	}
	if m := e.managed(t); len(m) != 2 {
		t.Fatalf("managed %v", m)
	}
}

func TestAdoptWithSavedSettings(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	imported(t, e)
	var moved [][2]string
	e.svc.d.Reassign = func(_ context.Context, from, to string) (int, error) {
		moved = append(moved, [2]string{from, to})
		return 30, nil
	}
	// settings saved through the config file: nothing applied until adoption
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [medium]\n")
	pv, err := e.svc.Preview(ctx, fakeID, nil)
	if err != nil || len(pv.Plan.Adoption) != 2 {
		t.Fatalf("%+v %v", pv.Plan.Adoption, err)
	}
	res, err := e.svc.Adopt(ctx, fakeID, AdoptRequest{PlanID: pv.PlanID, Choices: []AdoptChoice{
		{DeclaredKey: "nosound", TargetKey: "audiops5", Action: ChoiceAdopt},
		{DeclaredKey: "medium", TargetKey: "mediumps5", Action: ChoiceReplace},
	}})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := e.prof.Format("audiops5")
	if f.Origin != "plugin" || f.Plugin.LocalKey != "nosound" || f.Name != "Won't play on My devices: sound" {
		t.Fatalf("adopted format %+v", f)
	}
	if _, err := e.prof.Format(StoredKey(fakeID, "nosound")); err == nil {
		t.Fatal("a second format was created for an adopted one")
	}
	p, _ := e.prof.Profile(ctx, StoredKey(fakeID, "medium"), "")
	if len(p.Formats) != 1 || p.Formats[0].Format != "audiops5" {
		t.Fatalf("generated profile scores %+v", p.Formats)
	}
	old, _ := e.prof.Profile(ctx, "mediumps5", "")
	if old.Origin != "database" || old.Name != "Medium ~3GB/h - PS5" {
		t.Fatalf("replace touched the old profile %+v", old)
	}
	if len(moved) != 1 || moved[0] != [2]string{"mediumps5", StoredKey(fakeID, "medium")} || res.Moved["mediumps5"] != 30 {
		t.Fatalf("moved %v %+v", moved, res.Moved)
	}
	// stale plan and bogus choices are refused
	var pc PlanChangedError
	if _, err := e.svc.Adopt(ctx, fakeID, AdoptRequest{PlanID: "stale"}); !errors.As(err, &pc) {
		t.Fatalf("stale: %v", err)
	}
	pv, _ = e.svc.Preview(ctx, fakeID, nil)
	var se SettingsError
	if _, err := e.svc.Adopt(ctx, fakeID, AdoptRequest{PlanID: pv.PlanID, Choices: []AdoptChoice{{DeclaredKey: "x", TargetKey: "y", Action: ChoiceAdopt}}}); !errors.As(err, &se) {
		t.Fatalf("bogus: %v", err)
	}
}

func TestSortChoicesRefusesReplaceForFormats(t *testing.T) {
	cands := []Candidate{{DeclaredKey: "f", TargetKey: "x", Type: "format"}}
	if _, err := sortChoices(cands, []AdoptChoice{{DeclaredKey: "f", TargetKey: "x", Action: ChoiceReplace}}); err == nil {
		t.Fatal("replace of a format accepted")
	}
	sc, err := sortChoices(cands, []AdoptChoice{{DeclaredKey: "f", TargetKey: "x"}, {DeclaredKey: "f", TargetKey: "x", Action: ChoiceAdopt}})
	if err != nil || len(sc.adopt) != 1 || sc.targets["f"] != "x" {
		t.Fatalf("%+v %v", sc, err)
	}
}
