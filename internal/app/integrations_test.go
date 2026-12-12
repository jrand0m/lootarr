// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// integrationRegistry adds plugins with settings to the pipeline registry.
func integrationRegistry() *plugin.Registry {
	reg := registry()
	add := func(id string, k plugin.Kind, fields ...plugin.Field) {
		reg.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: id, Kind: k, APIVersion: plugin.APIVersion, Settings: fields},
			New: func(plugin.Instance) (any, error) { return everything{}, nil }})
	}
	add("dl", plugin.KindDownloader, plugin.Field{Key: "url", Type: plugin.FieldURL, Required: true},
		plugin.Field{Key: "password", Type: plugin.FieldSecret}, plugin.Field{Key: "categories", Type: plugin.FieldMap},
		plugin.Field{Key: "port", Type: plugin.FieldNumber})
	add("ix", plugin.KindIndexer, plugin.Field{Key: "url", Type: plugin.FieldURL, Required: true}, plugin.Field{Key: "apiKey", Type: plugin.FieldSecret})
	add("nt", plugin.KindNotifier, plugin.Field{Key: "urls", Type: plugin.FieldList, Secret: true, Required: true})
	return reg
}

func loadText(t *testing.T, reg *plugin.Registry, file string) *config.Config {
	t.Helper()
	c, err := config.Load(config.Inputs{Args: []string{"--configFile=/c.yml"},
		ReadFile: func(string) ([]byte, error) { return []byte(file), nil }, Exists: func(string) bool { return true },
		Resolver: config.Resolver{Getenv: func(string) (string, bool) { return "", false }}}, reg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const integrationFile = `downloadClients:
  fromfile:
    type: dl
    url: http://file
    password: filepw
`

type integrationRig struct {
	a    *App
	st   *store.Store
	cur  *atomic.Pointer[config.Config]
	logs *bytes.Buffer
	reg  *plugin.Registry
}

func newIntegrationRig(t *testing.T) *integrationRig {
	t.Helper()
	ctx := context.Background()
	st := testkit.Store(t)
	t0 := time.Unix(1_700_000_000, 0)
	for _, s := range []store.StoredIntegration{
		{Section: "downloadClients", Key: "stored", PluginID: "dl", Name: "Stored", Enabled: true,
			Settings: map[string]any{"url": "http://ui", "categories": map[string]any{"tv": "tv"}, "port": float64(8080)},
			Secrets:  map[string]any{"password": "uipw"}},
		{Section: "notifications", Key: "phone", PluginID: "nt", Enabled: true, Secrets: map[string]any{"urls": []any{"ntfy://u:p@h/t"}}},
	} {
		if err := st.Integrations().Save(ctx, s, t0); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Indexers().Save(ctx, store.ManagedIndexer{Key: "uiix", PluginID: "ix", Enabled: true,
		Settings: map[string]any{"url": "http://ix"}, Secrets: map[string]string{"apiKey": "k3y"}}, t0); err != nil {
		t.Fatal(err)
	}
	bus := events.New()
	t.Cleanup(bus.Close)
	r := &integrationRig{st: st, cur: &atomic.Pointer[config.Config]{}, logs: &bytes.Buffer{}, reg: integrationRegistry()}
	r.cur.Store(loadText(t, r.reg, integrationFile))
	a, err := New(ctx, Deps{Config: r.cur.Load, Store: st, Bus: bus, Health: health.New(bus, nil, nil), Jobs: scheduler.New(scheduler.Options{}),
		HTTP: httpFor{}, Plugins: r.reg, UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(r.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	r.a = a
	return r
}

func (r *integrationRig) runningDownloader(key domain.ObjectKey) (plugin.Settings, bool) {
	for _, run := range r.a.Instances.All(plugin.KindDownloader) {
		if run.Key == key {
			return run.Settings, true
		}
	}
	return nil, false
}

func TestStoredIntegrationsRunFromTheStart(t *testing.T) {
	r := newIntegrationRig(t)
	if !strings.Contains(r.logs.String(), "stored integrations loaded") || !strings.Contains(r.logs.String(), "count=2") {
		t.Fatalf("start log: %s", r.logs)
	}
	if s, ok := r.runningDownloader("stored"); !ok || s["password"] != "uipw" {
		t.Fatalf("stored client not running: %v", s)
	}
	if _, ok := r.runningDownloader("fromfile"); !ok {
		t.Fatal("config client not running")
	}
	if !slices.ContainsFunc(r.a.Instances.All(plugin.KindIndexer), func(run instances.Running) bool { return run.Key == "uiix" }) {
		t.Fatal("indexer added in the web UI not running")
	}
	eff := r.a.EffectiveConfig()
	if _, ok := eff.Instances["notifications"]["phone"]; !ok {
		t.Fatal("effective config lacks the stored notifier")
	}
	if _, ok := r.cur.Load().Instances["downloadClients"]["stored"]; ok {
		t.Fatal("the kernel's config was changed")
	}
	if vals, err := r.a.Plugins.savedValues("dl", "downloadClients.stored"); err != nil || vals["url"] != "http://ui" {
		t.Fatalf("plugin actions do not see stored clients: %v %v", vals, err)
	}
}

func TestTheConfigWinsOnReloadAndTheStoredCopyComesBack(t *testing.T) {
	r := newIntegrationRig(t)
	withKey := loadText(t, r.reg, integrationFile+"  stored:\n    type: dl\n    url: http://file2\n")
	r.cur.Store(withKey)
	r.a.OnConfig(withKey)
	if s, _ := r.runningDownloader("stored"); s["url"] != "http://file2" {
		t.Fatalf("config entry did not win: %v", s)
	}
	row, err := r.a.Integrations.Get(context.Background(), "downloadClients", "stored")
	if err != nil || row.Source != "config" || !row.Shadowed {
		t.Fatalf("%+v %v", row, err)
	}
	plain := loadText(t, r.reg, integrationFile)
	r.cur.Store(plain)
	r.a.OnConfig(plain)
	if s, _ := r.runningDownloader("stored"); s["url"] != "http://ui" {
		t.Fatalf("stored entry did not come back: %v", s)
	}
}

func TestTheExportHoldsEveryObjectWithSecretsAsReferences(t *testing.T) {
	r := newIntegrationRig(t)
	out := string(r.a.ExportConfig().ExportYAML(config.ExportOptions{}))
	for _, want := range []string{"stored:", "phone:", "uiix:", "fromfile:", "${env:LOOTARR_SECRET_DOWNLOADCLIENTS_STORED_PASSWORD}",
		"${env:LOOTARR_SECRET_INDEXERS_UIIX_APIKEY}", "${env:LOOTARR_SECRET_NOTIFICATIONS_PHONE_URLS_0}"} {
		if !strings.Contains(out, want) {
			t.Fatalf("%s missing:\n%s", want, out)
		}
	}
	for _, secret := range []string{"uipw", "k3y", "ntfy://", "filepw"} {
		if strings.Contains(out, secret) {
			t.Fatalf("%s in clear:\n%s", secret, out)
		}
	}
}

// The values each section shows equal the export's values for the same
// object: loading the export yields the settings the rows list.
func TestRowsShowTheExportedValues(t *testing.T) {
	r := newIntegrationRig(t)
	y := r.a.ExportConfig().ExportYAML(config.ExportOptions{Full: true})
	env := map[string]string{}
	for _, v := range r.a.ExportConfig().RequiredVars() {
		env[v] = "x"
	}
	back, err := config.Load(config.Inputs{Args: []string{"--configFile=/x.yml"},
		ReadFile: func(string) ([]byte, error) { return y, nil }, Exists: func(string) bool { return true },
		Resolver: config.Resolver{Getenv: func(k string) (string, bool) { v, ok := env[k]; return v, ok }}}, r.reg)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.a.Integrations.List(context.Background(), "")
	if err != nil || len(rows) < 3 {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		inst := back.Instances[row.Section][row.Key]
		want := map[string]any{}
		for k, v := range inst.Settings {
			if !contains(row.SecretsSet, k) {
				want[k] = v
			}
		}
		if !reflect.DeepEqual(row.Settings, want) || row.Name != firstNonEmptyName(inst.Name, string(inst.Key)) || row.Enabled != inst.Enabled {
			t.Fatalf("%s.%s row %v, export %v", row.Section, row.Key, row.Settings, want)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func firstNonEmptyName(name, key string) string {
	if name != "" {
		return name
	}
	return key
}

func TestInUseCountsOnlyLiveDownloadsOfTheClient(t *testing.T) {
	r := newIntegrationRig(t)
	ctx := context.Background()
	add := func(client domain.ObjectKey, id string, state domain.DownloadState) {
		ref := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
		if _, _, err := r.st.Queue().CreateGrab(ctx, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{ref}, Downloader: client, DownloadID: id},
			domain.Download{Downloader: client, DownloadID: id, Kind: domain.KindMovie, State: state,
				Links: []domain.DownloadLink{{Item: ref, Status: domain.LinkPending}}}); err != nil {
			t.Fatal(err)
		}
	}
	add("stored", "a", domain.StateDownloading)
	add("stored", "b", domain.StateImported)
	add("other", "c", domain.StateDownloading)
	if n, err := r.a.downloadsOn(ctx, "stored"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestTheConfigViewsAreServed(t *testing.T) {
	r := newIntegrationRig(t)
	m := testMux{http.NewServeMux()}
	r.a.mountConfigView(m)
	for _, path := range []string{"/api/v1/config/status", "/api/v1/naming/examples"} {
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Fatal(path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/naming/examples", nil))
	if !strings.Contains(rec.Body.String(), `"recyclepurge":"dry-run"`) {
		t.Fatal(rec.Body.String())
	}
}

// plainFor is a shared client that also offers a plain Do.
type plainFor struct{ httpFor }

func (plainFor) Do(*http.Request) (*http.Response, error) { return nil, nil }

func TestPlainHTTPIsTheSharedClientOrOneWithATimeout(t *testing.T) {
	shared := plainFor{}
	if got := (&App{d: Deps{HTTP: shared}}).plainHTTP(); got != shared {
		t.Fatalf("shared client with a plain Do not used: %T", got)
	}
	c, ok := (&App{d: Deps{HTTP: httpFor{}}}).plainHTTP().(*http.Client)
	if !ok || c == http.DefaultClient || c.Timeout != time.Minute {
		t.Fatalf("fallback client %+v", c)
	}
}

type testMux struct{ *http.ServeMux }

func (m testMux) Handle(pattern string, h http.HandlerFunc) { m.ServeMux.HandleFunc(pattern, h) }
