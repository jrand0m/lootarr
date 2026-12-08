// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

func withPeer(cfg config.Federation, id string, kinds ...domain.MediaKind) config.Federation {
	peers := map[string]config.FederationPeer{}
	for k, v := range cfg.Peers {
		peers[k] = v
	}
	peers[id] = config.FederationPeer{ID: id, Name: id, URL: "https://" + id + ".example", Token: config.NewSecret("token-" + id), Kinds: kinds}
	cfg.Peers = peers
	return cfg
}

// remoteWriter issues changes as the store of origin would.
func remoteWriter(origin string, wall int64) *crdt.Writer {
	clock := crdt.NewClock(crdt.NodeOf(origin), crdt.HLC{}, func() int64 { return wall })
	return crdt.NewWriter(origin, crdt.ObservedRemove, clock, nil)
}

func mustKey(t *testing.T, s string) crdt.ItemKey {
	t.Helper()
	k, err := crdt.ParseItemKey(s)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mustSet(t *testing.T, w *crdt.Writer, k crdt.ItemKey, field, value string) crdt.Delta {
	t.Helper()
	d, err := w.Set(k, field, json.RawMessage(value))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func storedItem(t *testing.T, d *Deps, key string) (crdt.Item, bool) {
	t.Helper()
	row, ok, err := d.Store.Item(bg, key)
	if err != nil || !ok {
		return crdt.Item{}, false
	}
	var it crdt.Item
	if err := json.Unmarshal([]byte(row.Doc), &it); err != nil {
		t.Fatal(err)
	}
	return it, true
}

func logged(t *testing.T, d *Deps) int {
	t.Helper()
	ch, err := d.Store.ChangesAfter(bg, nil, nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(ch)
}

var eeMovie = crdt.Stream{Origin: "ee", Kind: domain.KindMovie}

func TestMergeJoinsLogsAndAdvancesTheVector(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	add := w.Add(k)
	set := mustSet(t, w, k, "monitored", "true")
	ack, err := s.Merge(bg, "ee", []crdt.Delta{add, set})
	if err != nil {
		t.Fatal(err)
	}
	if ack[eeMovie] != 2 {
		t.Fatalf("ack %v", ack)
	}
	it, ok := storedItem(t, d, "movie:tmdb:603")
	if !ok || !it.Present() || string(it.Fields["monitored"].Value) != "true" {
		t.Fatalf("stored %+v", it)
	}
	if row, _, _ := d.Store.Item(bg, "movie:tmdb:603"); !row.Present || row.Kind != "movie" || row.Intent != set.Stamp.String() {
		t.Fatalf("row %+v", row)
	}
	if n := logged(t, d); n != 2 {
		t.Fatalf("logged %d", n)
	}
	if seen, _ := d.Store.Vector(bg, ""); vectorOf(seen)[eeMovie] != 2 {
		t.Fatalf("seen %v", seen)
	}
}

func TestMergingADuplicateChangesNothing(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	add := w.Add(k)
	if _, err := s.Merge(bg, "ee", []crdt.Delta{add}); err != nil {
		t.Fatal(err)
	}
	before, _, _ := d.Store.Item(bg, k.String())
	ack, err := s.Merge(bg, "ee", []crdt.Delta{add, add})
	if err != nil || ack[eeMovie] != 1 {
		t.Fatalf("ack %v err %v", ack, err)
	}
	after, _, _ := d.Store.Item(bg, k.String())
	if before != after || logged(t, d) != 1 {
		t.Fatalf("duplicate changed the state: %+v → %+v", before, after)
	}
}

func TestOutOfOrderChangesWaitForTheGap(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	d1, d2, d3 := w.Add(k), mustSet(t, w, k, "profile", `"hd"`), mustSet(t, w, k, "monitored", "false")
	ack, _ := s.Merge(bg, "ee", []crdt.Delta{d3})
	if ack[eeMovie] != 0 {
		t.Fatalf("vector moved over a gap: %v", ack)
	}
	if it, ok := storedItem(t, d, k.String()); !ok || string(it.Fields["monitored"].Value) != "false" || it.Present() {
		t.Fatalf("held change not joined: %+v", it)
	}
	if ack, _ = s.Merge(bg, "ee", []crdt.Delta{d1}); ack[eeMovie] != 1 {
		t.Fatalf("after 1: %v", ack)
	}
	if ack, _ = s.Merge(bg, "ee", []crdt.Delta{d2}); ack[eeMovie] != 3 {
		t.Fatalf("gap filled: %v", ack)
	}
}

func TestAChangeOfAKindNotSharedWithTheSenderIsRejected(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	movie := w.Add(mustKey(t, "movie:tmdb:603"))
	music := w.Add(mustKey(t, "music:mb:0a1b2c3d-0000-4000-8000-000000000001"))
	if _, err := s.Merge(bg, "ee", []crdt.Delta{movie, music}); !errors.Is(err, ErrKindNotShared) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Merge(bg, "zz", []crdt.Delta{movie}); !errors.Is(err, ErrKindNotShared) {
		t.Fatalf("unconfigured sender: %v", err)
	}
	if logged(t, d) != 0 {
		t.Fatal("a rejected batch was partly stored")
	}
}

func TestARelayedChangeOfASharedKindIsAccepted(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	from := remoteWriter("cc", 1_700_000_000_000)
	ack, err := s.Merge(bg, "ee", []crdt.Delta{from.Add(mustKey(t, "movie:tmdb:11"))})
	if err != nil || ack[crdt.Stream{Origin: "cc", Kind: domain.KindMovie}] != 1 {
		t.Fatalf("ack %v err %v", ack, err)
	}
	if _, ok := storedItem(t, d, "movie:tmdb:11"); !ok {
		t.Fatal("relayed change not stored")
	}
}

func TestMergeMovesTheClockPastRemoteStamps(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	ahead := remoteWriter("ee", 4_000_000_000_000).Add(mustKey(t, "movie:tmdb:603"))
	if _, err := s.Merge(bg, "ee", []crdt.Delta{ahead}); err != nil {
		t.Fatal(err)
	}
	var next crdt.HLC
	_ = s.do(bg, CmdCaptureItem, func(_ context.Context) error { next = s.node.clock.Tick(); return nil })
	if next.Compare(ahead.Stamp) <= 0 {
		t.Fatalf("local stamp %s not after remote %s", next, ahead.Stamp)
	}
}

func TestIntentFollowsAddsAndTopLevelFieldsOnly(t *testing.T) {
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "music:mb:0a1b2c3d-0000-4000-8000-000000000001")
	it := crdt.NewItem(k)
	if intentOf(it) != "" {
		t.Fatalf("empty item intent %q", intentOf(it))
	}
	add := w.Add(k)
	it = crdt.Join(it, nil, add.Item)
	top := mustSet(t, w, k, "monitorNew", `"all"`)
	it = crdt.Join(it, nil, top.Item)
	child := mustSet(t, w, k, "album.0a1b2c3d-0000-4000-8000-000000000002.monitored", "true")
	it = crdt.Join(it, nil, child.Item)
	if got := intentOf(it); got != top.Stamp.String() {
		t.Fatalf("intent %q, want the top-level field %q", got, top.Stamp)
	}
}
