// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
)

// alertingNode is "sa" with an unreachable peer ee and an alert after an
// hour; it holds one change ee lacks.
func alertingNode(t *testing.T) (*Service, *Deps, *manualClock) {
	t.Helper()
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	cfg.AlertAfter = time.Hour
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return offline{} } })
	if _, err := s.mergeLocalForTest(remoteWriter("sa", 1).Add(mustKey(t, "movie:tmdb:603"))); err != nil {
		t.Fatal(err)
	}
	return s, d, d.Clock.(*manualClock)
}

func TestAnUnreachablePeerAlertsOnlyAfterTheThreshold(t *testing.T) {
	s, d, clock := alertingNode(t)
	h := d.Health.(*healthLog)
	start := clock.Now()
	for _, at := range []time.Duration{0, 30 * time.Minute, 59 * time.Minute} {
		clock.fire(start.Add(at))
		_ = s.SyncAll(bg)
		if got := h.of(eeRef); got != "" {
			t.Fatalf("after %v the health says %q", at, got)
		}
	}
	if row := peerRowOf(t, d, "ee"); !strings.Contains(row.LastError, "offline") {
		t.Fatalf("the peer row lost the error: %+v", row)
	}
	clock.fire(start.Add(61 * time.Minute))
	_ = s.SyncAll(bg)
	got := h.of(eeRef)
	if !strings.HasPrefix(got, "unreachable: ") || !strings.Contains(got, "offline") || !strings.Contains(got, "1 change") {
		t.Fatalf("after the threshold the health says %q", got)
	}
}

func TestAPeerThatRecoversIsHealthyAndItsOutageStartsAfresh(t *testing.T) {
	s, d, clock := alertingNode(t)
	p := newFakePeer(t)
	cfg := s.d.Config()
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan = p.srv.URL, true
	cfg.Peers["ee"] = pe
	s.d.Config = func() config.Federation { return cfg }
	down := true
	s.d.HTTP = func(string) Doer {
		if down {
			return offline{}
		}
		return p.srv.Client()
	}
	start := clock.Now()
	_ = s.SyncAll(bg)
	down = false
	clock.fire(start.Add(2 * time.Hour))
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); got != "ok" {
		t.Fatalf("after recovery %q", got)
	}
	down = true
	clock.fire(start.Add(2*time.Hour + time.Minute))
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); got != "ok" {
		t.Fatalf("a new outage alerted at once: %q", got)
	}
}

func TestAProblemOnlyTheOwnerCanFixIsReportedAtOnce(t *testing.T) {
	p := newFakePeer(t)
	p.answer = func(h *Hello) { h.Node = "ff" }
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	cfg.AlertAfter = time.Hour
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan = p.srv.URL, true
	cfg.Peers["ee"] = pe
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return p.srv.Client() } })
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "identity_mismatch: ") {
		t.Fatalf("health %q", got)
	}
}

func TestTheOutageTextCountsChanges(t *testing.T) {
	for n, want := range map[int]string{0: "0 changes", 1: "1 change", 2: "2 changes"} {
		if got := changesText(n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}
