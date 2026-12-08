// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/testkit"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/modules"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/internal/providers"
	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestProviderModulesOpenAnInstalledModule(t *testing.T) {
	eng, err := wasm.NewEngine(wasm.Options{CacheDir: wasmtest.CacheDir(), Compiler: true})
	if err != nil {
		t.Fatal(err)
	}
	reg := plugin.NewRegistry()
	mgr := modules.New(modules.Options{Dir: t.TempDir(), Engine: eng, Registry: reg})
	t.Cleanup(func() { mgr.Close(context.Background()); _ = eng.Close(context.Background()) })
	a := &App{d: Deps{Modules: mgr, Plugins: reg}}
	pm := providerModules{a}
	if len(pm.Providers()) != 0 {
		t.Fatal("no modules yet")
	}
	if _, err := mgr.Install(context.Background(), wasmtest.Module(t, "./internal/wasm/testdata/profiles"), nil, ""); err != nil {
		t.Fatal(err)
	}
	list := pm.Providers()
	if len(list) != 1 || list[0].ID != "testprofiles" || list[0].Name != "Test profiles" || !list[0].Active || len(list[0].Schema.Fields) != 1 {
		t.Fatalf("%+v", list)
	}
	if a.moduleName("testprofiles") != "Test profiles" || a.moduleName("nope") != "nope" {
		t.Error("module name")
	}
	p, closeFn, err := pm.Open("testprofiles")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := p.Generate(context.Background(), abi.GenerateRequest{Settings: map[string]any{"name": "X"},
		Host: abi.HostModel{Conditions: map[string][]string{"codec": {"h264"}}}})
	var d abi.Declaration
	if err != nil || json.Unmarshal(raw, &d) != nil || d.Formats[0].Name != "Plays on X" {
		t.Fatalf("%s %v", raw, err)
	}
	closeFn()
	if _, _, err := pm.Open("nope"); err == nil {
		t.Error("unknown id opened")
	}
	none := providerModules{&App{d: Deps{Plugins: reg}}}
	if none.Providers() != nil || (&App{}).moduleName("x") != "x" {
		t.Error("modules off")
	}
}

func TestProviderCatalogueKeepsProfileProviders(t *testing.T) {
	if (&App{}).providerCatalogue(context.Background()) != nil {
		t.Fatal("no plugin admin, no offers")
	}
	f := newAdminFixture(t)
	a := &App{Plugins: f.admin}
	if got := a.providerCatalogue(context.Background()); len(got) != 0 {
		t.Fatalf("the test catalogue lists downloaders only: %+v", got)
	}
}

func TestProviderEventIgnoresOtherData(t *testing.T) {
	a := &App{}
	a.providerEvent(context.Background(), domain.Event{Data: "not a change"}) // must not touch a nil service
	a.providersOnConfig()                                                     // not started: nothing runs
}

func TestReassignProfileMovesMoviesAndSeries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := testkit.Store(t)
	bus := events.New()
	defer bus.Close()
	cfg := testConfig(t.TempDir())
	a, err := New(ctx, Deps{Config: func() *config.Config { return cfg }, Store: st, Bus: bus, Health: health.New(bus, nil, nil),
		Jobs: scheduler.New(scheduler.Options{}), HTTP: httpFor{}, Plugins: registry(), UIClients: func() int { return 0 },
		Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"hd720p", "hd720p", "hd1080p"} {
		if _, _, err := st.Movies().Add(ctx, domain.Movie{TMDBID: int64(i + 1), Title: "M", ProfileKey: key, MinAvailability: domain.AvailReleased}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := st.TV().AddSeries(ctx, domain.Series{TMDBID: 9, Title: "S", ProfileKey: "hd720p", Monitored: true, Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if list, err := (mcpProviders{a}).ProviderList(ctx); err != nil || len(list) != 0 {
		t.Fatalf("no providers installed: %v %v", list, err)
	}
	n, err := a.reassignProfile(ctx, "hd720p", "hd1080p")
	if err != nil || n != 3 {
		t.Fatalf("moved %d %v", n, err)
	}
	if left, _ := st.Quality().ProfileUse(ctx, "hd720p"); left != 0 {
		t.Fatalf("%d items left", left)
	}
}

type fakeProvider struct{ plugin.ProfileProvider }

type countingModules struct{ calls int }

func (m *countingModules) Providers() []providers.Module { m.calls++; return nil }

func (m *countingModules) Open(string) (plugin.ProfileProvider, func(), error) {
	return nil, nil, errors.New("none")
}

type failingWriter struct{ providers.Writer }

func (failingWriter) Objects(context.Context) ([]profiles.ObjectInfo, error) {
	return nil, errors.New("disk")
}

func TestProviderWiringEdges(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return fakeProvider{}, nil },
		Manifest: plugin.Manifest{ID: "dl", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion}})
	if _, _, err := (providerModules{&App{d: Deps{Plugins: reg}}}).Open("dl"); err == nil {
		t.Fatal("a downloader is not a profile provider")
	}
	a := &App{Providers: providers.New(providers.Deps{Modules: &countingModules{}, Profiles: failingWriter{}})}
	if _, err := (mcpProviders{a}).ProviderList(context.Background()); err == nil {
		t.Fatal("list error swallowed")
	}
	mods := &countingModules{}
	ctx, cancel := context.WithCancel(context.Background())
	a = &App{d: Deps{Config: func() *config.Config { return &config.Config{} }}, ctx: ctx,
		Providers: providers.New(providers.Deps{Modules: mods, Config: func() *config.Config { return &config.Config{} }})}
	a.providersOnConfig()
	a.wg.Wait()
	if mods.calls != 1 {
		t.Fatalf("a running pipeline applies config-managed providers (%d)", mods.calls)
	}
	cancel()
	a.providersOnConfig()
	a.wg.Wait()
	if mods.calls != 1 {
		t.Fatal("a stopped pipeline runs nothing")
	}
}
