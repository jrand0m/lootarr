// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package migrate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// sourcesConfig loads a config whose migration sources come from env, with
// each key given as a reference to another variable holding testKey.
func sourcesConfig(t *testing.T, sources map[string][2]string) *config.Config {
	t.Helper()
	environ := []string{"SOURCE_KEY=" + testKey}
	for name, s := range sources {
		up := "LOOTARR_MIGRATION_SOURCES_" + strings.ToUpper(name) + "_"
		environ = append(environ, up+"TYPE="+s[0], up+"URL="+s[1], up+"APIKEY=${env:SOURCE_KEY}")
	}
	getenv := func(k string) (string, bool) {
		for _, kv := range environ {
			if n, v, _ := strings.Cut(kv, "="); n == k {
				return v, true
			}
		}
		return "", false
	}
	cfg, err := config.LoadFrom(config.Source{Kind: config.SourceEnv}, config.Inputs{Environ: environ,
		Resolver: config.Resolver{Getenv: getenv}}, plugin.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestEveryConfigSourceTypeIsAnApp(t *testing.T) {
	for _, ty := range config.MigrationSourceTypes {
		if _, err := ParseApp(ty); err != nil {
			t.Errorf("%s: %v", ty, err)
		}
	}
}

func TestConfiguredSourcesListWithoutTheKey(t *testing.T) {
	cfg := sourcesConfig(t, map[string][2]string{"tv": {"sonarr", "http://sonarr:8989/"}, "indexers": {"prowlarr", "http://p:9696"}})
	list := ConfiguredSources(cfg)
	if len(list) != 2 || list[0].Name != "indexers" || list[1].Name != "tv" {
		t.Fatalf("sorted by name: %+v", list)
	}
	tv := list[1]
	if tv.App != Sonarr || tv.URL != "http://sonarr:8989" {
		t.Fatalf("%+v", tv)
	}
	if tv.ManagedBy.APIKey == nil || tv.ManagedBy.APIKey.Name != "LOOTARR_MIGRATION_SOURCES_TV_APIKEY" ||
		tv.ManagedBy.APIKey.Key != "migration.sources.tv.apiKey" || tv.ManagedBy.URL == nil || tv.ManagedBy.URL.Key != "migration.sources.tv.url" {
		t.Fatalf("markers: %+v %+v", tv.ManagedBy.URL, tv.ManagedBy.APIKey)
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), testKey) || strings.Contains(string(b), "SOURCE_KEY") || !strings.Contains(string(b), `"managedBy":{"url":`) {
		t.Fatalf("listing: %s", b)
	}
	if got := ConfiguredSources(nil); got == nil || len(got) != 0 {
		t.Fatalf("no config: %#v", got)
	}
}

func TestConfiguredEndpointResolvesByName(t *testing.T) {
	cfg := sourcesConfig(t, map[string][2]string{"tv": {"sonarr", "http://user:pw@sonarr:8989/base/"}, "music": {"lidarr", "http://lidarr:8686"}})
	ep, err := ConfiguredEndpoint(cfg, "tv")
	if err != nil || ep.App != Sonarr || ep.URL.String() != "http://sonarr:8989/base" || ep.Key.Reveal() != testKey {
		t.Fatalf("%+v %v", ep, err)
	}
	_, err = ConfiguredEndpoint(cfg, "movies")
	if !errors.Is(err, ErrUnknownSource) || !strings.Contains(err.Error(), `"movies"`) || !strings.Contains(err.Error(), "music, tv") {
		t.Fatalf("unknown: %v", err)
	}
	one := sourcesConfig(t, map[string][2]string{"tv": {"sonarr", "http://sonarr:8989"}})
	if _, err := ConfiguredEndpoint(one, "movies"); err == nil || !strings.Contains(err.Error(), "(configured: tv)") {
		t.Fatalf("one configured source: %v", err)
	}
	if _, err := ConfiguredEndpoint(nil, "tv"); !errors.Is(err, ErrUnknownSource) || !strings.Contains(err.Error(), "none") {
		t.Fatalf("no config: %v", err)
	}
}

func TestResolveSourceTakesANameOrTypedFieldsNotBoth(t *testing.T) {
	cfg := sourcesConfig(t, map[string][2]string{"tv": {"sonarr", "http://sonarr:8989"}})
	if ep, err := resolveSource(cfg, sourceBody{Source: "tv"}, true); err != nil || ep.Key.Reveal() != testKey {
		t.Fatalf("by name: %+v %v", ep, err)
	}
	for _, b := range []sourceBody{{Source: "tv", App: "sonarr"}, {Source: "tv", URL: "http://x"}, {Source: "tv", APIKey: NewSecret("k")}} {
		if _, err := resolveSource(cfg, b, false); err == nil || !strings.Contains(err.Error(), "either") {
			t.Errorf("%+v: %v", b, err)
		}
	}
	if ep, err := resolveSource(cfg, sourceBody{App: "radarr", URL: "http://r"}, false); err != nil || ep.App != Radarr || !ep.Key.Empty() {
		t.Fatalf("typed check: %+v %v", ep, err)
	}
	if _, err := resolveSource(cfg, sourceBody{App: "radarr", URL: "http://r"}, true); err == nil {
		t.Fatal("a typed run source needs its key")
	}
}

func TestHTTPConfiguredSourcesEndToEnd(t *testing.T) {
	r := newRig(t, "aaaa")
	var logs bytes.Buffer
	r.svc.d.Log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg := sourcesConfig(t, map[string][2]string{"tv": {"sonarr", r.sonarr.srv.URL}, "movies": {"radarr", r.radarr.srv.URL},
		"indexers": {"prowlarr", r.prowlarr.srv.URL}})
	r.svc.d.Config = func() *config.Config { return cfg }
	srv := serve(t, r)
	var seen []string

	resp, err := http.Get(srv.URL + "/api/v1/migration/sources")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	seen = append(seen, string(b))
	var listed struct{ Items []ConfiguredSource }
	if resp.StatusCode != 200 || json.Unmarshal(b, &listed) != nil || len(listed.Items) != 3 || listed.Items[2].Name != "tv" ||
		listed.Items[2].URL != r.sonarr.srv.URL || listed.Items[2].ManagedBy.APIKey == nil {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}

	code, m := postJSON(t, srv.URL+"/api/v1/migration/check/source", `{"source":"tv"}`)
	seen = append(seen, toJSON(m))
	if code != 200 || m["state"] != string(CheckReachable) || m["app"] != "sonarr" {
		t.Fatalf("check by name: %d %v", code, m)
	}
	code, m = postJSON(t, srv.URL+"/api/v1/migration/check/paths", `{"sources":[{"source":"tv"},{"source":"indexers"}],"fromPrefix":"/data/media","toPrefix":"/x"}`)
	seen = append(seen, toJSON(m))
	if code != 200 || len(m["sources"].([]any)) != 0 {
		t.Fatalf("paths by name: %d %v", code, m)
	}

	body := `{"sources":[{"source":"tv"},{"source":"movies"},{"source":"indexers"}],"pathRewrite":"/data/media:` + r.lib.root + `"}`
	lines := stream(t, srv.URL+"/api/v1/migration/plan", body)
	seen = append(seen, toJSON(lines))
	planned, _ := summary(t, lines)
	if len(planned.Sources) != 3 || planned.Counts[OutCreate] == 0 {
		t.Fatalf("plan by name: %+v", planned.Sources)
	}
	typed, _ := summary(t, stream(t, srv.URL+"/api/v1/migration/plan", r.body("")))
	if planned.PlanHash != typed.PlanHash {
		t.Fatal("a configured source plans exactly like the same source typed in")
	}
	lines = stream(t, srv.URL+"/api/v1/migration/apply", body[:len(body)-1]+`,"planHash":"`+planned.PlanHash+`","exclude":["radarr:movie:2"]}`)
	seen = append(seen, toJSON(lines))
	applied, changed := summary(t, lines)
	if changed || applied.Mode != "apply" || applied.Counts[OutCreate] == 0 {
		t.Fatalf("apply by name: %+v %v", applied.Counts, changed)
	}
	if e := entry(t, applied, "radarr:movie:2"); e.Outcome != OutSkip {
		t.Fatalf("a left-out entry is skipped: %+v", e)
	}
	runs, _ := r.svc.Runs(context.Background())
	seen = append(seen, toJSON(runs))

	for _, bad := range []string{`{"source":"nope"}`, `{"source":"tv","apiKey":"x"}`, `{"source":"tv","url":"http://x"}`} {
		if code, m := postJSON(t, srv.URL+"/api/v1/migration/check/source", bad); code != 400 {
			t.Errorf("check %s: %d %v", bad, code, m)
		}
		if code, _ := postJSON(t, srv.URL+"/api/v1/migration/plan", `{"sources":[`+bad+`]}`); code != 400 {
			t.Errorf("plan %s: %d", bad, code)
		}
		if code, _ := postJSON(t, srv.URL+"/api/v1/migration/check/paths", `{"sources":[`+bad+`]}`); code != 400 {
			t.Errorf("paths %s: %d", bad, code)
		}
	}
	typedNoKey := `{"app":"sonarr","url":"` + r.sonarr.srv.URL + `"}`
	if code, _ := postJSON(t, srv.URL+"/api/v1/migration/plan", `{"sources":[`+typedNoKey+`]}`); code != 400 {
		t.Errorf("a typed run source needs its key: %d", code)
	}
	if code, _ := postJSON(t, srv.URL+"/api/v1/migration/check/paths", `{"sources":[`+typedNoKey+`]}`); code != 400 {
		t.Errorf("a typed path check source needs its key: %d", code)
	}
	if _, m := postJSON(t, srv.URL+"/api/v1/migration/check/source", `{"source":"nope"}`); !strings.Contains(toJSON(m), "nope") {
		t.Errorf("the refusal names the source: %v", m)
	}

	seen = append(seen, logs.String())
	if i := slices.IndexFunc(seen, func(s string) bool { return strings.Contains(s, testKey) }); i >= 0 {
		t.Fatalf("the key leaked in output %d: %.300s", i, seen[i])
	}
	r.sonarr.onlyGets(t)
}
