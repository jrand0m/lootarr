// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// Harness runs several federation nodes in one process on one clock.
type Harness struct {
	t        *testing.T
	Clock    *Clock
	nodes    map[string]*Node
	order    []string
	links    map[[2]string][]domain.MediaKind
	cut      map[[2]string]bool
	mu       sync.Mutex
	lastSync time.Time
	base     config.Federation
	hook     func(from, to, path string) // sees every peer request first
	down     map[string]bool
	wire     wire
	fallback config.PeerFallback
}

// Node is one federation node with its own store, bus and library.
type Node struct {
	ID, Name string
	Service  *federation.Service
	Store    store.Federation
	Lib      *Library
	Queue    *Queue
	Indexers *Indexers
	Search   *Searcher
	Files    *Files
	xfer     transferRig
	Bus      *events.Bus
	Modes    map[domain.MediaKind]domain.KindMode
	h        *Harness
	srv      *httptest.Server
	feed     *events.Sub
	history  *events.Sub
	seen     []domain.Event
	cfg      config.Federation
	tweak    func(*config.Federation) // this node's own settings
}

// New builds a harness; nodes are added with Node and linked with Link
// before Start.
func New(t *testing.T) *Harness {
	t.Helper()
	return &Harness{t: t, Clock: NewClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)), nodes: map[string]*Node{},
		links: map[[2]string][]domain.MediaKind{}, cut: map[[2]string]bool{},
		base: config.Federation{Enabled: true, Mode: "observed-remove", Bootstrap: "all", PushDelay: 2 * time.Second,
			SyncInterval: 5 * time.Minute, HintWait: 10 * time.Minute, SearchesPerHour: 30, AlertAfter: time.Hour}}
}

// Node adds a node; its name is its id in upper case.
func (h *Harness) Node(id string) *Node {
	h.t.Helper()
	bus := events.New()
	h.t.Cleanup(bus.Close)
	n := &Node{ID: id, Name: upper(id), Store: testkit.Store(h.t).Federation(), Bus: bus, h: h, Modes: map[domain.MediaKind]domain.KindMode{}}
	n.Lib = NewLibrary(bus)
	n.Queue, n.Indexers = NewQueue(), NewIndexers()
	n.Search = NewSearcher(n.Lib, n.Queue)
	n.Files = NewFiles()
	n.xfer = newTransferRig(h.t, n)
	n.feed = bus.Subscribe(4096, func(t domain.EventType) bool {
		return slices.Contains([]domain.EventType{domain.EvItemAdded, domain.EvItemUpdated, domain.EvItemDeleted, domain.EvMigrationComplete}, t) ||
			slices.Contains(queueEvents, t)
	})
	n.history = bus.Subscribe(4096, domain.EventType.Persisted)
	n.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Service.Handler().ServeHTTP(w, r) }))
	h.t.Cleanup(n.srv.Close)
	h.nodes[id] = n
	h.order = append(h.order, id)
	return n
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// Link makes a and b peers sharing kinds.
func (h *Harness) Link(a, b string, kinds ...domain.MediaKind) {
	h.links[pair(a, b)] = kinds
}

func pair(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}

// Partition cuts (or with false heals) the network between a and b.
func (h *Harness) Partition(a, b string, cut bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cut[pair(a, b)] = cut
}

func (h *Harness) partitioned(a, b string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cut[pair(a, b)]
}

// Configure changes the base configuration of every node before Start.
func (h *Harness) Configure(edit func(*config.Federation)) { edit(&h.base) }

// Start configures and starts every node, then settles.
func (h *Harness) Start() {
	h.t.Helper()
	for _, id := range h.order {
		if h.isDown(id) {
			h.nodes[id].build() // joins later, with Up
			continue
		}
		h.nodes[id].start()
	}
	h.lastSync = h.Clock.Now()
	h.Settle()
}

func (n *Node) config() config.Federation {
	cfg := n.h.base
	if n.tweak != nil {
		n.tweak(&cfg)
	}
	cfg.Node = config.FederationNode{ID: n.ID, Name: n.Name}
	cfg.Transfers.StagingDir = n.xfer.staging
	cfg.Peers = map[string]config.FederationPeer{}
	for p, kinds := range n.h.links {
		other := p[0]
		if other == n.ID {
			other = p[1]
		} else if p[1] != n.ID {
			continue
		}
		o := n.h.nodes[other]
		cfg.Peers[other] = config.FederationPeer{ID: other, Name: o.Name, URL: o.srv.URL, InsecureLan: true,
			Token: config.NewSecret("token-" + p[0] + "-" + p[1]), Kinds: kinds, Fallback: n.h.fallback}
	}
	return cfg
}

func (n *Node) start() {
	n.h.t.Helper()
	n.build()
	if err := n.Service.Start(context.Background()); err != nil {
		n.h.t.Fatal(err)
	}
	n.h.t.Cleanup(n.Service.Stop)
}

// build makes the node's service without starting it.
func (n *Node) build() {
	n.cfg = n.config()
	client := &http.Client{Transport: partitioned{from: n.ID, h: n.h}}
	d := federation.Deps{Config: func() config.Federation { return n.cfg }, Store: n.Store, Bus: n.Bus,
		Health: quietHealth{}, HTTP: func(string) federation.Doer { return client }, Clock: n.h.Clock,
		Movies: n.Lib.Movies(), TV: n.Lib.TV(), Music: n.Lib.Music(), Profiles: n.Lib, Search: n.Lib,
		Modes: func(k domain.MediaKind) domain.KindMode { return n.Modes[k] }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	n.extend(&d)
	n.Service = federation.New(d)
}

// partitioned is a transport that fails calls across a cut link.
type partitioned struct {
	from string
	h    *Harness
}

func (p partitioned) RoundTrip(r *http.Request) (*http.Response, error) {
	for id, n := range p.h.nodes {
		if u, _ := url.Parse(n.srv.URL); u.Host == r.URL.Host {
			p.h.observe(p.from, id, r.URL.Path)
			if p.h.partitioned(p.from, id) {
				return nil, errors.New("network partition")
			}
		}
	}
	return p.h.wire.roundTrip(r)
}

// pump delivers the node's pending item events to its service, as the
// app's subscription would; it reports whether there were any.
func (n *Node) pump() bool {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	any := false
	for {
		ev, err := n.feed.Next(done)
		if err != nil {
			return any
		}
		any = true
		n.Service.OnEvent(context.Background(), ev)
		n.Service.OnQueueEvent(context.Background(), ev)
	}
}

// Settle delivers events and waits for background work until every node
// is quiet.
func (h *Harness) Settle() {
	for busy := true; busy; {
		busy = false
		for _, id := range h.order {
			n := h.nodes[id]
			n.Service.Settle()
			if n.pump() {
				busy = true
			}
		}
	}
}

// Advance moves the clock by d, firing timers (pushes, retries, searches)
// and running every node's anti-entropy round at each sync interval.
func (h *Harness) Advance(d time.Duration) {
	target := h.Clock.Now().Add(d)
	for {
		h.Settle()
		next := h.lastSync.Add(h.base.SyncInterval)
		if next.After(target) {
			break
		}
		h.Clock.Set(next)
		h.Settle()
		h.lastSync = next
		h.SyncAll()
	}
	h.Clock.Set(target)
	h.Settle()
}

// SyncAll runs the anti-entropy job on every node.
func (h *Harness) SyncAll() {
	for _, id := range h.order {
		if h.isDown(id) {
			continue
		}
		_ = h.nodes[id].Service.SyncAll(context.Background())
		h.Settle()
	}
}

// N returns a node by id.
func (h *Harness) N(id string) *Node { return h.nodes[id] }

// History is every History event the node published so far.
func (n *Node) History() []domain.Event {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	for {
		ev, err := n.history.Next(done)
		if err != nil {
			return n.seen
		}
		n.seen = append(n.seen, ev)
	}
}

// Doc reads the node's replicated document of key (empty when unknown).
func (n *Node) Doc(key string) crdt.Item {
	n.h.t.Helper()
	k, err := crdt.ParseItemKey(key)
	if err != nil {
		n.h.t.Fatal(err)
	}
	row, ok, err := n.Store.Item(context.Background(), key)
	if err != nil || !ok {
		return crdt.NewItem(k)
	}
	var it crdt.Item
	if err := json.Unmarshal([]byte(row.Doc), &it); err != nil {
		n.h.t.Fatal(err)
	}
	return it
}

// Dump is the canonical observable replicated state of the node.
func (n *Node) Dump() string {
	n.h.t.Helper()
	rows, err := n.Store.Items(context.Background(), "", "", 1_000_000)
	if err != nil {
		n.h.t.Fatal(err)
	}
	var items []crdt.Item
	for _, r := range rows {
		items = append(items, n.Doc(r.Key))
	}
	return string(crdt.Dump(items))
}

// Kinds lists the kinds of the documents the node holds.
func (n *Node) Kinds() []domain.MediaKind {
	rows, _ := n.Store.Items(context.Background(), "", "", 1_000_000)
	set := map[domain.MediaKind]bool{}
	for _, r := range rows {
		set[domain.MediaKind(r.Kind)] = true
	}
	return slices.Sorted(maps.Keys(set))
}

type quietHealth struct{}

func (quietHealth) OK(domain.IntegrationRef)                   {}
func (quietHealth) Fail(domain.IntegrationRef, string, string) {}
