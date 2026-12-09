// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/plugins/rtorrent/fakexmlrpc"
	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/plugins/transmission/fakerpc"
)

// fixture is one recorded server a module's conformance run talks to.
type fixture struct {
	name     string
	handler  http.Handler
	settings func(url string) map[string]any
}

// The official modules pass `lootarr plugin test` against a recorded fake of
// every server version they support.
func TestOfficialModulesConformance(t *testing.T) {
	modules := map[string][]fixture{"./plugins/transmission": nil, "./plugins/rtorrent": nil}
	for _, v := range fakerpc.Versions {
		modules["./plugins/transmission"] = append(modules["./plugins/transmission"], fixture{"transmission " + v.Name,
			fakerpc.New(v, fakerpc.Options{Username: "u", Password: "p"}).Handler(),
			func(url string) map[string]any { return map[string]any{"url": url, "username": "u", "password": "p"} }})
	}
	for _, p := range fakexmlrpc.Profiles {
		modules["./plugins/rtorrent"] = append(modules["./plugins/rtorrent"], fixture{"rtorrent " + p.Name,
			fakexmlrpc.New(p, fakexmlrpc.Options{Username: "rt", Password: "pw"}).Handler(),
			func(url string) map[string]any {
				return map[string]any{"url": url + "/RPC2", "username": "rt", "password": "pw"}
			}})
	}
	for pkg, fixtures := range modules {
		mod := writeModule(t, "m.wasm", wasmtest.Module(t, pkg))
		for _, f := range fixtures {
			t.Run(f.name, func(t *testing.T) {
				srv := httptest.NewServer(f.handler)
				defer srv.Close()
				b, _ := json.Marshal(f.settings(srv.URL))
				settings := writeModule(t, "s.json", b)
				// A generous start budget: the race detector and parallel tests slow instantiation.
				code, out, errs := cliRun(t, nil, "plugin", "test", mod, "--settings="+settings, "--start-budget=5s")
				if !strings.Contains(out, "PASS  downloader conformance") || !(code == 0 || raceEnabled) {
					t.Fatalf("%d\n%s\n%s", code, out, errs)
				}
			})
		}
	}
}

// The Telegram module passes the chat-bot suite offline and, against the
// fake Bot API, live.
func TestTelegramModuleConformance(t *testing.T) {
	mod := writeModule(t, "telegram.wasm", wasmtest.Module(t, "./plugins/telegram"))
	code, out, errs := cliRun(t, nil, "plugin", "test", mod, "--start-budget=5s")
	if !strings.Contains(out, "PASS  chatbot conformance") || !strings.Contains(out, "live checks skipped") || !(code == 0 || raceEnabled) {
		t.Fatalf("offline: %d\n%s\n%s", code, out, errs)
	}
	fake := fakebot.New("1:TEST-ONLY")
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()
	b, _ := json.Marshal(map[string]any{"apiUrl": srv.URL, "token": "1:TEST-ONLY"})
	settings := writeModule(t, "s.json", b)
	code, out, errs = cliRun(t, nil, "plugin", "test", mod, "--settings="+settings, "--start-budget=5s")
	if !strings.Contains(out, "PASS  chatbot conformance") || strings.Contains(out, "skipped") || !(code == 0 || raceEnabled) {
		t.Fatalf("live: %d\n%s\n%s", code, out, errs)
	}
	if strings.Contains(out+errs, "TEST-ONLY") {
		t.Fatal("the token was printed")
	}
}

// A module copied into the plugins folder is installed before the
// configuration is checked, so an instance of it validates on the first start.
func TestADroppedInModuleValidatesItsInstancesOnTheFirstStart(t *testing.T) {
	data := t.TempDir()
	plugins := filepath.Join(data, "plugins")
	if err := os.MkdirAll(plugins, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"LOOTARR_DATA_DIR=" + data, "LOOTARR_PLUGINS_DIR=" + plugins,
		"LOOTARR_CHATBOTS_PHONE_TYPE=telegram", "LOOTARR_CHATBOTS_PHONE_TOKEN=1:TEST-ONLY"}
	code, out, errs := cliRun(t, env, "config", "validate")
	if code == 0 || !strings.Contains(errs, "install the plugin module first") {
		t.Fatalf("without the module: %d\n%s\n%s", code, out, errs)
	}
	if err := os.WriteFile(filepath.Join(plugins, "telegram.wasm"), wasmtest.Module(t, "./plugins/telegram"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := cliRun(t, env, "config", "validate"); code != 0 {
		t.Fatalf("with the module dropped in: %d\n%s\n%s", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(plugins, "telegram", "active")); err != nil {
		t.Fatal("the drop-in was not installed:", err)
	}
}

// Installing or refusing a dropped-in module happens before the configuration
// is read, and still shows in the log.
func TestADroppedInModuleInstallIsLogged(t *testing.T) {
	data := t.TempDir()
	plugins := filepath.Join(data, "plugins")
	if err := os.MkdirAll(plugins, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"LOOTARR_DATA_DIR=" + data, "LOOTARR_PLUGINS_DIR=" + plugins}
	if err := os.WriteFile(filepath.Join(plugins, "telegram.wasm"), wasmtest.Module(t, "./plugins/telegram"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugins, "broken.wasm"), []byte("not a module"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := cliRun(t, env, "config", "validate")
	if code != 0 {
		t.Fatalf("validate: %d\n%s\n%s", code, out, errs)
	}
	for _, want := range []string{"plugin module drop-in installing", "telegram.wasm", "plugin module installed", `"plugin":"telegram"`, "plugin module drop-in refused", "broken.wasm"} {
		if !strings.Contains(errs, want) {
			t.Errorf("the log lacks %q:\n%s", want, errs)
		}
	}
}
