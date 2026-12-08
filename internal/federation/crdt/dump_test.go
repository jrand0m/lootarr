// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"math/rand/v2"
	"testing"
)

func TestDumpFormat(t *testing.T) {
	m := NewItem(movie603)
	m.Adds[dot("sa", 1)] = stamp(1, "sa")
	m.Fields["profile"] = reg(`"hd"`, stamp(2, "sa"))
	m.Fields["monitored"] = reg("true", stamp(3, "ee"))
	m.Hints[HintKey{Unit: "", Quality: "web-720p"}] = reg(`{"t":2}`, stamp(5, "sa"))
	m.Hints[HintKey{Unit: "", Quality: "bluray-1080p"}] = reg(`{"t":1}`, stamp(4, "sa"))
	tv := NewItem(series1399)
	tv.Fields["monitored"] = reg("false", stamp(6, "sa"))
	gone := NewItem(ItemKey{kind: movie603.kind, scheme: "tmdb", id: "1"})
	gone.Adds[dot("sa", 2)] = stamp(1, "sa")
	gone.Removed[dot("sa", 2)] = struct{}{}
	want := "movie:tmdb:603\tpresent" +
		"\tf:monitored=true@0000000000003.0000000000.ee" +
		"\tf:profile=\"hd\"@0000000000002.0000000000.sa" +
		"\th:/bluray-1080p={\"t\":1}@0000000000004.0000000000.sa" +
		"\th:/web-720p={\"t\":2}@0000000000005.0000000000.sa\n" +
		"tv:tmdb:1399\tabsent\tf:monitored=false@0000000000006.0000000000.sa\n"
	if got := string(Dump([]Item{tv, gone, m})); got != want {
		t.Fatalf("Dump =\n%s\nwant\n%s", got, want)
	}
}

func TestDumpIgnoresTagsAndTombstones(t *testing.T) {
	a := NewItem(movie603)
	a.Adds[dot("sa", 1)] = stamp(1, "sa")
	a.Adds[dot("ee", 1)] = stamp(1, "ee")
	a.Removed[dot("ee", 1)] = struct{}{}
	b := NewItem(movie603)
	b.Adds[dot("ef", 3)] = stamp(9, "ef")
	if string(Dump([]Item{a})) != string(Dump([]Item{b})) {
		t.Fatalf("dumps of equally present items differ:\n%s\n%s", Dump([]Item{a}), Dump([]Item{b}))
	}
	if len(Dump([]Item{NewItem(movie603)})) != 0 {
		t.Fatal("an empty absent document was dumped")
	}
}

func TestDumpIsTheSameForAnyMergeOrderAndCompaction(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	sa := newWriter("sa", ObservedRemove, nil)
	ee := newWriter("ee", ObservedRemove, nil)
	var ds []Delta
	for range 40 {
		w := []*Writer{sa, ee}[r.IntN(2)]
		key := []ItemKey{movie603, series1399}[r.IntN(2)]
		switch r.IntN(3) {
		case 0:
			ds = append(ds, w.Add(key))
		case 1:
			d, _ := w.Set(key, "monitored", json.RawMessage([]string{"true", "false"}[r.IntN(2)]))
			ds = append(ds, d)
		default:
			if d, ok := w.Remove(key, observedOf(ds, key)); ok {
				ds = append(ds, d)
			}
		}
	}
	want := string(Dump(mergeAll(ds, nil)))
	for range 50 {
		shuffled := append([]Delta(nil), ds...)
		r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := string(Dump(mergeAll(shuffled, allSeen(ds)))); got != want {
			t.Fatalf("dump depends on merge order:\n%s\nwant\n%s", got, want)
		}
	}
}

// observedOf is every add tag of key issued so far.
func observedOf(ds []Delta, key ItemKey) []Dot {
	var out []Dot
	for _, d := range ds {
		if d.Item.Key == key && len(d.Item.Adds) > 0 {
			out = append(out, d.Dot)
		}
	}
	return out
}

// mergeAll joins the deltas per item and, when seen is given, compacts
// every document against it.
func mergeAll(ds []Delta, seen VersionVector) []Item {
	byKey := map[ItemKey]Item{}
	for _, d := range ds {
		cur, ok := byKey[d.Item.Key]
		if !ok {
			cur = NewItem(d.Item.Key)
		}
		byKey[d.Item.Key] = Join(cur, nil, d.Item)
	}
	var out []Item
	for _, it := range byKey {
		if seen != nil {
			it = Compact(it, seen, nil)
		}
		out = append(out, it)
	}
	return out
}

func allSeen(ds []Delta) VersionVector {
	v := VersionVector{}
	for _, d := range ds {
		v[d.Dot.Stream] = max(v[d.Dot.Stream], d.Dot.Counter)
	}
	return v
}
