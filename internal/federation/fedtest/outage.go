// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"context"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// OnRequest has fn see every peer request (caller, callee, path) before it
// is sent or cut; nil removes it.
func (h *Harness) OnRequest(fn func(from, to, path string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hook = fn
}

func (h *Harness) observe(from, to, path string) {
	h.mu.Lock()
	fn := h.hook
	h.mu.Unlock()
	if fn != nil {
		fn(from, to, path)
	}
}

// Down stops a node: it serves nothing, syncs nothing, and the library
// events it misses meanwhile are lost.
func (h *Harness) Down(id string) {
	h.t.Helper()
	h.Settle()
	h.nodes[id].Service.Stop()
	h.Later(id)
}

// Up starts a stopped node again on its stored state, then settles.
func (h *Harness) Up(id string) {
	h.t.Helper()
	h.nodes[id].start()
	h.mu.Lock()
	delete(h.down, id)
	h.mu.Unlock()
	h.Settle()
}

// Restart stops a node and starts it again on its stored state, losing
// everything it held only in memory.
func (h *Harness) Restart(id string) {
	h.Down(id)
	h.Up(id)
}

// Lose stops a node and throws its database away: Up starts it again with
// the same id on an empty store and an empty library, as a node restored
// without its database would.
func (h *Harness) Lose(id string) {
	h.t.Helper()
	h.Down(id)
	n := h.nodes[id]
	n.Store = testkit.Store(h.t).Federation()
	n.Lib = NewLibrary(n.Bus)
	n.Search = NewSearcher(n.Lib, n.Queue)
}

func (h *Harness) isDown(id string) bool { return guard.Read(&h.mu, func() bool { return h.down[id] }) }

// Configure gives the node its own settings from its next start on.
func (n *Node) Configure(edit func(*config.Federation)) { n.tweak = edit }

// Paused is why the node's sync with peer is paused ("" when it is not).
func (n *Node) Paused(peer string) string {
	rows, _ := n.Store.Peers(context.Background())
	for _, r := range rows {
		if r.NodeID == peer {
			return r.Paused
		}
	}
	return ""
}

// Later keeps a node out of Start: it is enabled for the first time (it
// joins) when Up is called.
func (h *Harness) Later(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.down == nil {
		h.down = map[string]bool{}
	}
	h.down[id] = true
}
