// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// noMovies is an empty movie library.
type noMovies struct{ Movies }

func (noMovies) Each(context.Context, func(domain.Movie) error) error { return nil }

func TestTheExperimentsAPIStartsAndListsBackfills(t *testing.T) {
	cfg := withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "ff", domain.KindMovie)
	ee := cfg.Peers["ee"]
	ee.Fallback.Held = policyAutomatic
	cfg.Peers["ee"] = ee
	s, _ := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return offline{} }; d.Movies = noMovies{} })
	s.Settle()
	srv := uiServer(t, s, nil)
	list := decode[[]ExperimentView](t, send(t, srv, http.MethodGet, "/api/v1/federation/experiments", ""))
	if len(list) != 1 || list[0].Peer != "ee" || list[0].Kind != domain.KindMovie {
		t.Fatalf("the backfilling pair starts its clock by itself: %+v", list)
	}
	st := decode[Status](t, send(t, srv, http.MethodGet, "/api/v1/federation", ""))
	for _, p := range st.Peers {
		if want := map[string]string{"ee": policyAutomatic, "ff": ""}[p.ID]; p.Fallback.Held != want {
			t.Fatalf("%s held %q, want %q", p.ID, p.Fallback.Held, want)
		}
	}
	cases := []struct {
		body string
		want int
	}{
		{`{"peer":"ee","kind":"movie"}`, http.StatusAccepted},
		{`{"peer":"ff","kind":"movie"}`, http.StatusConflict},
		{`{"peer":"ee","kind":"tv"}`, http.StatusConflict},
		{`{"peer":"zz","kind":"movie"}`, http.StatusNotFound},
		{`{"peer":`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if resp := send(t, srv, http.MethodPost, "/api/v1/federation/experiments", tc.body); resp.StatusCode != tc.want {
			t.Fatalf("%s: %d, want %d", tc.body, resp.StatusCode, tc.want)
		}
	}
	s.Settle()
	if body := bodyOf(t, send(t, srv, http.MethodPost, "/api/v1/federation/experiments", `{"peer":"ff","kind":"movie"}`)); !strings.Contains(body, "not_backfilling") {
		t.Fatalf("conflict body: %s", body)
	}
}

func TestTheExperimentsAPIWhileOff(t *testing.T) {
	srv := uiServer(t, nil, nil)
	if body := bodyOf(t, send(t, srv, http.MethodGet, "/api/v1/federation/experiments", "")); strings.TrimSpace(body) != "[]" {
		t.Fatalf("off: %s", body)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/experiments", `{"peer":"ee","kind":"movie"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("start while off: %d", resp.StatusCode)
	}
}
