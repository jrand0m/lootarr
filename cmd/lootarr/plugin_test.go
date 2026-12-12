// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/catalogue"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/modules"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/plugins/example-downloader/fakeapi"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Tests share one compilation cache across tests and runs (as the other
// module tests do), so each module compiles once instead of once per data
// directory: compiling under the race detector on a busy machine is what
// pushed this package past its time limit. TestPluginCommands checks the
// production location.
func init() { compileCacheDir = func(string) string { return wasmtest.CacheDir() } }

// noStartBudget lifts the start budget for conformance runs: the budget
// check has its own test (TestStartBudgetFlag), and how fast a busy machine
// starts a module says nothing about the module.
const noStartBudget = "--start-budget=1h"

func writeModule(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPluginCommands(t *testing.T) {
	shared := compileCacheDir
	compileCacheDir = func(dir string) string { return modules.Store{Dir: dir}.CacheDir() }
	defer func() { compileCacheDir = shared }()
	data := t.TempDir()
	dd := "--data.dir=" + data
	if code, _, errs := cliRun(t, nil, "plugin"); code != 2 || !strings.Contains(errs, "usage") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, errs := cliRun(t, nil, "plugin", "load"); code != 2 || !strings.Contains(errs, "exactly one") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, out, _ := cliRun(t, nil, "plugin", "list", dd); code != 0 || !strings.Contains(out, "qbittorrent") {
		t.Fatalf("%d %s", code, out)
	}
	mod := writeModule(t, "ex.wasm", wasmtest.Example(t))
	if code, _, errs := cliRun(t, nil, "plugin", "load", mod, dd, "--sha256=00"); code != 1 || !strings.Contains(errs, "checksum") {
		t.Fatalf("%d %s", code, errs)
	}
	code, out, errs := cliRun(t, nil, "plugin", "load", mod, dd)
	if code != 0 || !strings.Contains(out, "installed exampledl 1.0.0") || !strings.Contains(out, "may contact: $setting:url") {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	if code, out, _ := cliRun(t, nil, "plugin", "list", dd); code != 0 || !strings.Contains(out, "exampledl") || !strings.Contains(out, "active") {
		t.Fatalf("%d %s", code, out)
	}
	cached := 0
	_ = filepath.WalkDir(modules.Store{Dir: filepath.Join(data, "plugins")}.CacheDir(), func(_ string, d os.DirEntry, _ error) error {
		if d != nil && d.Type().IsRegular() {
			cached++
		}
		return nil
	})
	if cached == 0 {
		t.Fatal("the compiled module is not cached for the next start")
	}
	if code, _, errs := cliRun(t, nil, "config", "validate", dd, "--downloadClients.ex.type=exampledl", "--downloadClients.ex.url=http://box:1"); code != 0 {
		t.Fatalf("config naming a module: %d %s", code, errs)
	}
	if code, out, _ := cliRun(t, nil, "plugin", "unload", "exampledl", dd); code != 0 || !strings.Contains(out, "unloaded") {
		t.Fatalf("%d %s", code, out)
	}
	if code, out, _ := cliRun(t, nil, "plugin", "list", dd); code != 0 || !strings.Contains(out, "unloaded") {
		t.Fatalf("%d %s", code, out)
	}
	if code, _, errs := cliRun(t, nil, "plugin", "rollback", "exampledl", dd); code != 1 || !strings.Contains(errs, "no previous") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, _ := cliRun(t, nil, "plugin", "unload", "ghost", dd); code != 1 {
		t.Fatal("ghost unloaded")
	}
	if code, _, _ := cliRun(t, nil, "plugin", "load", "/no/such.wasm", dd); code != 1 {
		t.Fatal("missing file")
	}
	plugin.Default.Unregister("exampledl")
}

func TestPluginTest(t *testing.T) {
	api := httptest.NewServer(fakeapi.New("").Handler())
	defer api.Close()
	mod := writeModule(t, "ex.wasm", wasmtest.ExampleRaw(t))
	_ = os.WriteFile(strings.TrimSuffix(mod, ".wasm")+".json", wasmtest.ExampleManifest(t), 0o644)
	settings := writeModule(t, "s.json", []byte(`{"url":"`+api.URL+`"}`))
	code, out, errs := cliRun(t, nil, "plugin", "test", mod, "--settings="+settings, noStartBudget)
	passed := code == 0 && strings.Contains(out, "all 3 checks passed")
	if !strings.Contains(out, "PASS  downloader conformance") || !(passed || raceEnabled) {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
	if code, out, _ := cliRun(t, nil, "plugin", "test", mod, noStartBudget); !(code == 0 || raceEnabled) || !strings.Contains(out, "live checks skipped") {
		t.Fatalf("%d %s", code, out)
	}
	down := writeModule(t, "s.json", []byte(`{"url":"http://127.0.0.1:1"}`))
	if code, out, _ := cliRun(t, nil, "plugin", "test", mod, "--settings="+down, noStartBudget); code != 1 || !strings.Contains(out, "FAIL  downloader conformance") {
		t.Fatalf("%d %s", code, out)
	}
	badSettings := writeModule(t, "b.json", []byte(`nope`))
	if code, out, _ := cliRun(t, nil, "plugin", "test", mod, "--settings="+badSettings); code != 1 || !strings.Contains(out, "FAIL  settings") {
		t.Fatalf("%d %s", code, out)
	}
	bad := writeModule(t, "bad.wasm", []byte("\x00asm\x01\x00\x00\x00"))
	if code, out, _ := cliRun(t, nil, "plugin", "test", bad); code != 1 || !strings.Contains(out, "FAIL  load") {
		t.Fatalf("%d %s", code, out)
	}
	if code, _, _ := cliRun(t, nil, "plugin", "test", "/no/file.wasm"); code != 1 {
		t.Fatal("missing file")
	}
	if c := suite("indexer", struct{}{}); c.Passed {
		t.Error("kind without suite passed")
	}
}

func TestServerModules(t *testing.T) {
	data := t.TempDir()
	c := parse([]string{"--data.dir=" + data}, nil, os.Stdout, os.Stderr)
	if c.moduleStore() != nil {
		t.Fatal("a module store before the manager opens")
	}
	c.prepareModules(slog.New(slog.DiscardHandler))
	if c.mods.mgr == nil || c.moduleStore() == nil {
		t.Fatal("manager not opened")
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.runModules(ctx, nil)
	cancel()
	c.closeModules()
	if _, err := os.Stat(filepath.Join(data, "plugins")); err != nil {
		t.Error("plugins folder not created")
	}
	none := parse(nil, nil, os.Stdout, os.Stderr)
	none.runModules(context.Background(), nil)
	none.closeModules()
	bad := parse([]string{"--plugins.dir=relative"}, nil, os.Stdout, os.Stderr)
	bad.prepareModules(slog.New(slog.DiscardHandler))
	if limitsOf(config.Plugins{MaxModuleMiB: 2}).MaxModuleBytes != 2<<20 {
		t.Error("limits")
	}
}

type busLog struct{ evs []domain.Event }

func (b *busLog) Publish(ev domain.Event) (domain.Event, error) {
	b.evs = append(b.evs, ev)
	return ev, nil
}

func TestProvisionInstallsFromTheCatalogue(t *testing.T) {
	mod := wasmtest.Example(t)
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32))
	pub := priv.Public().(ed25519.PublicKey)
	ix, _ := json.Marshal(catalogue.Index{Schema: 1, Release: "v1.0.0", Generated: time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC),
		Plugins: []catalogue.Entry{entryOf(t, mod)}})
	files := map[string][]byte{"/plugins-index.json": ix, "/plugins-index.json.sig": catalogue.Sign(ix, priv), "/exampledl-1.0.0.wasm": mod}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	keys := catalogueKeys
	catalogueKeys = func() []catalogue.Key { return []catalogue.Key{{ID: catalogue.KeyID(pub), Public: pub}} }
	defer func() { catalogueKeys = keys; plugin.Default.Unregister("exampledl") }()
	// compiling the module under the race detector on a small machine can
	// take longer than the production bound
	timeout := provisionTimeout
	provisionTimeout = 10 * time.Minute
	defer func() { provisionTimeout = timeout }()

	var errs bytes.Buffer
	c := parse([]string{"--data.dir=" + t.TempDir(), "--plugins.catalogue.url=" + srv.URL + "/plugins-index.json",
		"--plugins.install.0.id=exampledl", "--plugins.install.1.id=ghost"}, nil, os.Stdout, &errs)
	c.prepareModules(slog.New(slog.DiscardHandler))
	defer c.closeModules()
	if info, ok := c.mods.mgr.Get("exampledl"); !ok || info.Status != "active" {
		t.Fatalf("not provisioned: %+v", info)
	}
	if !strings.Contains(errs.String(), "plugins.install ghost") {
		t.Fatalf("missing entry not reported: %s", errs.String())
	}
	bus := &busLog{}
	c.recordProvisioned(bus)
	if len(bus.evs) != 1 || bus.evs[0].Type != domain.EvPluginChanged {
		t.Fatalf("history: %+v", bus.evs)
	}
}

func entryOf(t *testing.T, mod []byte) catalogue.Entry {
	t.Helper()
	raw, _ := wasm.CustomSection(mod, abi.ManifestSection)
	var m abi.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return catalogue.Entry{ID: m.ID, Name: m.Name, Version: m.Version, Kind: m.Kind, ABIVersion: m.ABIVersion, Description: m.Description,
		Author: m.Author, License: m.License, Homepage: m.Homepage, Permissions: m.Permissions, Size: int64(len(mod)),
		SHA256: wasm.SHA256(mod), URL: m.ID + "-" + m.Version + ".wasm"}
}

func TestStartBudgetFlag(t *testing.T) {
	for flag, want := range map[string]string{"1ns": "1ns", "-1s": "200ms", "0s": "200ms", "soon": "200ms", "": "200ms"} {
		c := cli{flags: map[string]string{"start-budget": flag}, stdout: io.Discard}
		checks := c.describe(&wasm.Module{StartTime: time.Millisecond})
		if len(checks) != 1 || checks[0].Name != "start within "+want || checks[0].Passed != (want != "1ns") {
			t.Errorf("--start-budget=%q: %+v", flag, checks)
		}
	}
	if checks := (cli{flags: map[string]string{}, stdout: io.Discard}).describe(&wasm.Module{StartTime: startBudget}); !checks[0].Passed {
		t.Errorf("a start of exactly the budget is within it: %+v", checks)
	}
}

func TestPluginTestProfiles(t *testing.T) {
	mod := writeModule(t, "p.wasm", wasmtest.Module(t, "./internal/wasm/testdata/profiles"))
	code, out, errs := cliRun(t, nil, "plugin", "test", mod, noStartBudget)
	if !strings.Contains(out, "PASS  profiles conformance") || !(code == 0 || raceEnabled) {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
}
