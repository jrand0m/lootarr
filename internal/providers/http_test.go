// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/profiles"
)

type mounter struct{ *http.ServeMux }

func (m mounter) Handle(p string, h http.HandlerFunc) { m.ServeMux.HandleFunc(p, h) }

func serve(t *testing.T, e *env) func(method, path, body string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	e.svc.Mount(mounter{mux})
	return func(method, path, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func TestHTTPFlow(t *testing.T) {
	e := newEnv(t)
	do := serve(t, e)
	if code, body := do("GET", "/api/v1/profile-providers", ""); code != 200 || len(body["items"].([]any)) != 1 {
		t.Fatalf("list %d %v", code, body)
	}
	if code, body := do("GET", "/api/v1/profile-providers/fakeprov/describe", ""); code != 200 || body["dataVersion"] != "d1" {
		t.Fatalf("describe %d %v", code, body)
	}
	code, pv := do("POST", "/api/v1/profile-providers/fakeprov/preview", `{"settings":{"sizes":["low"]}}`)
	if code != 200 || pv["planId"] == "" {
		t.Fatalf("preview %d %v", code, pv)
	}
	if code, body := do("PUT", "/api/v1/profile-providers/fakeprov", `{"settings":{"sizes":["low"]},"planId":"stale"}`); code != 409 ||
		body["error"].(map[string]any)["code"] != "planChanged" || body["preview"] == nil {
		t.Fatalf("stale save %d %v", code, body)
	}
	if code, body := do("PUT", "/api/v1/profile-providers/fakeprov", `{"settings":{"sizes":["low"]},"planId":"`+pv["planId"].(string)+`"}`); code != 200 {
		t.Fatalf("save %d %v", code, body)
	}
	if code, body := do("GET", "/api/v1/profile-providers/fakeprov", ""); code != 200 || body["profiles"] != 1.0 {
		t.Fatalf("detail %d %v", code, body)
	}
	if code, body := do("POST", "/api/v1/profile-providers/fakeprov/preview", `{"settings":{"sizes":["giant"]}}`); code != 422 || body["fields"] == nil {
		t.Fatalf("invalid %d %v", code, body)
	}
	if code, _ := do("GET", "/api/v1/profile-providers/nope", ""); code != 404 {
		t.Fatalf("missing %d", code)
	}
	if code, body := do("PUT", "/api/v1/profile-providers/fakeprov", `{"settings":{"mode":"garbage"},"planId":"x"}`); code != 502 || body["problems"] == nil {
		t.Fatalf("garbage %d %v", code, body)
	}
	if code, _ := do("POST", "/api/v1/profile-providers/fakeprov/apply", `{"planId":"x"}`); code != 409 {
		t.Fatalf("stale apply %d", code)
	}
	if code, _ := do("PUT", "/api/v1/profile-providers/fakeprov", `nope`); code != 400 {
		t.Fatalf("bad body %d", code)
	}
}

func TestWriteErrStatuses(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{{ErrLocked, 403}, {ErrNoPlan, 409}, {profiles.ApplyError{}, 409}, {errors.New("x"), 500}, {profiles.ErrNotFound, 404}}
	for _, c := range cases {
		w := httptest.NewRecorder()
		writeErr(w, c.err)
		if w.Code != c.want {
			t.Errorf("%v: %d, want %d", c.err, w.Code, c.want)
		}
	}
}
