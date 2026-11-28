package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/jrand0m/corsarr/internal/config"
	"github.com/jrand0m/corsarr/internal/events"
	"github.com/jrand0m/corsarr/internal/health"
	"github.com/jrand0m/corsarr/internal/scheduler"
	"github.com/jrand0m/corsarr/internal/testkit"

	"github.com/jrand0m/corsarr/internal/domain"
	"github.com/jrand0m/corsarr/internal/modules"
	"github.com/jrand0m/corsarr/internal/plugin"
	"github.com/jrand0m/corsarr/internal/wasm"
	"github.com/jrand0m/corsarr/internal/wasm/wasmtest"
	"github.com/jrand0m/corsarr/sdk/go/abi"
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
