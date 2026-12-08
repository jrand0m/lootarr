// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/app"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/modules"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
)

type muxMounter struct{ *http.ServeMux }

func (m muxMounter) Handle(p string, h http.HandlerFunc) { m.ServeMux.HandleFunc(p, h) }

// onboardingStack is an empty data folder with the module store, the app
// and its routes; withModule installs the direct-play module into it.
func onboardingStack(t *testing.T, uiInstall, withModule bool) (*app.App, func(method, path, body string) (int, map[string]any)) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dir := t.TempDir()
	st, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	eng, err := wasm.NewEngine(wasm.Options{CacheDir: wasmtest.CacheDir(), Compiler: true})
	if err != nil {
		t.Fatal(err)
	}
	reg := plugin.NewRegistry()
	mgr := modules.New(modules.Options{Dir: t.TempDir(), Engine: eng, Registry: reg})
	t.Cleanup(func() { mgr.Close(context.Background()); _ = eng.Close(context.Background()) })
	if withModule {
		if _, err := mgr.Install(ctx, wasmtest.Module(t, "./plugins/direct-play-profiles"), nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{Plugins: config.Plugins{UIInstall: uiInstall, CatalogueURL: "http://127.0.0.1:1/plugins-index.json"},
		Instances: map[string]map[domain.ObjectKey]config.Instance{}}
	bus := events.New(events.WithHistory(st.History(), nil))
	t.Cleanup(bus.Close)
	reg2 := health.New(bus, nil, nil)
	client := httpx.New(httpx.Options{Reporter: reg2, Default: httpx.Limits{Rate: 1000, Burst: 1000}, MaxRetries: -1})
	a, err := app.New(ctx, app.Deps{Config: func() *config.Config { return cfg }, Store: st, Bus: bus, Health: reg2,
		Jobs: scheduler.New(scheduler.Options{}), HTTP: client, Plugins: reg, Modules: mgr, UIClients: func() int { return 0 },
		Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, m := range a.Mounts() {
		m(muxMounter{mux})
	}
	return a, func(method, path, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func TestOnboardingCreatesManagedProfilesAndTheDefault(t *testing.T) {
	a, do := onboardingStack(t, true, true)
	code, offer := do("GET", "/api/v1/onboarding/providers", "")
	installed, _ := offer["installed"].([]any)
	if code != 200 || offer["show"] != true || len(installed) != 1 {
		t.Fatalf("offer %d %v", code, offer)
	}
	ob := installed[0].(map[string]any)["onboarding"].(map[string]any)
	if steps := ob["steps"].([]any); len(steps) != 2 {
		t.Fatalf("steps %v", steps)
	}
	settings := `{"g1Devices":["ps5","appleTv4kGen1"],"g1Sizes":["medium","high"],"g1Receiver":false}`
	code, pv := do("POST", "/api/v1/profile-providers/directplayprofiles/preview", `{"settings":`+settings+`}`)
	if code != 200 {
		t.Fatalf("preview %d %v", code, pv)
	}
	code, res := do("PUT", "/api/v1/profile-providers/directplayprofiles", `{"settings":`+settings+`,"planId":"`+pv["planId"].(string)+`"}`)
	if code != 200 {
		t.Fatalf("create %d %v", code, res)
	}
	medium := "directplayprofilxg1medium"
	if code, body := do("PUT", "/api/v1/preferences/default-profile", `{"tv":"`+medium+`","movie":"`+medium+`"}`); code != 200 {
		t.Fatalf("default %d %v", code, body)
	}
	if code, _ := do("POST", "/api/v1/onboarding/providers/dismiss", ""); code != 204 {
		t.Fatal("dismiss")
	}
	_, list := do("GET", "/api/v1/qualityprofiles?kind=movie", "")
	managed := map[string]bool{}
	for _, it := range list["items"].([]any) {
		row := it.(map[string]any)
		if row["origin"] == "plugin" {
			managed[row["name"].(string)] = row["isDefault"] == true
		}
	}
	if len(managed) != 2 || !managed["Medium · My devices"] || managed["High · My devices"] {
		t.Fatalf("managed profiles %v", managed)
	}
	if a.Profiles.DefaultKey(context.Background(), domain.KindMovie) != medium {
		t.Fatal("new movies do not get Medium")
	}
	if _, offer = do("GET", "/api/v1/onboarding/providers", ""); offer["show"] != false {
		t.Fatal("the first-run offer is shown once")
	}
}

func TestNoOfferWhenLockedAndAbsent(t *testing.T) {
	_, do := onboardingStack(t, false, false)
	if code, offer := do("GET", "/api/v1/onboarding/providers", ""); code != 200 || offer["show"] != false || offer["showOnEmpty"] != false {
		t.Fatalf("%d %v", code, offer)
	}
}
