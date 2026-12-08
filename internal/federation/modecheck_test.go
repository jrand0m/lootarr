// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

func TestAHelloInAnotherModeIsRefusedAndPausesThePeer(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	hello := func(mode string) *http.Response {
		return call(t, srv, http.MethodPost, "/federation/v1/hello", "ee", "token-ee",
			`{"node":"ee","protocol":"1.0","mode":"`+mode+`","kinds":["movie"],"vector":{}}`)
	}
	resp := hello("grow-only")
	if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "mode_mismatch" {
		t.Fatalf("%d", resp.StatusCode)
	}
	got := d.Health.(*healthLog).of(eeRef)
	if !strings.HasPrefix(got, "config: ") || !strings.Contains(got, "grow-only") || !strings.Contains(got, "observed-remove") {
		t.Fatalf("health %q does not name both modes", got)
	}
	if row := peerRowOf(t, d, "ee"); row.Paused != pauseMode {
		t.Fatalf("peer row %+v", row)
	}
	resp = call(t, srv, http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", deltasBody(t))
	if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "mode_mismatch" {
		t.Fatalf("a paused peer's changes: %d", resp.StatusCode)
	}
	if resp := hello("observed-remove"); resp.StatusCode != http.StatusOK {
		t.Fatalf("matching modes again: %d", resp.StatusCode)
	}
	if row := peerRowOf(t, d, "ee"); row.Paused != "" {
		t.Fatalf("not resumed: %+v", row)
	}
}

func TestAPeerAnsweringInAnotherModeIsPaused(t *testing.T) {
	p := newFakePeer(t)
	p.answer = func(h *Hello) { h.Mode = crdt.GrowOnly }
	_, d := pausedRound(t, p, pauseMode, "config")
	if got := d.Health.(*healthLog).of(eeRef); !strings.Contains(got, "grow-only") || !strings.Contains(got, "observed-remove") {
		t.Fatalf("health %q does not name both modes", got)
	}
}

func TestAPeerRefusingOurModeIsPaused(t *testing.T) {
	p := newFakePeer(t)
	p.refuse = &apiError{http.StatusConflict, "mode_mismatch", "sa runs observed-remove, ee runs grow-only"}
	pausedRound(t, p, pauseMode, "config")
}
