// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func call(t *testing.T, h http.Handler, path string) (int, map[string]any, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m, rec.Header()
}

func TestGateAnswersHealthWhileStartingAndServesNothingElse(t *testing.T) {
	g := NewGate("/c", "1.2.3")
	g.Phase("backing up the database (40%)")
	code, m, _ := call(t, g, "/c/api/v1/health")
	if code != 503 || m["status"] != "starting" || m["phase"] != "backing up the database (40%)" || m["version"] != "1.2.3" {
		t.Fatalf("readiness while starting: %d %v", code, m)
	}
	if code, m, _ := call(t, g, "/c/api/v1/health/live"); code != 200 || m["status"] != "starting" || m["phase"] == nil {
		t.Fatalf("liveness while starting: %d %v", code, m)
	}
	for _, p := range []string{"/c/api/v1/firstrun", "/c/", "/api/v1/health", "/c/api/v1/health/integrations"} {
		code, m, hdr := call(t, g, p)
		if code != 503 || errCode(m) != "starting" || hdr.Get("Retry-After") == "" {
			t.Errorf("%s while starting: %d %v %v", p, code, m, hdr)
		}
	}
	g.Open(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for _, p := range []string{"/c/api/v1/health", "/c/api/v1/health/live", "/c/api/v1/firstrun"} {
		if code, _, _ := call(t, g, p); code != http.StatusTeapot {
			t.Errorf("%s after start: %d, want the full handler", p, code)
		}
	}
}

func TestGateWithoutBasePath(t *testing.T) {
	g := NewGate("", "v")
	if code, m, _ := call(t, g, "/api/v1/health/live"); code != 200 || m["phase"] != "starting" {
		t.Fatalf("%d %v", code, m)
	}
}
