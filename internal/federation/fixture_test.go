// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var bg = context.Background()

const (
	artist = "0a1b2c3d-0000-4000-8000-000000000001"
	albumA = "0a1b2c3d-0000-4000-8000-0000000000aa"
	albumB = "0a1b2c3d-0000-4000-8000-0000000000bb"
	ed1    = "0a1b2c3d-0000-4000-8000-0000000000e1"
)

// node is one federation node "sa" sharing every kind with peer "ee",
// whose library events are recorded and delivered by the test.
type node struct {
	t         *testing.T
	s         *federation.Service
	st        store.Federation
	db        *store.Store
	lib       *fedtest.Library
	events    *testkit.Recorder
	clock     *fedtest.Clock
	cfg       config.Federation
	delivered int
	remote    map[string]*crdt.Writer
	modes     domain.Modes
	movies    federation.Movies // nil: the fake library's movies
	// deps completes the service's ports before start.
	deps func(*federation.Deps)
}

func newNode(t *testing.T, tweak func(*config.Federation)) *node {
	t.Helper()
	cfg := config.Federation{Enabled: true, Node: config.FederationNode{ID: "sa", Name: "SA"}, Mode: "observed-remove",
		PushDelay: 2 * time.Second, SyncInterval: 5 * time.Minute, HintWait: 10 * time.Minute, SearchesPerHour: 30,
		Peers: map[string]config.FederationPeer{"ee": {ID: "ee", Name: "EE", URL: "https://ee.example", Token: config.NewSecret("t"),
			Kinds: []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic}}}}
	if tweak != nil {
		tweak(&cfg)
	}
	db := testkit.Store(t)
	n := &node{t: t, st: db.Federation(), db: db, events: &testkit.Recorder{}, clock: fedtest.NewClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)),
		cfg: cfg, remote: map[string]*crdt.Writer{}}
	n.lib = fedtest.NewLibrary(n.events)
	return n
}

func (n *node) start() *node {
	n.t.Helper()
	if n.movies == nil {
		n.movies = n.lib.Movies()
	}
	d := federation.Deps{Config: func() config.Federation { return n.cfg }, Store: n.st, Bus: n.events,
		Health: quietHealth{}, Clock: n.clock, Movies: n.movies, TV: n.lib.TV(), Music: n.lib.Music(),
		Profiles: n.lib, Search: n.lib, Modes: n.modes, HTTP: func(string) federation.Doer { return failingDoer{} },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if n.deps != nil {
		n.deps(&d)
	}
	n.s = federation.New(d)
	if err := n.s.Start(bg); err != nil {
		n.t.Fatal(err)
	}
	n.t.Cleanup(n.s.Stop)
	n.s.Settle()
	n.delivered = len(n.events.All())
	return n
}

// deliver hands the library events published since the last delivery to
// the federation, as the bus would.
func (n *node) deliver() {
	n.t.Helper()
	all := n.events.All()
	for _, ev := range all[n.delivered:] {
		n.s.OnEvent(bg, ev)
	}
	n.delivered = len(all)
}

// skip drops the undelivered events (they were lost).
func (n *node) skip() { n.delivered = len(n.events.All()) }

// own lists the changes this node issued, in the order it issued them.
func (n *node) own() []crdt.Delta {
	n.t.Helper()
	rows, err := n.st.ChangesAfter(bg, nil, nil, 10_000)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []crdt.Delta
	for _, r := range rows {
		if crdt.NodeOf(r.Origin) != "sa" {
			continue
		}
		var d crdt.Delta
		if err := json.Unmarshal([]byte(r.Delta), &d); err != nil {
			n.t.Fatal(err)
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b crdt.Delta) int { return a.Stamp.Compare(b.Stamp) })
	return out
}

// doc reads a stored document.
func (n *node) doc(key string) crdt.Item {
	n.t.Helper()
	row, ok, err := n.st.Item(bg, key)
	if err != nil {
		n.t.Fatal(err)
	}
	if !ok {
		return crdt.NewItem(key2(n.t, key))
	}
	var it crdt.Item
	if err := json.Unmarshal([]byte(row.Doc), &it); err != nil {
		n.t.Fatal(err)
	}
	return it
}

func key2(t *testing.T, s string) crdt.ItemKey {
	t.Helper()
	k, err := crdt.ParseItemKey(s)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// from is the writer of a remote node.
func (n *node) from(origin string) *crdt.Writer {
	w, ok := n.remote[origin]
	if !ok {
		clock := crdt.NewClock(crdt.NodeOf(origin), crdt.HLC{}, func() int64 { return n.clock.Now().UnixMilli() })
		w = crdt.NewWriter(origin, crdt.ObservedRemove, clock, nil)
		n.remote[origin] = w
	}
	return w
}

// receive merges remote changes as if peer ee had sent them.
func (n *node) receive(ds ...crdt.Delta) {
	n.t.Helper()
	if _, err := n.s.Merge(bg, "ee", ds); err != nil {
		n.t.Fatal(err)
	}
}

func (n *node) set(origin, key, field, value string) crdt.Delta {
	n.t.Helper()
	d, err := n.from(origin).Set(key2(n.t, key), field, json.RawMessage(value))
	if err != nil {
		n.t.Fatal(err)
	}
	return d
}

// opsOf summarises changes as "add", "remove" and "set <field>=<value>".
func opsOf(ds []crdt.Delta) []string {
	var out []string
	for _, d := range ds {
		for range d.Item.Adds {
			out = append(out, "add "+d.Item.Key.String())
		}
		if len(d.Item.Removed) > 0 {
			out = append(out, "remove "+d.Item.Key.String())
		}
		for f, r := range d.Item.Fields {
			out = append(out, "set "+f+"="+string(r.Value))
		}
	}
	return out
}

func observed(t *testing.T, n *node, key string) store.FedObserved {
	t.Helper()
	o, ok, err := n.st.Observed(bg, key)
	if err != nil || !ok {
		t.Fatalf("no observed row for %s: %v", key, err)
	}
	return o
}

type failingDoer struct{}

func (failingDoer) Do(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in this test")
}

type quietHealth struct{}

func (quietHealth) OK(domain.IntegrationRef)                   {}
func (quietHealth) Fail(domain.IntegrationRef, string, string) {}
