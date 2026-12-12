// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func serve(t *testing.T, f *fixture) func(method, path, body string) (int, string) {
	srv := testkit.Serve(t, func(m testkit.Mux) { f.admin.Mount(m) })
	return func(method, path, body string) (int, string) { return testkit.Do(t, srv, method, path, body) }
}

func TestListOverHTTP(t *testing.T) {
	f := newFixture(t, "")
	do := serve(t, f)
	code, body := do("GET", "/api/v1/rules", "")
	var got struct {
		Items    []RuleView `json:"items"`
		Acted24h int        `json:"acted24h"`
	}
	if err := json.Unmarshal([]byte(body), &got); code != 200 || err != nil || len(got.Items) != 3 || got.Items[0].ID != "purge" {
		t.Fatal(code, body)
	}
	for _, key := range []string{`"acted24h":0`, `"source":"default"`, `"runNow":{"available":true}`, `"intervalSeconds":86400`,
		`"defaultMode":"dry-run"`, `"trigger":"when an upgrade replaces a file"`} {
		if !strings.Contains(body, key) {
			t.Errorf("lacks %s: %s", key, body)
		}
	}
}

func TestModeOverHTTP(t *testing.T) {
	f := newFixture(t, "automation:\n  rules:\n    dead:\n      mode: live\n")
	do := serve(t, f)
	if code, body := do("PUT", "/api/v1/rules/purge/mode", `{"mode":"live"}`); code != 200 || !strings.Contains(body, `"source":"stored"`) {
		t.Fatal(code, body)
	}
	if code, body := do("DELETE", "/api/v1/rules/purge/mode", ""); code != 200 || !strings.Contains(body, `"source":"default"`) {
		t.Fatal(code, body)
	}
	cases := []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"PUT", "/api/v1/rules/purge/mode", `{"mode":"maybe"}`, 400, `"field":"mode"`},
		{"PUT", "/api/v1/rules/purge/mode", `{`, 400, `"bad_request"`},
		{"PUT", "/api/v1/rules/ghost/mode", `{"mode":"live"}`, 404, `"field":"id"`},
		{"PUT", "/api/v1/rules/dead/mode", `{"mode":"off"}`, 409, `"code":"managed"`},
		{"DELETE", "/api/v1/rules/dead/mode", "", 409, "automation.rules.dead.mode"},
		{"DELETE", "/api/v1/rules/ghost/mode", "", 404, `"not_found"`},
	}
	for _, c := range cases {
		if code, body := do(c.method, c.path, c.body); code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, code, body)
		}
	}
}

func TestRunNowOverHTTP(t *testing.T) {
	f := newFixture(t, "")
	do := serve(t, f)
	if code, body := do("POST", "/api/v1/rules/purge/run", ""); code != 202 || body != `{"job":"jobs.purge"}`+"\n" {
		t.Fatalf("%d %q", code, body)
	}
	for path, want := range map[string]string{"/api/v1/rules/replace/run": `"on_events"`, "/api/v1/rules/dead/run": `"job_paused"`,
		"/api/v1/rules/ghost/run": `"not_found"`} {
		if code, body := do("POST", path, ""); !strings.Contains(body, want) || code != map[bool]int{true: 404, false: 409}[want == `"not_found"`] {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	_, _ = f.admin.SetMode(ctx, "purge", "off", "user")
	if code, body := do("POST", "/api/v1/rules/purge/run", ""); code != 409 || !strings.Contains(body, `"rule_off"`) {
		t.Fatal(code, body)
	}
	_, _ = f.admin.SetMode(ctx, "purge", "live", "user")
	f.jobs.err = errBroken
	if code, _ := do("POST", "/api/v1/rules/purge/run", ""); code != 500 {
		t.Fatal(code)
	}
}

func TestRunsOverHTTP(t *testing.T) {
	f := newFixture(t, "")
	r := f.st.Rules()
	var ids []int64
	for i := range 3 {
		id, _ := r.StartRun(ctx, "purge", "dry-run", now.Add(time.Duration(i)*time.Minute))
		ids = append(ids, id)
	}
	_ = r.FinishRun(ctx, ids[0], map[string]int{"would-act": 6}, now)
	gone, _ := r.StartRun(ctx, "retired", "live", now)
	do := serve(t, f)
	code, body := do("GET", "/api/v1/rules/runs?rule=purge&limit=2", "")
	var page struct {
		Items      []rules.RunView `json:"items"`
		NextCursor string          `json:"nextCursor"`
	}
	if err := json.Unmarshal([]byte(body), &page); code != 200 || err != nil || len(page.Items) != 2 || page.Items[0].ID != ids[2] ||
		page.NextCursor != strconv.FormatInt(ids[1], 10) || page.Items[0].Status != rules.RunInterrupted {
		t.Fatal(code, body)
	}
	code, body = do("GET", "/api/v1/rules/runs?rule=purge&cursor="+page.NextCursor, "")
	if code != 200 || !strings.Contains(body, `"status":"finished"`) || strings.Contains(body, "nextCursor") {
		t.Fatal(code, body)
	}
	for path, want := range map[string]int{"/api/v1/rules/runs": 400, "/api/v1/rules/runs?rule=purge&limit=0": 400,
		"/api/v1/rules/runs/999": 404, "/api/v1/rules/runs/x": 400} {
		if code, body := do("GET", path, ""); code != want {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	if _, body := do("GET", "/api/v1/rules/runs", ""); !strings.Contains(body, `"field":"rule"`) {
		t.Fatal(body)
	}
	code, body = do("GET", "/api/v1/rules/runs/"+strconv.FormatInt(ids[0], 10), "")
	if code != 200 || !strings.Contains(body, `"status":"finished"`) || !strings.Contains(body, `"rule":{"id":"purge"`) ||
		!strings.Contains(body, `"would-act":6`) {
		t.Fatal(code, body)
	}
	code, body = do("GET", "/api/v1/rules/runs/"+strconv.FormatInt(gone, 10), "")
	if code != 200 || strings.Contains(body, `"rule":`) || !strings.Contains(body, `"ruleId":"retired"`) {
		t.Fatal(code, body)
	}
}
