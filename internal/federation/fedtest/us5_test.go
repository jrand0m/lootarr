// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

const film = 603

func wanted(n *fedtest.Node) bool {
	m, ok := n.Lib.Movies().ByTMDB(film)
	return ok && m.Monitored
}

// movieOnAB is a and b sharing a movie added on a.
func movieOnAB(t *testing.T, mode string) (*fedtest.Harness, int64) {
	t.Helper()
	h := threeNodes(t)
	h.Configure(func(c *config.Federation) { c.Mode = mode })
	h.Start()
	m, _, _ := h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: film})
	h.Advance(30 * time.Second)
	if !wanted(h.N("b")) {
		t.Fatal("the movie did not reach b")
	}
	return h, m.ID
}

func TestObservedRemoveUnmonitors(t *testing.T) {
	h, id := movieOnAB(t, "observed-remove")
	h.N("a").Lib.Movies().Delete(bg, id)
	h.Advance(30 * time.Second)
	b := h.N("b")
	if _, ok := b.Lib.Movies().ByTMDB(film); !ok || wanted(b) {
		t.Fatal("b should keep the movie, unmonitored")
	}
}

func TestGrowOnlyKeepsRemovalLocal(t *testing.T) {
	h, id := movieOnAB(t, "grow-only")
	h.N("a").Lib.Movies().Delete(bg, id)
	h.Advance(time.Hour)
	if !wanted(h.N("b")) {
		t.Fatal("a grow-only removal reached b")
	}
	if _, ok := h.N("a").Lib.Movies().ByTMDB(film); ok {
		t.Fatal("a got the movie it removed back")
	}
}

func TestConcurrentRemoveAndAddStaysWanted(t *testing.T) {
	h, id := movieOnAB(t, "observed-remove")
	h.Partition("a", "b", true)
	h.N("a").Lib.Movies().Delete(bg, id)
	b := h.N("b")
	bm, _ := b.Lib.Movies().ByTMDB(film)
	b.Lib.Movies().Delete(bg, bm.ID)
	h.Settle()
	_, _, _ = b.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: film}) // re-added: a new add
	h.Advance(time.Minute)
	h.Partition("a", "b", false)
	h.Advance(2 * 5 * time.Minute)
	if !wanted(h.N("a")) || !wanted(b) {
		t.Fatal("the concurrent add lost to the removal")
	}
	sameDumps(t, h, "a", "b")
}

func TestModeMismatchPauses(t *testing.T) {
	h := threeNodes(t)
	h.N("b").Configure(func(c *config.Federation) { c.Mode = "grow-only" })
	h.Start()
	_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: film})
	h.Advance(time.Hour)
	if _, ok := h.N("b").Lib.Movies().ByTMDB(film); ok {
		t.Fatal("peers in different modes merged")
	}
	if h.N("a").Paused("b") != "mode_mismatch" || h.N("b").Paused("a") != "mode_mismatch" {
		t.Fatalf("paused: a %q, b %q", h.N("a").Paused("b"), h.N("b").Paused("a"))
	}
	h.N("b").Configure(nil)
	h.Restart("b")
	h.Advance(2 * 5 * time.Minute)
	if !wanted(h.N("b")) || h.N("a").Paused("b") != "" || h.N("b").Paused("a") != "" {
		t.Fatal("sync did not resume once the modes matched")
	}
}

func TestSwitchDoesNotReplayOldRemovals(t *testing.T) {
	h, id := movieOnAB(t, "grow-only")
	h.N("a").Lib.Movies().Delete(bg, id)
	h.Advance(time.Minute)
	h.Configure(func(c *config.Federation) { c.Mode = "observed-remove" })
	for _, n := range []string{"a", "b", "c"} {
		h.Restart(n)
	}
	h.Advance(2 * 5 * time.Minute)
	if !wanted(h.N("b")) {
		t.Fatal("the switch replayed a's earlier removal on b")
	}
	sameDumps(t, h, "a", "b")
}
