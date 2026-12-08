// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestDownplayHTTP(t *testing.T) {
	e := newEnv()
	window(e)
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })
	steps := []struct {
		method, path, body string
		code               int
		has                string
	}{
		{"GET", "/api/v1/queue/order", "", 200, `"items":[{"id":1,"position":1}`},
		{"POST", "/api/v1/queue/downplay", `{"dryRun":true}`, 200, `"dryRun":true,"thresholdKiB":500,"downplayed":2,"promoted":2`},
		{"POST", "/api/v1/queue/downplay", `{"thresholdKiB":0.5}`, 400, "bad_request"},
		{"POST", "/api/v1/queue/downplay", `{"thresholdKiB":-1}`, 400, `"field":"thresholdKiB"`},
		{"POST", "/api/v1/queue/downplay", "", 200, `"downplayed":[{"id":2,"title":"tb","speed":0,"position":2}`},
	}
	for _, s := range steps {
		code, body := testkit.Do(t, srv, s.method, s.path, s.body)
		if code != s.code || !strings.Contains(body, s.has) {
			t.Errorf("%s %s %s: %d %s", s.method, s.path, s.body, code, body)
		}
	}
	if len(e.client.moves) != 4 {
		t.Fatalf("one live run: %v", e.client.moves)
	}
	e.st.allErr = errBoom
	for _, p := range []string{"GET /api/v1/queue/order", "POST /api/v1/queue/downplay"} {
		m, path, _ := strings.Cut(p, " ")
		if code, body := testkit.Do(t, srv, m, path, ""); code != 500 || !strings.Contains(body, "boom") {
			t.Errorf("%s: %d %s", p, code, body)
		}
	}
}
