package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
