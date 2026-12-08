// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func peerRowOf(t *testing.T, d *Deps, id string) store.FedPeer {
	t.Helper()
	rows, err := d.Store.Peers(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.NodeID == id {
			return r
		}
	}
	return store.FedPeer{}
}

func helloFrom(protocol string) string {
	return `{"node":"ee","protocol":"` + protocol + `","mode":"observed-remove","kinds":["movie"],"vector":{},"future":{"x":1}}`
}

func TestAnUnknownMajorVersionIsRefusedAndPausesThePeer(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	resp := call(t, srv, http.MethodPost, "/federation/v1/hello", "ee", "token-ee", helloFrom("2.0"))
	if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "version_unsupported" {
		t.Fatalf("%d", resp.StatusCode)
	}
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "config: ") || !strings.Contains(got, "2.0") {
		t.Fatalf("health %q", got)
	}
	if row := peerRowOf(t, d, "ee"); row.Paused != pauseVersion {
		t.Fatalf("peer row %+v", row)
	}
	resp = call(t, srv, http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", deltasBody(t))
	if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "version_unsupported" {
		t.Fatalf("a paused peer's changes: %d", resp.StatusCode)
	}
	resp = call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{"vector":{}}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("a paused peer's sync: %d", resp.StatusCode)
	}
	resp = call(t, srv, http.MethodPost, "/federation/v1/hello", "ee", "token-ee", helloFrom("1.7"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a newer minor version with unknown fields: %d %s", resp.StatusCode, bodyOf(t, resp))
	}
	if row := peerRowOf(t, d, "ee"); row.Paused != "" || d.Health.(*healthLog).of(eeRef) != "ok" {
		t.Fatalf("not resumed: %+v", row)
	}
}

func TestAMalformedVersionIsUnsupported(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/hello", "ee", "token-ee", helloFrom("one"))
	if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "version_unsupported" {
		t.Fatalf("%d", resp.StatusCode)
	}
}

// pausedRound runs a round against p and checks the peer ends paused for
// reason with a health error of class, having only said hello.
func pausedRound(t *testing.T, p *fakePeer, reason, class string) (*Service, *Deps) {
	t.Helper()
	s, d := syncedWith(t, p)
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, class+": ") {
		t.Fatalf("health %q", got)
	}
	if row := peerRowOf(t, d, "ee"); row.Paused != reason {
		t.Fatalf("peer row %+v", row)
	}
	if got := p.requests(); got != "/federation/v1/hello" {
		t.Fatalf("requests of a paused round: %s", got)
	}
	if armed := d.Clock.(*manualClock).armed(); len(armed) != 0 {
		t.Fatalf("a paused peer is retried by timer: %v", armed)
	}
	return s, d
}

func TestAPeerAnsweringWithAnotherMajorVersionIsPaused(t *testing.T) {
	p := newFakePeer(t)
	p.answer = func(h *Hello) { h.Protocol = "2.1" }
	pausedRound(t, p, pauseVersion, "config")
}

func TestAPeerRefusingOurVersionIsPaused(t *testing.T) {
	p := newFakePeer(t)
	p.refuse = &apiError{http.StatusConflict, "version_unsupported", "this node speaks 2.0"}
	s, d := pausedRound(t, p, pauseVersion, "config")
	if got := d.Health.(*healthLog).of(eeRef); !strings.Contains(got, "this node speaks 2.0") {
		t.Fatalf("health %q", got)
	}
	p.refuse = nil
	_ = s.SyncAll(bg)
	if row := peerRowOf(t, d, "ee"); row.Paused != "" || !strings.Contains(p.requests(), "/federation/v1/sync") {
		t.Fatalf("not resumed: %+v %s", row, p.requests())
	}
}

func TestAPeerAnsweringAsAnotherNodeIsPaused(t *testing.T) {
	p := newFakePeer(t)
	p.answer = func(h *Hello) { h.Node = "ff" }
	pausedRound(t, p, pauseIdentity, "identity_mismatch")
}

func TestNothingIsPushedToAPausedPeer(t *testing.T) {
	p := newFakePeer(t)
	p.answer = func(h *Hello) { h.Node = "ff" }
	s, d := pausedRound(t, p, pauseIdentity, "identity_mismatch")
	if _, err := s.mergeLocalForTest(remoteWriter("sa", 1).Add(mustKey(t, "movie:tmdb:603"))); err != nil {
		t.Fatal(err)
	}
	s.schedulePush()
	afterPushDelay(s, d)
	if got := p.requests(); got != "/federation/v1/hello" {
		t.Fatalf("pushed to a paused peer: %s", got)
	}
}
