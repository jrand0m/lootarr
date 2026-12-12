// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

type fakeRepo struct {
	mu   sync.Mutex
	rows map[string]store.StoredIntegration
	err  error
}

func id(section string, key domain.ObjectKey) string { return section + "." + string(key) }

func (r *fakeRepo) List(_ context.Context, section string) ([]store.StoredIntegration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []store.StoredIntegration
	for _, s := range r.rows {
		if section == "" || s.Section == section {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return id(out[i].Section, out[i].Key) < id(out[j].Section, out[j].Key) })
	return out, r.err
}

func (r *fakeRepo) Get(_ context.Context, section string, key domain.ObjectKey) (store.StoredIntegration, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.rows[id(section, key)]
	return s, ok, r.err
}

func (r *fakeRepo) Save(_ context.Context, s store.StoredIntegration, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	if old, ok := r.rows[id(s.Section, s.Key)]; ok {
		s.CreatedAt = old.CreatedAt
	} else {
		s.CreatedAt = now
	}
	s.UpdatedAt = now
	r.rows[id(s.Section, s.Key)] = s
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, section string, key domain.ObjectKey) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.rows[id(section, key)]
	delete(r.rows, id(section, key))
	return ok, r.err
}

type fakePub struct {
	events []domain.Event
	err    error
}

func (p *fakePub) Publish(ev domain.Event) (domain.Event, error) {
	if p.err != nil {
		return ev, p.err
	}
	p.events = append(p.events, ev)
	return ev, nil
}

func (p *fakePub) changes() []domain.IntegrationChange {
	var out []domain.IntegrationChange
	for _, ev := range p.events {
		if ev.Type == domain.EvIntegrationChanged {
			out = append(out, ev.Data.(domain.IntegrationChange))
		}
	}
	return out
}

func testRegistry() *plugin.Registry {
	reg := plugin.NewRegistry()
	nop := func(plugin.Instance) (any, error) { return nil, nil }
	add := func(id string, k plugin.Kind, fields ...plugin.Field) {
		reg.MustRegister(plugin.Registration{New: nop, Manifest: plugin.Manifest{ID: id, Name: strings.ToUpper(id), Kind: k, APIVersion: plugin.APIVersion, Settings: fields}})
	}
	add("qbit", plugin.KindDownloader, plugin.Field{Key: "url", Type: plugin.FieldURL, Required: true},
		plugin.Field{Key: "username", Type: plugin.FieldText, Label: "Username", Warn: func(v string) string {
			if v == "admin" {
				return "the default user"
			}
			return ""
		}}, plugin.Field{Key: "password", Type: plugin.FieldSecret},
		plugin.Field{Key: "categories", Type: plugin.FieldMap})
	add("native", plugin.KindNotifier, plugin.Field{Key: "urls", Type: plugin.FieldList, Secret: true, Required: true})
	add("plex", plugin.KindMediaServer, plugin.Field{Key: "url", Type: plugin.FieldURL, Required: true}, plugin.Field{Key: "token", Type: plugin.FieldSecret})
	add("tmdb", plugin.KindMetadata, plugin.Field{Key: "apiKey", Type: plugin.FieldSecret})
	add("tg", plugin.KindChatbot, plugin.Field{Key: "token", Type: plugin.FieldSecret})
	return reg
}

const baseFile = `downloadClients:
  qbit:
    type: qbit
    url: http://file:8080
    password: pw
chatbots:
  bot:
    type: tg
    token: t
`

func loadConfig(t *testing.T, reg *plugin.Registry, file string) *config.Config {
	t.Helper()
	c, err := config.Load(config.Inputs{Args: []string{"--configFile=/c.yml"},
		ReadFile: func(string) ([]byte, error) { return []byte(file), nil }, Exists: func(string) bool { return true },
		Resolver: config.Resolver{Getenv: func(string) (string, bool) { return "", false }, ReadFile: os.ReadFile}}, reg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type harness struct {
	svc     *Service
	repo    *fakeRepo
	pub     *fakePub
	health  *health.Registry
	cfg     *config.Config
	probe   error
	probed  []config.Instance
	inUse   int
	applied int
	tested  []domain.ObjectKey
	logs    *bytes.Buffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	reg := testRegistry()
	h := &harness{repo: &fakeRepo{rows: map[string]store.StoredIntegration{}}, pub: &fakePub{}, health: health.New(nil, nil, nil), logs: &bytes.Buffer{}}
	h.cfg = loadConfig(t, reg, baseFile)
	h.svc = New(Deps{Repo: h.repo, Plugins: reg, Config: func() *config.Config { return h.cfg }, Health: h.health,
		Running: func(k plugin.Kind) []instances.Running {
			if k == plugin.KindDownloader {
				return []instances.Running{{Key: "qbit", Kind: k}}
			}
			return nil
		},
		Probe: func(_ context.Context, _ plugin.Kind, inst config.Instance) error {
			h.probed = append(h.probed, inst)
			return h.probe
		},
		Test: func(_ context.Context, _ plugin.Kind, key domain.ObjectKey) error {
			h.tested = append(h.tested, key)
			return h.probe
		},
		InUse: func(context.Context, domain.ObjectKey) (int, error) { return h.inUse, nil },
		Pub:   h.pub, Apply: func() { h.applied++ }, Now: func() time.Time { return time.Unix(1_700_000_000, 0) },
		Log: slog.New(slog.NewTextHandler(h.logs, nil))})
	if err := h.svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return h
}

func ptr[T any](v T) *T { return &v }

func qbit2() Input {
	return Input{Key: "qbit2", Plugin: "qbit", Name: ptr("Second"), Settings: map[string]any{
		"url": "http://two:8080", "username": "admin", "password": "hunter2", "categories": map[string]any{"tv": "tv"}}}
}

var ctx = context.Background()

func TestSectionsMapToPluginKinds(t *testing.T) {
	want := map[string]plugin.Kind{"downloadClients": plugin.KindDownloader, "notifications": plugin.KindNotifier,
		"mediaServers": plugin.KindMediaServer, "metadata": plugin.KindMetadata, "chatbots": plugin.KindChatbot}
	if len(Sections) != len(want) {
		t.Fatal(Sections)
	}
	for _, s := range Sections {
		if want[s.ID] != s.Kind || s.Editable == (s.ID == "chatbots") {
			t.Errorf("%+v", s)
		}
	}
	if _, ok := SectionOf("indexers"); ok {
		t.Error("indexers are not a section here")
	}
}

func TestCreateTestsSavesAppliesAndRecordsWhoChangedWhat(t *testing.T) {
	h := newHarness(t)
	row, err := h.svc.Create(ctx, "downloadClients", qbit2())
	if err != nil {
		t.Fatal(err)
	}
	if row.Source != "ui" || !row.Editable || row.Name != "Second" || row.PluginName != "QBIT" || row.Kind != plugin.KindDownloader ||
		row.Settings["url"] != "http://two:8080" || row.Settings["password"] != nil || !reflect.DeepEqual(row.SecretsSet, []string{"password"}) {
		t.Fatalf("%+v", row)
	}
	stored := h.repo.rows["downloadClients.qbit2"]
	if stored.Secrets["password"] != "hunter2" || stored.Settings["password"] != nil || !stored.Enabled || stored.UpdatedBy != "user" ||
		!stored.UpdatedAt.Equal(time.Unix(1_700_000_000, 0)) {
		t.Fatalf("%+v", stored)
	}
	if len(h.probed) != 1 || h.probed[0].Settings["password"] != "hunter2" || h.applied != 1 {
		t.Fatalf("probed %v applied %d", h.probed, h.applied)
	}
	ev := h.pub.events[0]
	if ev.Type != domain.EvIntegrationChanged || ev.Actor != "user" {
		t.Fatal(ev)
	}
	want := domain.IntegrationChange{Section: "downloadClients", Key: "qbit2", Name: "Second", Plugin: "qbit", Action: "created",
		Fields: []string{"categories", "password", "url", "username"}, Test: "passed"}
	if got := h.pub.changes()[0]; !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestCreateRefusesBadInput(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name    string
		section string
		edit    func(*Input)
		want    error
		field   string
	}{
		{"a key the config defines", "downloadClients", func(in *Input) { in.Key = "qbit" }, ErrExists, ""},
		{"a reserved key", "downloadClients", func(in *Input) { in.Key = "test" }, nil, "key"},
		{"a bad key", "downloadClients", func(in *Input) { in.Key = "Two" }, nil, "key"},
		{"a missing field", "downloadClients", func(in *Input) { delete(in.Settings, "url") }, nil, "url"},
		{"a plugin of another section", "downloadClients", func(in *Input) { in.Plugin = "plex" }, nil, "plugin"},
		{"a reference", "downloadClients", func(in *Input) { in.Settings["password"] = "${env:HOME}" }, nil, "password"},
		{"an unknown field", "downloadClients", func(in *Input) { in.Settings["x"] = "y" }, nil, "x"},
		{"a read-only section", "chatbots", func(*Input) {}, ErrNotEditable, ""},
		{"an unknown section", "indexers", func(*Input) {}, ErrNotFound, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := qbit2()
			tc.edit(&in)
			_, err := h.svc.Create(ctx, tc.section, in)
			var inv *InvalidError
			switch {
			case tc.want != nil && !errors.Is(err, tc.want):
				t.Fatalf("want %v, got %v", tc.want, err)
			case tc.want == nil && (!errors.As(err, &inv) || inv.Fields[0].Field != tc.field):
				t.Fatalf("want field %s, got %v", tc.field, err)
			}
		})
	}
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); !errors.Is(err, ErrExists) {
		t.Fatal("stored key taken twice", err)
	}
	if len(h.pub.changes()) != 1 {
		t.Fatal("a refused change was recorded")
	}
}

func TestAFailedTestSavesOnlyWhenAskedTo(t *testing.T) {
	h := newHarness(t)
	h.probe = plugin.Errorf(plugin.ClassAuth, "wrong password")
	_, err := h.svc.Create(ctx, "downloadClients", qbit2())
	var inv *InvalidError
	if !errors.As(err, &inv) || inv.Test == nil || inv.Test.OK || inv.Test.Class != "auth" || !strings.Contains(inv.Error(), "wrong password") {
		t.Fatalf("%v", err)
	}
	if len(h.repo.rows) != 0 || h.applied != 0 {
		t.Fatal("saved after a failed test")
	}
	in := qbit2()
	in.SaveAnyway = true
	if _, err := h.svc.Create(ctx, "downloadClients", in); err != nil {
		t.Fatal(err)
	}
	if c := h.pub.changes()[0]; c.Test != "failed" || !c.SavedAnyway {
		t.Fatalf("%+v", c)
	}
}

func TestADisabledEntryIsValidatedButNotTested(t *testing.T) {
	h := newHarness(t)
	h.probe = errors.New("unreachable")
	in := qbit2()
	in.Enabled = ptr(false)
	row, err := h.svc.Create(ctx, "downloadClients", in)
	if err != nil || row.Enabled {
		t.Fatal(row, err)
	}
	if len(h.probed) != 0 || h.pub.changes()[0].Test != "skipped" {
		t.Fatal("a disabled entry was tested")
	}
}

func TestUpdateKeepsSecretsAndRecordsOnlyChangedFieldNames(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	in := qbit2()
	in.Settings["password"] = ""
	in.Settings["categories"] = map[string]any{"tv": "series"}
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", in); err != nil {
		t.Fatal(err)
	}
	if got := h.repo.rows["downloadClients.qbit2"].Secrets["password"]; got != "hunter2" {
		t.Fatalf("secret %v", got)
	}
	c := h.pub.changes()[1]
	if c.Action != "updated" || !reflect.DeepEqual(c.Fields, []string{"categories"}) {
		t.Fatalf("%+v", c)
	}
	in.Settings["password"] = "new"
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", in); err != nil {
		t.Fatal(err)
	}
	if c := h.pub.changes()[2]; !reflect.DeepEqual(c.Fields, []string{"password"}) {
		t.Fatalf("%+v", c)
	}
	n := len(h.pub.events)
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", in); err != nil {
		t.Fatal(err)
	}
	if len(h.pub.events) != n {
		t.Fatal("an identical update was recorded")
	}
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", Input{Enabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if c := h.pub.changes()[3]; c.Action != "disabled" || len(c.Fields) != 0 || c.Test != "skipped" {
		t.Fatalf("%+v", c)
	}
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", Input{Enabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if c := h.pub.changes()[4]; c.Action != "enabled" || c.Test != "passed" {
		t.Fatalf("%+v", c)
	}
	if got := h.repo.rows["downloadClients.qbit2"].Settings["categories"]; !reflect.DeepEqual(got, map[string]any{"tv": "series"}) {
		t.Fatalf("settings lost on a toggle: %v", got)
	}
}

func TestUpdateAndDeleteRefuseWhatTheConfigDefines(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit", qbit2()); !errors.Is(err, ErrManaged) {
		t.Fatal(err)
	}
	if err := h.svc.Delete(ctx, "downloadClients", "qbit"); !errors.Is(err, ErrManaged) {
		t.Fatal(err)
	}
	if _, err := h.svc.Update(ctx, "downloadClients", "nope", qbit2()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := h.svc.Delete(ctx, "downloadClients", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := h.svc.Update(ctx, "chatbots", "bot", qbit2()); !errors.Is(err, ErrNotEditable) {
		t.Fatal(err)
	}
	if err := h.svc.Delete(ctx, "chatbots", "bot"); !errors.Is(err, ErrNotEditable) {
		t.Fatal(err)
	}
}

func TestDeleteRefusesAClientWithLiveDownloads(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	h.inUse = 1
	var busy *InUseError
	if err := h.svc.Delete(ctx, "downloadClients", "qbit2"); !errors.As(err, &busy) || busy.Downloads != 1 || !strings.Contains(busy.Error(), "Disable it instead") {
		t.Fatal(err)
	}
	h.inUse = 0
	if err := h.svc.Delete(ctx, "downloadClients", "qbit2"); err != nil {
		t.Fatal(err)
	}
	if c := h.pub.changes()[1]; c.Action != "deleted" || c.Key != "qbit2" {
		t.Fatalf("%+v", c)
	}
	if len(h.repo.rows) != 0 || h.applied != 2 {
		t.Fatal("not deleted")
	}
}

func TestMergedIsTheConfigWithTheStoredEntries(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	want, _ := h.cfg.WithEntries(h.svc.Entries())
	got := h.svc.Merged(h.cfg)
	if !reflect.DeepEqual(got.Instances, want.Instances) || got.Instances["downloadClients"]["qbit2"].Settings["password"] != "hunter2" {
		t.Fatal(got.Instances)
	}
}

func TestListShowsSourcesShadowedCopiesAndProblems(t *testing.T) {
	h := newHarness(t)
	h.repo.rows["downloadClients.qbit"] = store.StoredIntegration{Section: "downloadClients", Key: "qbit", PluginID: "qbit", Enabled: true,
		Settings: map[string]any{"url": "http://ui"}}
	h.repo.rows["downloadClients.old"] = store.StoredIntegration{Section: "downloadClients", Key: "old", PluginID: "removed", Enabled: true,
		Settings: map[string]any{"url": "http://old"}, Secrets: map[string]any{"password": "x"}}
	h.repo.rows["notifications.phone"] = store.StoredIntegration{Section: "notifications", Key: "phone", PluginID: "native", Enabled: true,
		Secrets: map[string]any{"urls": []any{"ntfy://a/b"}}}
	if err := h.svc.Load(ctx); err != nil {
		t.Fatal(err)
	}
	h.health.Report(instances.RefOf(plugin.KindDownloader, "qbit"), health.Observation{OK: true})
	rows, err := h.svc.List(ctx, "downloadClients")
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	old, qbit := rows[0], rows[1]
	if qbit.Source != "config" || qbit.Editable || !qbit.Shadowed || qbit.ManagedBy == nil || qbit.ManagedBy.Key != "downloadClients.qbit" ||
		!qbit.Running || qbit.Health == nil || qbit.Health.Status != domain.HealthOK || qbit.Settings["url"] != "http://file:8080" || !reflect.DeepEqual(qbit.SecretsSet, []string{"password"}) {
		t.Fatalf("config row %+v", qbit)
	}
	if old.Source != "ui" || !old.Editable || old.Running || !strings.Contains(old.Problem, "removed") || old.Settings["url"] != "http://old" ||
		!reflect.DeepEqual(old.SecretsSet, []string{"password"}) {
		t.Fatalf("problem row %+v", old)
	}
	all, _ := h.svc.List(ctx, "")
	var sections []string
	for _, r := range all {
		sections = append(sections, r.Section)
	}
	if !slices.Contains(sections, "chatbots") || !slices.Contains(sections, "notifications") || len(all) != 4 {
		t.Fatal(sections)
	}
	phone, err := h.svc.Get(ctx, "notifications", "phone")
	if err != nil || !reflect.DeepEqual(phone.SecretsSet, []string{"urls"}) || phone.Settings["urls"] != nil {
		t.Fatalf("%+v %v", phone, err)
	}
	bot, _ := h.svc.Get(ctx, "chatbots", "bot")
	if bot.Editable || bot.Source != "config" {
		t.Fatalf("%+v", bot)
	}
	if _, err := h.svc.Get(ctx, "notifications", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := h.svc.List(ctx, "indexers"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTestsReportTheirOutcome(t *testing.T) {
	h := newHarness(t)
	res, err := h.svc.TestSaved(ctx, "downloadClients", "qbit")
	if err != nil || !res.OK || !reflect.DeepEqual(h.tested, []domain.ObjectKey{"qbit"}) {
		t.Fatal(res, err)
	}
	h.probe = plugin.Errorf(plugin.ClassUnreachable, "no route")
	res, err = h.svc.TestDraft(ctx, "downloadClients", qbit2())
	if err != nil || res.OK || res.Class != "unreachable" || !strings.Contains(res.Message, "no route") ||
		!reflect.DeepEqual(res.Warnings, []string{"Username: the default user"}) {
		t.Fatal(res, err)
	}
	if _, err := h.svc.TestSaved(ctx, "downloadClients", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	bad := qbit2()
	delete(bad.Settings, "url")
	var inv *InvalidError
	if _, err := h.svc.TestDraft(ctx, "downloadClients", bad); !errors.As(err, &inv) {
		t.Fatal(err)
	}
}

func TestLoadFailsWhenTheStoreDoes(t *testing.T) {
	h := newHarness(t)
	h.repo.err = errors.New("disk gone")
	if err := h.svc.Load(ctx); err == nil {
		t.Fatal("a failed read loaded")
	}
}

func TestEmptyValuesAreNotStored(t *testing.T) {
	h := newHarness(t)
	in := qbit2()
	in.Settings["password"], in.Settings["username"] = "", nil
	if _, err := h.svc.Create(ctx, "downloadClients", in); err != nil {
		t.Fatal(err)
	}
	stored := h.repo.rows["downloadClients.qbit2"]
	if _, ok := stored.Secrets["password"]; ok {
		t.Fatal("an empty secret was stored")
	}
	if _, ok := stored.Settings["username"]; ok {
		t.Fatal("a null setting was stored")
	}
	if c := h.pub.changes()[0]; slices.Contains(c.Fields, "password") {
		t.Fatalf("%+v", c)
	}
}

func TestAChangeThatCannotBeRecordedIsLogged(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil || strings.Contains(h.logs.String(), "record integration change") {
		t.Fatalf("%v\n%s", err, h.logs)
	}
	h.pub.err = errors.New("history full")
	if err := h.svc.Delete(ctx, "downloadClients", "qbit2"); err != nil || !strings.Contains(h.logs.String(), "record integration change") {
		t.Fatalf("%v\n%s", err, h.logs)
	}
}

func TestADraftTestUsesTheStoredSecretOfItsKey(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	in := qbit2()
	in.Plugin, in.Settings["password"] = "", ""
	if res, err := h.svc.TestDraft(ctx, "downloadClients", in); err != nil || !res.OK {
		t.Fatal(res, err)
	}
	if got := h.probed[len(h.probed)-1]; got.Settings["password"] != "hunter2" || got.Type != "qbit" || !got.Enabled {
		t.Fatalf("%+v", got)
	}
	in = qbit2()
	in.Key = ""
	if res, err := h.svc.TestDraft(ctx, "downloadClients", in); err != nil || !res.OK {
		t.Fatal(res, err)
	}
	if got := h.probed[len(h.probed)-1]; got.Key != "draft" || got.Settings["password"] != "hunter2" {
		t.Fatalf("%+v", got)
	}
}

func TestACancelledTestCountsAsATimeout(t *testing.T) {
	h := newHarness(t)
	h.probe = context.Canceled
	if res, err := h.svc.TestDraft(ctx, "downloadClients", qbit2()); err != nil || res.Class != "timeout" {
		t.Fatal(res, err)
	}
}
