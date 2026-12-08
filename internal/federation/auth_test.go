// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
)

// peerServer serves a started node's peer API.
func peerServer(t *testing.T, s *Service) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}

// call sends one peer request as node with token.
func call(t *testing.T, srv *httptest.Server, method, path, node, token, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if node != "" {
		req.Header.Set(HeaderNode, node)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func bodyOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestUnknownCallersAreRefusedWithoutDetail(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	for name, c := range map[string]struct{ node, token string }{
		"unknown node": {"zz", "token-ee"},
		"wrong token":  {"ee", "token-zz"},
		"no token":     {"ee", ""},
		"no node":      {"", "token-ee"},
		"own node":     {"sa", "token-ee"},
		"token prefix": {"ee", "token-e"},
	} {
		resp := call(t, srv, http.MethodPost, "/federation/v1/sync", c.node, c.token, `{}`)
		if resp.StatusCode != http.StatusUnauthorized || bodyOf(t, resp) != "" {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("known peer: %d %s", resp.StatusCode, bodyOf(t, resp))
	}
}

func TestAPeerWithAnEmptyConfiguredTokenIsRefused(t *testing.T) {
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	p := cfg.Peers["ee"]
	p.Token = config.NewSecret("")
	cfg.Peers["ee"] = p
	s, _ := started(t, cfg, nil)
	if resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/sync", "ee", "", `{}`); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestEachPeerIsRateLimited(t *testing.T) {
	cfg := withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "ff", domain.KindMovie)
	s, d := started(t, cfg, nil)
	srv := peerServer(t, s)
	clock := d.Clock.(*manualClock)
	for i := range burst {
		if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: %d", i, resp.StatusCode)
		}
	}
	resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`)
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "1" {
		t.Fatalf("over the burst: %d %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ff", "token-ff", `{}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("another peer limited too: %d", resp.StatusCode)
	}
	clock.fire(clock.Now().Add(time.Second))
	for i := range ratePerSecond {
		if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("refilled request %d: %d", i, resp.StatusCode)
		}
	}
	if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("refill exceeded the rate: %d", resp.StatusCode)
	}
}

func TestTheAPIIsNotThereWhileStopped(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	s.Stop()
	if resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("%d", resp.StatusCode)
	}
}
