// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
)

// uiMux records the routes the UI API mounts, all authenticated.
type uiMux struct{ *http.ServeMux }

func (m uiMux) Handle(pattern string, h http.HandlerFunc) { m.ServeMux.Handle(pattern, h) }

type accepted struct{ key, unit, peer string }

func uiServer(t *testing.T, s *Service, accept OfferAccepter) *httptest.Server {
	t.Helper()
	mux := uiMux{http.NewServeMux()}
	cfg := func() config.Federation { return nodeConfig("sa") }
	current := func() *Service { return s }
	if s == nil {
		current = func() *Service { return nil }
	} else {
		cfg = s.d.Config
	}
	UI{Current: current, Config: cfg, Accept: accept}.Mount(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func send(t *testing.T, srv *httptest.Server, method, path, body string) *http.Response {
	t.Helper()
	return call(t, srv, method, path, "", "", body)
}

func TestTheUIAPIServesTheReadModel(t *testing.T) {
	s, _ := statusNode(t)
	srv := uiServer(t, s, nil)
	st := decode[Status](t, send(t, srv, http.MethodGet, "/api/v1/federation", ""))
	if !st.Enabled || len(st.Peers) != 3 {
		t.Fatalf("status %+v", st)
	}
	page := decode[ChangePage](t, send(t, srv, http.MethodGet, "/api/v1/federation/changes?limit=1", ""))
	if len(page.Items) != 1 || page.Next != "1" {
		t.Fatalf("changes %+v", page)
	}
	if resp := send(t, srv, http.MethodGet, "/api/v1/federation/changes?cursor=x", ""); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a bad cursor: %d", resp.StatusCode)
	}
	if resp := send(t, srv, http.MethodGet, "/api/v1/federation/changes?limit=0", ""); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a bad limit: %d", resp.StatusCode)
	}
	for _, path := range []string{"/api/v1/federation/transfers", "/api/v1/federation/offers"} {
		if body := bodyOf(t, send(t, srv, http.MethodGet, path, "")); strings.TrimSpace(body) != "[]" {
			t.Fatalf("%s: %s", path, body)
		}
	}
}

func TestSyncNowRunsARoundInTheBackground(t *testing.T) {
	s, d := statusNode(t)
	srv := uiServer(t, s, nil)
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/sync", `{"peer":"ee"}`); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("%d", resp.StatusCode)
	}
	s.Settle()
	if row := peerRowOf(t, d, "ee"); row.LastError == "" {
		t.Fatalf("no round ran: %+v", row)
	}
	if row := peerRowOf(t, d, "ff"); row.LastError != "" {
		t.Fatalf("a round with another peer ran: %+v", row)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/sync", `{}`); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("all peers: %d", resp.StatusCode)
	}
	s.Settle()
	if row := peerRowOf(t, d, "ff"); row.LastError == "" {
		t.Fatalf("sync now skipped ff: %+v", row)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/sync", `{"peer":"zz"}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("an unknown peer: %d", resp.StatusCode)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/sync", `{"x":1}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a bad body: %d", resp.StatusCode)
	}
}

func TestForgetPeerReleasesCompaction(t *testing.T) {
	s, d := statusNode(t)
	srv := uiServer(t, s, nil)
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/peers/ff/forget", ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("%d", resp.StatusCode)
	}
	if !peerRowOf(t, d, "ff").Forgotten {
		t.Fatal("not forgotten")
	}
	st := decode[Status](t, send(t, srv, http.MethodGet, "/api/v1/federation", ""))
	for _, p := range st.CompactionHeldBy {
		if p == "ff" {
			t.Fatalf("a forgotten peer holds compaction: %v", st.CompactionHeldBy)
		}
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/peers/zz/forget", ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("an unknown peer: %d", resp.StatusCode)
	}
}

func TestAcceptingAnOfferStartsATransfer(t *testing.T) {
	s, _ := statusNode(t)
	var got []accepted
	srv := uiServer(t, s, func(_ context.Context, key, unit, peer string) error {
		got = append(got, accepted{key, unit, peer})
		if peer == "gone" {
			return ErrNoOffer
		}
		return nil
	})
	body := `{"itemKey":"movie:tmdb:1","unit":"","peer":"ee"}`
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/offers/accept", body); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("%d", resp.StatusCode)
	}
	if len(got) != 1 || got[0] != (accepted{"movie:tmdb:1", "", "ee"}) {
		t.Fatalf("accepted %+v", got)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/offers/accept", `{"itemKey":"movie:tmdb:1","peer":"gone"}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no such offer: %d", resp.StatusCode)
	}
	// Without an injected accepter the running service takes the offer; it has none stored.
	if resp := send(t, uiServer(t, s, nil), http.MethodPost, "/api/v1/federation/offers/accept", body); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("service accepter without the offer: %d", resp.StatusCode)
	}
}

func TestTheUIAPIWhileTheFederationIsOff(t *testing.T) {
	srv := uiServer(t, nil, nil)
	st := decode[Status](t, send(t, srv, http.MethodGet, "/api/v1/federation", ""))
	if st.Enabled || st.Node.ID != "sa" || st.Peers == nil {
		t.Fatalf("off status %+v", st)
	}
	if body := bodyOf(t, send(t, srv, http.MethodGet, "/api/v1/federation/changes", "")); !strings.Contains(body, `"items":[]`) {
		t.Fatalf("changes while off: %s", body)
	}
	if resp := send(t, srv, http.MethodPost, "/api/v1/federation/sync", `{}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("sync while off: %d", resp.StatusCode)
	}
}
