// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const radarrKey = "radarr-key-from-a-secret"

// fakeRadarr serves a one-movie library whose file lies in root, and
// records the API key of every request.
type fakeRadarr struct {
	srv  *httptest.Server
	mu   sync.Mutex
	keys []string
}

func newRadarr(t *testing.T, root string) *fakeRadarr {
	f := &fakeRadarr{}
	file := filepath.Join(root, "Film (2020)", "film.mkv")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.keys = append(f.keys, r.Header.Get("X-Api-Key"))
		f.mu.Unlock()
		if r.Method != http.MethodGet || r.Header.Get("X-Api-Key") != radarrKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body any = []any{}
		switch {
		case r.URL.Path == "/api/v3/system/status":
			body = map[string]any{"appName": "Radarr", "version": "5.2.0"}
		case r.URL.Path == "/api/v3/movie":
			body = []any{map[string]any{"id": 1, "title": "Film", "year": 2020, "tmdbId": 550, "path": filepath.Dir(file),
				"rootFolderPath": root, "monitored": true, "minimumAvailability": "released",
				"movieFile": map[string]any{"id": 2, "path": file, "size": 1, "quality": map[string]any{"quality": map[string]any{"name": "Bluray-1080p"}}}}}
		case r.URL.Path == "/api/v3/config/naming":
			body = map[string]any{"renameMovies": true}
		case r.URL.Path == "/api/v3/rootfolder":
			body = []any{map[string]any{"id": 1, "path": root}}
		case r.URL.Query().Get("page") != "":
			body = map[string]any{"records": []any{}}
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeRadarr) sawKey() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.keys {
		if k == radarrKey {
			return true
		}
	}
	return false
}

// summaryOf reads the report from the last line of a plan or apply stream.
func summaryOf(t *testing.T, stream string) (hash string, counts map[string]int) {
	t.Helper()
	var last string
	sc := bufio.NewScanner(strings.NewReader(stream))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		last = sc.Text()
	}
	var line struct {
		Summary struct {
			Report struct {
				PlanHash string         `json:"planHash"`
				Counts   map[string]int `json:"counts"`
			} `json:"report"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(last), &line); err != nil {
		t.Fatalf("%v: %s", err, stream)
	}
	return line.Summary.Report.PlanHash, line.Summary.Report.Counts
}

func TestMigrationFromAConfiguredSource(t *testing.T) {
	s := start(t, nil)
	radarr := newRadarr(t, s.shelf)
	t.Setenv("RADARR_API_KEY", radarrKey)
	cfg := s.load(t, s.yaml+"migration:\n  sources:\n    home:\n      type: radarr\n      url: "+radarr.srv.URL+"\n      apiKey: ${env:RADARR_API_KEY}\n")
	s.cfg.Store(cfg)
	s.app.OnConfig(cfg)
	var answers []string
	call := func(method, path, body string, want int) string {
		t.Helper()
		code, out := s.call(t, method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", method, path, code, out)
		}
		answers = append(answers, out)
		return out
	}

	var listed struct {
		Items []struct {
			Name, App, URL string
			ManagedBy      struct {
				APIKey struct{ Key, Kind, File string }
			}
		}
	}
	_ = json.Unmarshal([]byte(call("GET", "/api/v1/migration/sources", "", 200)), &listed)
	if len(listed.Items) != 1 || listed.Items[0].Name != "home" || listed.Items[0].App != "radarr" || listed.Items[0].URL != radarr.srv.URL ||
		listed.Items[0].ManagedBy.APIKey.Key != "migration.sources.home.apiKey" || listed.Items[0].ManagedBy.APIKey.File != s.path {
		t.Fatalf("listing: %+v", listed.Items)
	}

	if out := call("POST", "/api/v1/migration/check/source", `{"source":"home"}`, 200); !strings.Contains(out, `"state":"reachable"`) {
		t.Fatalf("check: %s", out)
	}
	if !radarr.sawKey() {
		t.Fatal("the check did not use the configured key")
	}

	run := `{"sources":[{"source":"home"}],"scope":["library"]}`
	hash, counts := summaryOf(t, call("POST", "/api/v1/migration/plan", run, 200))
	if counts["create"] == 0 {
		t.Fatalf("plan: %v", counts)
	}
	_, counts = summaryOf(t, call("POST", "/api/v1/migration/apply", run[:len(run)-1]+`,"planHash":"`+hash+`"}`, 200))
	if counts["create"] == 0 {
		t.Fatalf("apply: %v", counts)
	}
	if out := call("GET", "/api/v1/movies", "", 200); !strings.Contains(out, "Film") {
		t.Fatalf("the migrated movie is missing: %s", out)
	}

	call("POST", "/api/v1/migration/check/source", `{"source":"away"}`, 400)
	call("POST", "/api/v1/migration/plan", `{"sources":[{"source":"home","apiKey":"typed"}]}`, 400)

	call("GET", "/api/v1/migration/runs", "", 200)
	call("GET", "/api/v1/config/export", "", 200)
	call("GET", "/api/v1/config/export?format=env&full=true", "", 200)
	call("GET", "/api/v1/health/integrations", "", 200)
	call("GET", "/api/v1/health", "", 200)
	for i, a := range answers {
		if strings.Contains(a, radarrKey) {
			t.Fatalf("answer %d carries the key: %.300s", i, a)
		}
	}
}
