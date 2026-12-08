// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func provFormat(key, name string) *decide.FormatDoc {
	return &decide.FormatDoc{Key: key, Name: name, Conditions: []decide.ConditionDoc{{Kind: decide.CondAudio, Values: []string{"dts"}}}}
}

func provProfile(key, name string, formats ...string) *decide.ProfileDoc {
	p := ps5Profile("")
	p.Key, p.Name, p.Formats = key, name, nil
	for _, f := range formats {
		p.Formats = append(p.Formats, decide.ScoreDoc{Format: f, Reject: true})
	}
	return &p
}

func upsertOps() []ProviderOp {
	return []ProviderOp{
		{Type: TypeProfile, Action: ActUpsert, Key: "pxmedium", LocalKey: "medium", Hash: "hp", Profile: provProfile("", "Medium · Mine", "pxnosound")},
		{Type: TypeFormat, Action: ActUpsert, Key: "pxnosound", LocalKey: "nosound", Hash: "hf", Format: provFormat("", "Won't play: sound")},
	}
}

func TestApplyProviderCreatesUpdatesAndLocks(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, bus := newService(t, repo, nil)
	s.d.ModuleName = func(id string) string { return "Direct-play profiles" }
	res, err := s.ApplyProvider(ctx, "dp", "1.0.0", upsertOps())
	if err != nil || !slices.Equal(res.Created, []string{"pxnosound", "pxmedium"}) || repo.batches != 1 {
		t.Fatalf("apply %+v %v (batches %d)", res, err, repo.batches)
	}
	if o := repo.rows[store.TableFormats]["pxnosound"].Origin; o != (store.QualityOrigin{Module: "dp", LocalKey: "nosound", Hash: "hf"}) {
		t.Fatalf("origin %+v", o)
	}
	if len(bus.events) != 2 || bus.events[0].Actor != "plugin:dp@1.0.0" {
		t.Fatalf("history %+v", bus.events)
	}
	row, _ := s.Profile(ctx, "pxmedium", "")
	if row.Origin != "plugin" || row.Plugin == nil || row.Plugin.Name != "Direct-play profiles" || row.Plugin.LocalKey != "medium" {
		t.Fatalf("row %+v", row)
	}
	f, _ := s.Format("pxnosound")
	if f.Origin != "plugin" || f.Plugin.Module != "dp" {
		t.Fatalf("format row %+v", f)
	}
	// the owner cannot edit or delete managed objects
	var man ManagedError
	if _, err := s.UpdateProfile(ctx, "pxmedium", *provProfile("", "Mine")); !errors.As(err, &man) || man.Name != "Direct-play profiles" {
		t.Fatalf("update: %v", err)
	}
	if err := s.DeleteProfile(ctx, "pxmedium"); !errors.As(err, &man) {
		t.Fatalf("delete profile: %v", err)
	}
	if _, err := s.UpdateFormat(ctx, "pxnosound", *provFormat("", "x")); !errors.As(err, &man) {
		t.Fatalf("update format: %v", err)
	}
	if err := s.DeleteFormat(ctx, "pxnosound"); !errors.As(err, &man) {
		t.Fatalf("delete format: %v", err)
	}
	// second apply with a change updates
	ops := upsertOps()
	ops[0].Profile.Name, ops[0].Hash = "Medium · Mine 2", "hp2"
	res, err = s.ApplyProvider(ctx, "dp", "1.1.0", ops)
	if err != nil || len(res.Updated) != 2 || len(res.Created) != 0 {
		t.Fatalf("update %+v %v", res, err)
	}
	managed, _ := s.Managed(ctx, "dp")
	if len(managed) != 2 || managed[1].Hash != "hp2" || managed[0].UsedBy != 1 {
		t.Fatalf("managed %+v", managed)
	}
	// managed objects survive a reload
	s2, _ := newService(t, repo, nil)
	if row, _ := s2.Profile(ctx, "pxmedium", ""); row.Origin != "plugin" {
		t.Fatal("origin lost on reload")
	}
}

func TestApplyProviderRetire(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, _ := newService(t, repo, nil)
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatal(err)
	}
	high := []ProviderOp{{Type: TypeProfile, Action: ActUpsert, Key: "pxhigh", LocalKey: "high", Profile: provProfile("", "High · Mine")}}
	if _, err := s.ApplyProvider(ctx, "dp", "1", high); err != nil {
		t.Fatal(err)
	}
	repo.use["pxmedium"] = 12
	retire := []ProviderOp{{Type: TypeProfile, Action: ActRetire, Key: "pxmedium"}, {Type: TypeProfile, Action: ActRetire, Key: "pxhigh"},
		{Type: TypeFormat, Action: ActRetire, Key: "pxnosound"}}
	res, err := s.ApplyProvider(ctx, "dp", "2", retire)
	if err != nil {
		t.Fatal(err)
	}
	// medium is in use: kept, owner-owned; high deleted; the format is scored by the kept profile: kept too
	if !slices.Equal(res.Released, []string{"pxmedium", "pxnosound"}) || !slices.Equal(res.Deleted, []string{"pxhigh"}) {
		t.Fatalf("%+v", res)
	}
	if row, _ := s.Profile(ctx, "pxmedium", ""); row.Origin != "database" {
		t.Fatalf("kept profile origin %s", row.Origin)
	}
	if _, ok := repo.rows[store.TableProfiles]["pxhigh"]; ok {
		t.Fatal("unused profile not deleted")
	}
	if repo.rows[store.TableFormats]["pxnosound"].Origin.Managed() {
		t.Fatal("format in use kept its origin")
	}
	// retiring keys the module does not maintain does nothing
	res, err = s.ApplyProvider(ctx, "dp", "2", retire)
	if err != nil || !res.Empty() {
		t.Fatalf("second retire %+v %v", res, err)
	}
}

func TestApplyProviderRefusals(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	cfg := loadedConfig(t, "customFormats:\n  pxcfg:\n    name: Config\n    conditions:\n      - kind: audio\n        values: [dts]\n")
	s, _ := newService(t, repo, cfg)
	if _, err := s.CreateFormat(ctx, decide.FormatDoc{Key: "mine", Name: "Mine", Conditions: provFormat("", "").Conditions}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyProvider(ctx, "other", "1", []ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "oxf", Format: provFormat("", "O")}}); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		ops  []ProviderOp
		want error
	}{
		"config key":  {[]ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "pxcfg", Format: provFormat("", "X")}}, ErrManaged},
		"owner key":   {[]ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "mine", Format: provFormat("", "X")}}, ErrTaken},
		"other's key": {[]ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "oxf", Format: provFormat("", "X")}}, ManagedError{}},
	}
	for name, c := range cases {
		before := repo.batches
		_, err := s.ApplyProvider(ctx, "dp", "1", c.ops)
		var man ManagedError
		if _, isMan := c.want.(ManagedError); isMan && !errors.As(err, &man) || !isMan && !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if repo.batches != before {
			t.Errorf("%s: wrote something", name)
		}
	}
	// a plan whose profile names a missing format does not compile: nothing written
	bad := []ProviderOp{{Type: TypeProfile, Action: ActUpsert, Key: "pxp", Profile: provProfile("", "P", "pxghost")}}
	var ae ApplyError
	if _, err := s.ApplyProvider(ctx, "dp", "1", bad); !errors.As(err, &ae) || !strings.Contains(err.Error(), "pxghost") {
		t.Fatalf("invalid plan: %v", err)
	}
	// Take claims an owner object (adoption)
	take := []ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "mine", LocalKey: "nosound", Take: true, Format: provFormat("", "Adopted")}}
	if res, err := s.ApplyProvider(ctx, "dp", "1", take); err != nil || !slices.Equal(res.Updated, []string{"mine"}) {
		t.Fatalf("take %+v %v", res, err)
	}
	repo.batchErr = errors.New("disk full")
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err == nil {
		t.Fatal("store error swallowed")
	}
	if _, err := s.Format("pxnosound"); !errors.Is(err, ErrNotFound) {
		t.Fatal("memory changed although the store refused")
	}
}

func TestDetachAndRelease(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, bus := newService(t, repo, nil)
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatal(err)
	}
	po, err := s.Detach(ctx, TypeFormat, "pxnosound")
	if err != nil || po.Module != "dp" || po.LocalKey != "nosound" {
		t.Fatalf("detach %+v %v", po, err)
	}
	if f, _ := s.Format("pxnosound"); f.Origin != "database" || bus.events[len(bus.events)-1].Data.(domain.QualityChange).Action != "detached" {
		t.Fatalf("after detach %+v", f)
	}
	if _, err := s.Detach(ctx, TypeFormat, "pxnosound"); !errors.Is(err, ErrNotManaged) {
		t.Fatalf("detach twice: %v", err)
	}
	// the owner may edit it now
	if _, err := s.UpdateFormat(ctx, "pxnosound", *provFormat("", "Mine now")); err != nil {
		t.Fatal(err)
	}
	res, err := s.ApplyProvider(ctx, "dp", "1", []ProviderOp{{Type: TypeProfile, Action: ActRelease, Key: "pxmedium"}})
	if err != nil || !slices.Equal(res.Released, []string{"pxmedium"}) {
		t.Fatalf("release %+v %v", res, err)
	}
	objs, _ := s.Objects(ctx)
	for _, o := range objs {
		if o.Origin != "database" {
			t.Errorf("%s still %s", o.Key, o.Origin)
		}
	}
}

func TestManagedHTTPRefusal(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, newRepo(), nil)
	s.d.ModuleName = func(string) string { return "Direct-play profiles" }
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Mount(mounter{mux})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/qualityprofiles/pxmedium", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusConflict || body["origin"] != "plugin" || body["module"] != "dp" || body["name"] != "Direct-play profiles" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestWriteErrStatuses(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{{ErrNotFound, 404}, {ErrExists, 409}, {ErrManaged, 409}, {ErrDefaultLocked, 403}, {ErrBuiltin, 409},
		{InUseError{Items: 2}, 409}, {InvalidError{Errs: []decide.DocError{{Path: "name", Msg: "x"}}}, 422}, {errors.New("boom"), 500}} {
		w := httptest.NewRecorder()
		writeErr(w, c.err)
		if w.Code != c.want {
			t.Errorf("%v: %d, want %d", c.err, w.Code, c.want)
		}
	}
}

func TestApplyResultEmpty(t *testing.T) {
	for _, r := range []ApplyResult{{Created: []string{"a"}, Updated: []string{"b"}}, {Updated: []string{"a"}, Deleted: []string{"b"}},
		{Deleted: []string{"a"}, Released: []string{"b"}}, {Released: []string{"a"}}} {
		if r.Empty() {
			t.Errorf("%+v is not empty", r)
		}
	}
	if !(ApplyResult{}).Empty() {
		t.Error("zero result is empty")
	}
}

func TestManagedListsOnlyTheModule(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, newRepo(), nil)
	if _, err := s.CreateFormat(ctx, decide.FormatDoc{Key: "mine", Name: "Mine", Conditions: provFormat("", "").Conditions}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyProvider(ctx, "other", "1", []ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "oxf", Format: provFormat("", "O")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatal(err)
	}
	m, _ := s.Managed(ctx, "dp")
	if len(m) != 2 {
		t.Fatalf("%+v", m)
	}
}

func TestRetireDetailsAndUntouchedKeys(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, bus := newService(t, repo, nil)
	ops := append(upsertOps(), ProviderOp{Type: TypeFormat, Action: ActUpsert, Key: "pxspare", LocalKey: "spare", Format: provFormat("", "Spare")})
	if _, err := s.ApplyProvider(ctx, "dp", "1", ops); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyProvider(ctx, "other", "1", []ProviderOp{{Type: TypeFormat, Action: ActUpsert, Key: "oxf", Format: provFormat("", "O")}}); err != nil {
		t.Fatal(err)
	}
	n := len(bus.events)
	res, err := s.ApplyProvider(ctx, "dp", "2", []ProviderOp{
		{Type: TypeFormat, Action: ActRetire, Key: "pxspare"},   // unused: deleted
		{Type: TypeProfile, Action: ActRetire, Key: "pxmedium"}, // unused: deleted
		{Type: TypeFormat, Action: ActRetire, Key: "oxf"},       // another module's: untouched
		{Type: TypeFormat, Action: ActRetire, Key: "ghost"},     // missing: nothing
	})
	if err != nil || !slices.Equal(res.Deleted, []string{"pxmedium", "pxspare"}) || len(res.Released) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, ok := repo.rows[store.TableFormats]["oxf"]; !ok {
		t.Fatal("another module's format deleted")
	}
	got := map[string]domain.QualityChange{}
	for _, ev := range bus.events[n:] {
		c := ev.Data.(domain.QualityChange)
		got[c.Key] = c
	}
	if _, err := s.Profile(ctx, "pxmedium", ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("a deleted profile is gone from the catalog")
	}
	if _, err := s.Format("pxnosound"); err != nil {
		t.Fatal("other formats stay")
	}
	res, err = s.ApplyProvider(ctx, "dp", "3", []ProviderOp{{Type: TypeFormat, Action: ActRetire, Key: "pxnosound"}})
	if err != nil || !slices.Equal(res.Deleted, []string{"pxnosound"}) {
		t.Fatalf("%+v %v", res, err)
	}
	if ev := bus.events[len(bus.events)-1].Data.(domain.QualityChange); ev.Name != "Won't play: sound" {
		t.Fatalf("the first format's name: %+v", ev)
	}
	if _, err := s.Format("pxnosound"); !errors.Is(err, ErrNotFound) {
		t.Fatal("a deleted format is gone from the catalog")
	}
	if got["pxspare"].Name != "Spare" || got["pxspare"].Object != "format" || got["pxmedium"].Name != "Medium · Mine" || got["pxmedium"].Object != "profile" {
		t.Fatalf("history %+v", got)
	}
}

func TestApplyIgnoresUntouchedInvalidObjects(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	broken, _ := json.Marshal(decide.ProfileDoc{Key: "broken", Name: "Broken", Kinds: []domain.MediaKind{domain.KindMovie},
		Groups: []decide.GroupDoc{{Qualities: []decide.QualityID{"webdl-1080p"}}}, Cutoff: "webdl-1080p",
		Formats: []decide.ScoreDoc{{Format: "gone", Score: 1}}})
	repo.rows[store.TableProfiles]["broken"] = store.QualityObject{Key: "broken", Name: "Broken", Doc: broken}
	s, _ := newService(t, repo, nil)
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatalf("an invalid object the plan does not touch must not refuse it: %v", err)
	}
}

func TestDetachKeepsTheRow(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, _ := newService(t, repo, nil)
	if _, err := s.ApplyProvider(ctx, "dp", "1", upsertOps()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Detach(ctx, TypeProfile, "pxmedium"); err != nil {
		t.Fatal(err)
	}
	row, ok := repo.rows[store.TableProfiles]["pxmedium"]
	if !ok || row.Origin.Managed() || row.Name != "Medium · Mine" {
		t.Fatalf("%+v %v", row, ok)
	}
}
