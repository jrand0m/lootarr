// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// before is a writer for node ex (its changes relayed by ee) whose clock
// stands an hour before this node joined: what it writes is older than the
// join.
func (n *node) before() *crdt.Writer {
	w := n.clock.Now().Add(-time.Hour).UnixMilli()
	return crdt.NewWriter("ex", crdt.ObservedRemove, crdt.NewClock("ex", crdt.HLC{}, func() int64 { return w }), nil)
}

func queued(t *testing.T, n *node, key string) (string, time.Duration) {
	t.Helper()
	due, err := n.st.DueSearches(bg, n.clock.Now().Add(24*time.Hour), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range due {
		if e.ItemKey == key {
			return e.Reason, e.Due.Sub(n.clock.Now())
		}
	}
	return "", 0
}

func TestTheJoinStampIsSetOnceAtFirstEnable(t *testing.T) {
	n := newNode(t, nil).start()
	row, _, _ := n.st.Node(bg)
	n.receive(n.from("ee").Add(key2(t, movie)))
	n.clock.Advance(time.Hour)
	n.restartAs("observed-remove")
	if again, _, _ := n.st.Node(bg); again.JoinStamp != row.JoinStamp || row.JoinStamp == "" {
		t.Fatalf("join %q then %q", row.JoinStamp, again.JoinStamp)
	}
}

func TestBootstrapAllAppliesOldItemsAndPacesTheirSearches(t *testing.T) {
	n := newNode(t, nil).start()
	n.clock.Advance(time.Second)
	n.receive(n.before().Add(key2(t, movie)))
	n.receive(n.from("ee").Add(key2(t, "movie:tmdb:604")))
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("an item older than the join was not applied")
	}
	if reason, wait := queued(t, n, movie); reason != "bootstrap" || wait != 0 {
		t.Fatalf("old item queued as %q in %v", reason, wait)
	}
	if reason, wait := queued(t, n, "movie:tmdb:604"); reason != "hint-wait" || wait != 10*time.Minute {
		t.Fatalf("new item queued as %q in %v", reason, wait)
	}
}

func TestBootstrapNewAppliesOnlyIntentNewerThanTheJoin(t *testing.T) {
	n := newNode(t, func(c *config.Federation) { c.Bootstrap = "new" })
	n.lib.KnowArtist(artist, albumA)
	n.start()
	n.clock.Advance(time.Second)
	old := n.before()
	k := key2(t, "music:mb:"+artist)
	set := func(w *crdt.Writer, field, value string) crdt.Delta {
		d, err := w.Set(k, field, []byte(value))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	n.receive(old.Add(k), set(old, "monitored", "true"), n.from("ee").Add(key2(t, movie)))
	if _, ok := n.lib.Music().ByMBID(artist); ok {
		t.Fatal("an item older than the join was applied")
	}
	if !n.doc(k.String()).Present() {
		t.Fatal("an item older than the join was not merged")
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("an item added after the join was not applied")
	}
	n.receive(set(n.from("ee"), "album."+albumA+".monitored", "false"))
	if _, ok := n.lib.Music().ByMBID(artist); ok {
		t.Fatal("a metadata refresh elsewhere brought an old item in")
	}
	n.receive(set(n.from("ee"), "profile", `"lossless"`))
	if a, ok := n.lib.Music().ByMBID(artist); !ok || a.ProfileKey != "lossless" {
		t.Fatalf("a user change to an old item did not apply it: %+v", a)
	}
}
