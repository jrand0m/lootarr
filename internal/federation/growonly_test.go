// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/movies"
)

func growOnly(c *config.Federation) { c.Mode = "grow-only" }

// restartAs stops the node and starts it again on its store in mode.
func (n *node) restartAs(mode string) {
	n.t.Helper()
	n.s.Stop()
	n.cfg.Mode = mode
	n.start()
}

// removeAll removes every add tag of key, as ee would.
func (n *node) removeAll(key string) crdt.Delta {
	n.t.Helper()
	var dots []crdt.Dot
	for d := range n.doc(key).Adds {
		dots = append(dots, d)
	}
	rm, ok := n.from("ee").Remove(key2(n.t, key), dots)
	if !ok {
		n.t.Fatal("nothing to remove")
	}
	return rm
}

func TestGrowOnlyLocalDeleteIssuesNothingAndSuppressesTheItem(t *testing.T) {
	n := newNode(t, growOnly).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	before := len(n.own())
	n.lib.Movies().Delete(bg, m.ID)
	n.deliver()
	if len(n.own()) != before {
		t.Fatalf("a delete issued %v", opsOf(n.own()[before:]))
	}
	if o := observed(t, n, movie); !o.Suppressed || o.LocalID != 0 {
		t.Fatalf("baseline %+v", o)
	}
	n.receive(n.set("ee", movie, "profile", `"uhd"`))
	if _, ok := n.lib.Movies().ByTMDB(603); ok {
		t.Fatal("a remote update re-added a suppressed item")
	}
}

func TestGrowOnlyIgnoresARemoteRemovalButMergesIt(t *testing.T) {
	n := newNode(t, growOnly).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.deliver()
	n.receive(n.removeAll(movie))
	if m, ok := n.lib.Movies().ByTMDB(603); !ok || !m.Monitored {
		t.Fatalf("a remote removal was applied in grow-only mode: %+v", m)
	}
	if n.doc(movie).Present() {
		t.Fatal("the removal was not merged")
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("ignoring the removal issued %v", opsOf(got))
	}
}

func TestSwitchingToObservedRemoveDoesNotReplayEarlierRemovals(t *testing.T) {
	n := newNode(t, growOnly).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID)
	n.deliver()
	before := len(n.own())
	n.restartAs("observed-remove")
	n.deliver()
	if len(n.own()) != before || !n.doc(movie).Present() {
		t.Fatalf("the switch replayed a removal: %v", opsOf(n.own()[before:]))
	}
}

func TestSwitchingToGrowOnlyDoesNotResurrectEarlierRemovals(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID)
	n.deliver()
	remoteMovie(n, nil)
	n.receive(n.removeAll(movie))
	n.restartAs("grow-only")
	n.deliver()
	if n.doc(movie).Present() {
		t.Fatal("the switch resurrected a removed item")
	}
	if got, ok := n.lib.Movies().ByTMDB(603); ok && got.Monitored {
		t.Fatalf("the switch wants the removed item again: %+v", got)
	}
}
