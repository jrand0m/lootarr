// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestFreeSearchIsMountedAndAsksAnew(t *testing.T) {
	e := newAskedEnv(t)
	jobs := len(e.jobs.List())
	srv := testkit.Serve(t, func(m testkit.Mux) {
		for _, mount := range e.a.Mounts() {
			mount(api.Mounter(m))
		}
	})
	for range 2 {
		code, body := testkit.Do(t, srv, "GET", "/api/v1/search/releases?q=example", "")
		if code != 200 || !strings.Contains(body, `"state":"ok"`) || !strings.Contains(body, `"summary":`) || !strings.Contains(body, `"indexers":2`) {
			t.Fatalf("%d %s", code, body)
		}
	}
	if e.asked != 4 {
		t.Fatalf("every free search asks every indexer: %d", e.asked)
	}
	if len(e.jobs.List()) != jobs {
		t.Fatal("free search runs no background job")
	}
}
