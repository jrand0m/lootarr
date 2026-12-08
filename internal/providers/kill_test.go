// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Edge cases of the pure helpers and the service paths.

func TestPrefixBoundaries(t *testing.T) {
	if got := Prefix("a`z{0/9:"); got != "az09x" {
		t.Fatalf("%q", got)
	}
	if got := Prefix("Abc-9_z"); got != "abc9zx" {
		t.Fatalf("%q", got)
	}
	if got := Prefix("abcdefghijklmnopq"); got != "abcdefghijklmnopx" {
		t.Fatalf("%q", got)
	}
}

func TestCheckDescribeAtTheLimits(t *testing.T) {
	s := abi.Schema{Fields: []abi.Field{{Key: "a", Type: abi.TypeBool, Label: "A"}}}
	step := abi.OnboardingStep{Title: "S", Fields: []string{"a", "a", "a", "a"}}
	d := abi.Describe{Onboarding: &abi.Onboarding{Title: "T", Steps: []abi.OnboardingStep{step, step, step, step, step}}}
	if errs := CheckDescribe(d, s); len(errs) != 0 {
		t.Fatalf("five steps of four fields are allowed: %v", errs)
	}
}

func TestParseAtTheLimits(t *testing.T) {
	h := HostModel()
	h.Limits = abi.HostLimits{Formats: 3, Profiles: 1, ConditionsPerFormat: 2, ExplainLines: 1}
	d := goodDecl()
	d.Explain = []abi.Section{{Title: "x", Lines: []string{"one"}}}
	if _, errs := Parse(raw(t, d), h, mod); len(errs) != 0 {
		t.Fatalf("a declaration exactly at the limits is accepted: %v", errs)
	}
	b := raw(t, goodDecl())
	padded := append(b, []byte(strings.Repeat(" ", MaxResultBytes-len(b)))...)
	if _, errs := Parse(padded, HostModel(), mod); len(errs) != 0 {
		t.Fatalf("exactly 1 MiB is accepted: %v", errs)
	}
	bad := goodDecl()
	bad.Formats[1].Name = strings.Repeat("n", 81)
	if _, errs := Parse(raw(t, bad), HostModel(), mod); len(errs) != 1 {
		t.Fatalf("one problem is reported once: %v", errs)
	}
}

func TestParseUsesTheHostQualities(t *testing.T) {
	h := HostModel()
	h.Qualities = slices.DeleteFunc(slices.Clone(h.Qualities), func(q abi.HostQuality) bool { return q.ID == "bluray-1080p" })
	if _, errs := Parse(raw(t, goodDecl()), h, mod); !hasPath(errs, "profiles.0.groups.1.qualities.2") {
		t.Fatalf("a quality the host did not offer: %v", errs)
	}
	d := goodDecl()
	d.Profiles[0].Groups = append(d.Profiles[0].Groups, abi.GroupDecl{Name: "Empty"})
	d.Profiles[0].Cutoff = "Empty"
	if _, errs := Parse(raw(t, d), HostModel(), mod); !hasPath(errs, "profiles.0.cutoff") {
		t.Fatalf("a cutoff naming an empty group: %v", errs)
	}
}

func TestCandidatesOnlyForCreatesOfTheSameType(t *testing.T) {
	doc := &decide.FormatDoc{Key: "k", Name: "Same", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"dts"}}}}
	owner := []profiles.ObjectInfo{{Type: profiles.TypeFormat, Key: "o", Name: "Same", Origin: "database", Doc: []byte(`{}`)}}
	op := profiles.ProviderOp{Type: profiles.TypeFormat, Action: profiles.ActUpsert, Key: "k", LocalKey: "l", Format: doc}
	cases := map[string]Plan{
		"update":     {Entries: []Entry{{Type: profiles.TypeFormat, Key: "k", Action: ActUpdate}}, ops: []profiles.ProviderOp{op}},
		"other type": {Entries: []Entry{{Type: profiles.TypeProfile, Key: "k", Action: ActCreate}}, ops: []profiles.ProviderOp{op}},
		"other key":  {Entries: []Entry{{Type: profiles.TypeFormat, Key: "x", Action: ActCreate}}, ops: []profiles.ProviderOp{op}},
		"retire op":  {Entries: []Entry{{Type: profiles.TypeFormat, Key: "k", Action: ActCreate}}, ops: []profiles.ProviderOp{{Type: profiles.TypeFormat, Action: profiles.ActRetire, Key: "k", Format: doc}}},
	}
	for name, p := range cases {
		if c := Candidates(owner, p, ""); len(c) != 0 {
			t.Errorf("%s: %+v", name, c)
		}
	}
	created := Plan{Entries: []Entry{{Type: profiles.TypeFormat, Key: "k", Action: ActCreate}}, ops: []profiles.ProviderOp{op}}
	others := []profiles.ObjectInfo{
		{Type: profiles.TypeProfile, Key: "p", Name: "Same", Origin: "database"},
		{Type: profiles.TypeFormat, Key: "c", Name: "Same", Origin: "config"},
		{Type: profiles.TypeFormat, Key: "d", Name: "Alpha 1", Origin: "database", Doc: []byte(`{}`)},
	}
	if c := Candidates(others, created, ""); len(c) != 0 {
		t.Fatalf("other types, config objects and other names are no candidates: %+v", c)
	}
	if c := Candidates(owner, created, ""); len(c) != 1 || c[0].Match != MatchName {
		t.Fatalf("%+v", c)
	}
	if normName("Medium 3-GB") != "medium3gb" {
		t.Error("normName keeps letters and digits")
	}
}

func TestDiffOtherModulesAndClaims(t *testing.T) {
	v := mustParse(t, goodDecl())
	key := StoredKey(mod, "g1medium")
	other := []profiles.ObjectInfo{{Type: profiles.TypeProfile, Key: key, Name: "x", Origin: "plugin", Module: "another", Doc: []byte(`{}`)}}
	if a := actions(Diff(other, v, State{}))["g1medium"]; a != ActDetached {
		t.Fatalf("another module's object at the key: %s", a)
	}
	named := []profiles.ObjectInfo{{Type: profiles.TypeProfile, Key: "z", Name: "Medium · My devices", Origin: "plugin", Module: "another"}}
	for _, e := range Diff(named, v, State{ShortName: "DP"}).Entries {
		if e.LocalKey == "g1medium" && e.Name != "Medium · My devices (DP)" {
			t.Fatalf("another module's name counts as taken: %q", e.Name)
		}
	}
	owner := []profiles.ObjectInfo{{Type: profiles.TypeProfile, Key: key, Name: "x", Origin: "database", Doc: []byte(`{}`)}}
	for _, op := range Diff(nil, v, State{}).Ops() {
		if op.Take {
			t.Fatalf("a create takes nothing: %+v", op)
		}
	}
	for _, op := range Diff(owner, v, State{Adopted: map[string]string{"g1medium": key}}).Ops() {
		if op.Key == key && !op.Take {
			t.Fatal("a claimed owner object is taken")
		}
	}
}

func TestErrorTexts(t *testing.T) {
	if (GenerateError{Msg: "m"}).Error() != "m" {
		t.Error("no paths")
	}
	if got := (GenerateError{Msg: "m", Paths: []PathError{{Path: "a", Msg: "b"}}}).Error(); got != "m: [a: b]" {
		t.Errorf("%q", got)
	}
	three := []PathError{{Path: "a"}, {Path: "b"}, {Path: "c"}}
	if strings.Contains(Summarise(three), "more") || !strings.Contains(Summarise(append(three, PathError{Path: "d"})), "and 1 more") {
		t.Error("summarise")
	}
	s := New(Deps{})
	if s.d.Now == nil || s.d.Log == nil || s.d.Host == nil {
		t.Error("defaults")
	}
}

func TestServiceEdgePaths(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.mods.p.badDescribe = true
	pv, err := e.svc.Preview(ctx, fakeID, map[string]any{"sizes": []any{"medium"}})
	if err != nil || pv.DataVersion != "" {
		t.Fatalf("an invalid describe gives no data version: %q %v", pv.DataVersion, err)
	}
	if _, err := e.svc.Describe(ctx, fakeID); err == nil {
		t.Fatal("an invalid describe is refused")
	}
	e.mods.p.badDescribe = false
	_, err = e.svc.Preview(ctx, fakeID, map[string]any{"mode": "unknownfield"})
	var ge GenerateError
	if !errors.As(err, &ge) {
		t.Fatalf("a config error naming no setting stays a provider error: %v", err)
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if d.AppliedAt != nil {
		t.Fatal("nothing applied yet")
	}
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	if d, _ = e.svc.Detail(ctx, fakeID); d.AppliedAt == nil {
		t.Fatal("applied time missing")
	}
	// owner objects and other modules' are not counted as the provider's
	if _, err := e.prof.CreateFormat(ctx, decide.FormatDoc{Key: "mine", Name: "Mine", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"aac"}}}}); err != nil {
		t.Fatal(err)
	}
	other := []profiles.ProviderOp{{Type: profiles.TypeFormat, Action: profiles.ActUpsert, Key: "oxf", LocalKey: "f",
		Format: &decide.FormatDoc{Name: "O", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"aac"}}}}}}
	if _, err := e.prof.ApplyProvider(ctx, "other", "1", other); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.svc.List(ctx); v[0].Formats != 1 || v[0].Profiles != 1 {
		t.Fatalf("%+v", v[0])
	}
}

func TestFreshInstallHoldsNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModInstalled); err != nil {
		t.Fatal(err)
	}
	e.svc.Start(ctx)
	if v, _ := e.svc.List(ctx); v[0].Waiting != 0 || e.mods.p.calls != 0 {
		t.Fatalf("an unconfigured provider ran: %+v (%d calls)", v[0], e.mods.p.calls)
	}
}

func TestOnConfigAppliedLeavesUIProvidersAlone(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, map[string]any{"sizes": []any{"medium"}})
	e.mods.p.extra = "flac"
	calls := e.mods.p.calls
	e.svc.OnConfigApplied(ctx)
	if e.mods.p.calls != calls || pendingCount(t, e) != 0 {
		t.Fatal("a config apply regenerated a provider the config file does not set")
	}
}

func TestStartSkipsInactiveAndAppliesConfigChanges(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [low]\n")
	e.svc.OnConfigApplied(ctx)
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [low, high]\n")
	e.svc.Start(ctx)
	if _, ok := e.managed(t)["high"]; !ok {
		t.Fatal("start applies config-managed settings")
	}
	e.mods.mods[0].Active = false
	calls := e.mods.p.calls
	e.mods.mods[0].Version = "9.9.9"
	e.svc.Start(ctx)
	if v, _ := e.svc.List(ctx); e.mods.p.calls != calls || v[0].State == StateError {
		t.Fatalf("an inactive module is left alone at start: %+v", v[0])
	}
}

func TestAutoHoldsOnlyRetires(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	settings := map[string]any{"sizes": []any{"medium", "high"}}
	pv, _ := e.svc.Preview(ctx, fakeID, settings)
	if _, err := e.svc.Save(ctx, fakeID, SaveRequest{Settings: settings, ApplyUpdates: "auto", PlanID: pv.PlanID}); err != nil {
		t.Fatal(err)
	}
	row, _, _ := e.st.Providers().Get(ctx, fakeID)
	row.Settings = []byte(`{"sizes":["medium"]}`)
	_ = e.st.Providers().Save(ctx, row, e.svc.d.Now())
	e.mods.p.extra = "renamed"
	if err := e.svc.OnModuleChanged(ctx, fakeID, ModUpdated); err != nil {
		t.Fatal(err)
	}
	m := e.managed(t)
	if m["medium"].Name != "medium · My devices 2" {
		t.Fatalf("auto applies updates: %q", m["medium"].Name)
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	if d.Pending == nil || d.Pending.Count(ActRetire) != 1 || d.Pending.Count(ActUpdate) != 0 {
		t.Fatalf("held %+v", d.Pending)
	}
}

func TestUninstallTwiceKeepsEveryOrphan(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.svc.OnUninstall(ctx, fakeID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := e.st.Providers().Get(ctx, fakeID); ok {
		t.Fatal("uninstalling an unused provider writes no state")
	}
	if _, err := e.prof.CreateFormat(ctx, decide.FormatDoc{Key: "mine", Name: "Mine", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"aac"}}}}); err != nil {
		t.Fatal(err)
	}
	otherOp := []profiles.ProviderOp{{Type: profiles.TypeFormat, Action: profiles.ActUpsert, Key: "oxf", LocalKey: "f",
		Format: &decide.FormatDoc{Name: "O", Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"aac"}}}}}}
	if _, err := e.prof.ApplyProvider(ctx, "other", "1", otherOp); err != nil {
		t.Fatal(err)
	}
	e.mods.mods[0].Version = "1.2.0"
	e.save(t, map[string]any{"sizes": []any{"medium", "high"}})
	e.mods.mods[0].Version = "1.2.1" // installed now, not yet applied
	n := e.bus.count()
	if err := e.svc.OnUninstall(ctx, fakeID); err != nil {
		t.Fatal(err)
	}
	if ev := e.bus.events[n]; ev.Actor != "plugin:fakeprov@1.2.1" {
		t.Fatalf("actor %s", ev.Actor)
	}
	row, _, _ := e.st.Providers().Get(ctx, fakeID)
	if len(row.Orphaned) != 3 {
		t.Fatalf("only the module's objects are orphaned: %v", row.Orphaned)
	}
	if _, err := e.svc.Reattach(ctx, fakeID, []string{"medium"}); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(ctx, fakeID)
	e.mods.mods[0].Version = "1.3.0"
	if _, err := e.svc.Apply(ctx, fakeID, d.Pending.ID); err != nil {
		t.Fatal(err)
	}
	e.mods.mods[0].Version = "" // no version: History names the version last applied
	n = e.bus.count()
	if err := e.svc.OnUninstall(ctx, fakeID); err != nil {
		t.Fatal(err)
	}
	if ev := e.bus.events[n]; ev.Actor != "plugin:fakeprov@1.3.0" {
		t.Fatalf("actor %s", ev.Actor)
	}
	if row, _, _ = e.st.Providers().Get(ctx, fakeID); len(row.Orphaned) != 3 {
		t.Fatalf("earlier orphans kept: %v", row.Orphaned)
	}
	// nothing left to release: the state is still cleared
	row.AppliedHash = "stale"
	_ = e.st.Providers().Save(ctx, row, e.svc.d.Now())
	if err := e.svc.OnUninstall(ctx, fakeID); err != nil {
		t.Fatal(err)
	}
	if row, _, _ = e.st.Providers().Get(ctx, fakeID); row.AppliedHash != "" {
		t.Fatal("an uninstall with only orphans still clears what was applied")
	}
}

func TestReplaceNeedsAMover(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	imported(t, e)
	e.cfg = fakeConfig(t, "profileProviders:\n  fakeprov:\n    type: fakeprov\n    sizes: [medium]\n")
	pv, _ := e.svc.Preview(ctx, fakeID, nil)
	_, err := e.svc.Adopt(ctx, fakeID, AdoptRequest{PlanID: pv.PlanID, Choices: []AdoptChoice{{DeclaredKey: "medium", TargetKey: "mediumps5", Action: ChoiceReplace}}})
	if err == nil {
		t.Fatal("replace without a mover")
	}
}

func TestOfferEdgeRules(t *testing.T) {
	ob := &abi.Onboarding{Title: "x"}
	if v := Offer([]InstalledOffer{{ID: "a", Onboarding: ob}}, nil, false, false); !v.ShowOnEmpty {
		t.Error("one installed provider")
	}
	if v := Offer(nil, []CatalogueOffer{{ID: "b"}}, true, false); !v.ShowOnEmpty {
		t.Error("one catalogue provider")
	}
	ctx := context.Background()
	e := newEnv(t)
	e.svc.d.Catalogue = func(context.Context) []CatalogueOffer { return []CatalogueOffer{{ID: "x"}} }
	if v := e.svc.Offer(ctx); len(v.Catalogue) != 0 || !v.Show {
		t.Fatalf("no install policy, no prefs: %+v", v)
	}
	e.svc.d.Prefs = &memPrefs{m: map[string]string{offeredKey: "false"}}
	if !e.svc.Offer(ctx).Show {
		t.Fatal("only \"true\" marks the offer shown")
	}
}

func TestHTTPBodies(t *testing.T) {
	e := newEnv(t)
	do := serve(t, e)
	if code, _ := do("POST", "/api/v1/profile-providers/fakeprov/preview", ""); code != 200 {
		t.Fatalf("an empty preview body uses the saved settings: %d", code)
	}
	if code, _ := do("POST", "/api/v1/profile-providers/fakeprov/reattach", "nope"); code != 400 {
		t.Fatalf("bad reattach body: %d", code)
	}
}
