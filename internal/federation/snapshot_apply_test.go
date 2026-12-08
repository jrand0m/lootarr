// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// snapshotOnly is a peer ee whose every sync sends this node to a full
// state transfer of movies holding items.
func snapshotOnly(t *testing.T, vector crdt.VersionVector, items ...crdt.Item) *httptest.Server {
	t.Helper()
	answers := map[string]any{
		"/federation/v1/hello": federation.Hello{Node: "ee", Protocol: federation.Protocol, Mode: crdt.ObservedRemove,
			Kinds: []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic}, Vector: vector},
		"/federation/v1/sync":   map[string]any{"deltas": []crdt.Delta{}, "snapshot": []domain.MediaKind{domain.KindMovie}, "vector": vector},
		"/federation/v1/state":  map[string]any{"items": items, "next": "", "vector": vector},
		"/federation/v1/deltas": map[string]any{"vector": vector},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answers[r.URL.Path])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAnItemFromAFullStateTransferIsAppliedToTheLibrary(t *testing.T) {
	var srv *httptest.Server
	n := newNode(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.InsecureLan = true
		c.Peers["ee"] = p
	})
	add := n.from("ee").Add(key2(t, movie))
	srv = snapshotOnly(t, crdt.VersionVector{add.Dot.Stream: add.Dot.Counter}, add.Item)
	p := n.cfg.Peers["ee"]
	p.URL = srv.URL
	n.cfg.Peers["ee"] = p
	n.deps = func(d *federation.Deps) { d.HTTP = func(string) federation.Doer { return srv.Client() } }
	n.start()
	if err := n.s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatalf("not applied: %v", n.lib.Ops())
	}
}
