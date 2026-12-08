// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

var series1399 = ItemKey{kind: domain.KindTV, scheme: "tmdb", id: "1399"}

func newWriter(node string, mode Mode, seen VersionVector) *Writer {
	ft := &fakeTime{ms: 1000}
	return NewWriter(node, mode, NewClock(node, HLC{}, ft.now), seen)
}

func apply(it Item, ds ...Delta) Item {
	for _, d := range ds {
		it = Join(it, nil, d.Item)
	}
	return it
}

func TestParseMode(t *testing.T) {
	for _, m := range []Mode{ObservedRemove, GrowOnly} {
		if got, err := ParseMode(string(m)); err != nil || got != m {
			t.Errorf("ParseMode(%q) = %q, %v", m, got, err)
		}
	}
	for _, bad := range []string{"", "or-set", "Grow-Only", "gset"} {
		if _, err := ParseMode(bad); err == nil {
			t.Errorf("ParseMode(%q) accepted", bad)
		}
	}
}

func TestAWriterOfANewIncarnationStartsItsOwnStreams(t *testing.T) {
	earlier := Stream{Origin: "sa~k1", Kind: domain.KindMovie}
	seen := VersionVector{saMovie: 6, earlier: 4}
	clock := NewClock("sa", HLC{}, (&fakeTime{ms: 1000}).now)
	d := NewWriter("sa~k2", ObservedRemove, clock, seen).Add(movie603)
	if want := (Dot{Stream: Stream{Origin: "sa~k2", Kind: domain.KindMovie}, Counter: 1}); d.Dot != want {
		t.Fatalf("first dot of a new incarnation %v, want %v", d.Dot, want)
	}
	if d.Stamp.Node != "sa" {
		t.Fatalf("stamp names %q, want the node id", d.Stamp.Node)
	}
	if d := NewWriter("sa~k1", ObservedRemove, clock, seen).Add(movie603); d.Dot != (Dot{Stream: earlier, Counter: 5}) {
		t.Fatalf("resumed incarnation issued %v", d.Dot)
	}
}

func TestAddIssuesANewTagPerStream(t *testing.T) {
	w := newWriter("sa", ObservedRemove, VersionVector{saMovie: 6, eeTV: 9})
	a := w.Add(movie603)
	b := w.Add(movie603)
	c := w.Add(series1399)
	if a.Dot != (Dot{Stream: saMovie, Counter: 7}) || b.Dot != (Dot{Stream: saMovie, Counter: 8}) {
		t.Fatalf("movie dots %v %v", a.Dot, b.Dot)
	}
	if c.Dot != (Dot{Stream: Stream{Origin: "sa", Kind: domain.KindTV}, Counter: 1}) {
		t.Fatalf("tv dot %v", c.Dot)
	}
	if a.Stamp.Compare(b.Stamp) >= 0 || b.Stamp.Compare(c.Stamp) >= 0 {
		t.Fatalf("stamps not increasing: %v %v %v", a.Stamp, b.Stamp, c.Stamp)
	}
	want := NewItem(movie603)
	want.Adds[a.Dot] = a.Stamp
	if !reflect.DeepEqual(a.Item, want) {
		t.Fatalf("add delta %+v", a.Item)
	}
	if !apply(NewItem(movie603), a).Present() {
		t.Fatal("added item not present")
	}
}

func TestRemoveRemovesOnlyTheObservedTags(t *testing.T) {
	sa := newWriter("sa", ObservedRemove, nil)
	ee := newWriter("ee", ObservedRemove, nil)
	first := sa.Add(movie603)
	concurrent := ee.Add(movie603)
	rm, ok := sa.Remove(movie603, []Dot{first.Dot})
	if !ok {
		t.Fatal("observed-remove Remove gave no delta")
	}
	want := NewItem(movie603)
	want.Removed[first.Dot] = struct{}{}
	if !reflect.DeepEqual(rm.Item, want) || rm.Dot != (Dot{Stream: saMovie, Counter: 2}) {
		t.Fatalf("remove delta %+v", rm)
	}
	if apply(NewItem(movie603), first, rm).Present() {
		t.Fatal("removing every observed tag left the item present")
	}
	for _, order := range [][]Delta{{first, concurrent, rm}, {rm, concurrent, first}, {concurrent, rm, first}} {
		if !apply(NewItem(movie603), order...).Present() {
			t.Fatalf("concurrent add lost to a remove (add-wins) in order %v", order)
		}
	}
}

func TestRemoveOfNothingObservedGivesNoDelta(t *testing.T) {
	w := newWriter("sa", ObservedRemove, nil)
	if _, ok := w.Remove(movie603, nil); ok {
		t.Fatal("remove of no tags gave a delta")
	}
	if d := w.Add(movie603); d.Dot.Counter != 1 {
		t.Fatalf("an empty remove used a counter: %v", d.Dot)
	}
}

func TestGrowOnlyNeverProducesARemoval(t *testing.T) {
	w := newWriter("sa", GrowOnly, nil)
	add := w.Add(movie603)
	if _, ok := w.Remove(movie603, []Dot{add.Dot}); ok {
		t.Fatal("grow-only Remove gave a delta")
	}
	if next := w.Add(movie603); next.Dot.Counter != 2 {
		t.Fatalf("grow-only Remove used a counter: %v", next.Dot)
	}
	if w.Mode() != GrowOnly {
		t.Fatalf("Mode() = %q", w.Mode())
	}
}

func TestSwitchingModesKeepsEarlierRemovals(t *testing.T) {
	or := newWriter("sa", ObservedRemove, nil)
	add := or.Add(movie603)
	rm, _ := or.Remove(movie603, []Dot{add.Dot})
	it := apply(NewItem(movie603), add, rm)
	g := NewWriter("sa", GrowOnly, NewClock("sa", rm.Stamp, (&fakeTime{}).now), VersionVector{saMovie: rm.Dot.Counter})
	set, err := g.Set(movie603, "monitored", json.RawMessage("false"))
	if err != nil {
		t.Fatal(err)
	}
	if set.Dot.Counter != 3 || set.Stamp.Compare(rm.Stamp) <= 0 {
		t.Fatalf("writer did not resume: %v %v", set.Dot, set.Stamp)
	}
	if apply(it, set).Present() {
		t.Fatal("a removal made before the switch to grow-only came back")
	}
}

func TestSetIssuesARegister(t *testing.T) {
	w := newWriter("sa", ObservedRemove, nil)
	d, err := w.Set(series1399, "season.1.monitored", json.RawMessage(" true "))
	if err != nil {
		t.Fatal(err)
	}
	want := NewItem(series1399)
	want.Fields["season.1.monitored"] = Register{Value: json.RawMessage("true"), Stamp: d.Stamp}
	if !reflect.DeepEqual(d.Item, want) || d.Dot.Counter != 1 {
		t.Fatalf("set delta %+v", d)
	}
	later, _ := w.Set(series1399, "season.1.monitored", json.RawMessage("false"))
	if got := apply(NewItem(series1399), later, d); string(got.Fields["season.1.monitored"].Value) != "false" {
		t.Fatalf("later set lost: %v", got.Fields)
	}
	for _, bad := range []struct{ field, value string }{{"", "1"}, {"a b", "1"}, {"monitored", "{"}} {
		if _, err := w.Set(series1399, bad.field, json.RawMessage(bad.value)); err == nil {
			t.Errorf("Set(%q, %q) accepted", bad.field, bad.value)
		}
	}
	if next := w.Add(series1399); next.Dot.Counter != 3 {
		t.Fatalf("a rejected Set used a counter: %v", next.Dot)
	}
}

func TestPutHintIssuesAHintRegister(t *testing.T) {
	w := newWriter("sa", ObservedRemove, nil)
	h := publicHint(t)
	d, err := w.PutHint(movie603, "", h, listed)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := d.Item.Hints[HintKey{Unit: "", Quality: "flac"}]
	if !ok || r.Stamp != d.Stamp || len(d.Item.Hints) != 1 {
		t.Fatalf("hint delta %+v", d.Item)
	}
	if back, err := ParseHint(r.Value, listed); err != nil || back != h {
		t.Fatalf("stored hint %s: %v", r.Value, err)
	}
	if _, err := w.PutHint(movie603, "bad unit", h, listed); err == nil {
		t.Fatal("PutHint accepted a bad unit")
	}
	if _, err := w.PutHint(movie603, "", h, nil); err == nil {
		t.Fatal("PutHint accepted a magnet with unlisted trackers")
	}
}

func TestDeltaJSONRoundTrip(t *testing.T) {
	w := newWriter("sa", ObservedRemove, nil)
	add := w.Add(movie603)
	set, _ := w.Set(movie603, "monitored", json.RawMessage("true"))
	for _, d := range []Delta{add, set} {
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		var back Delta
		if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, d) {
			t.Fatalf("round trip of %s: %+v, %v", b, back, err)
		}
	}
	b, _ := json.Marshal(add)
	want := `{"dot":{"origin":"sa","kind":"movie","counter":1},"stamp":"0000000001000.0000000000.sa",` +
		`"item":{"key":"movie:tmdb:603","adds":[{"dot":{"origin":"sa","kind":"movie","counter":1},"s":"0000000001000.0000000000.sa"}]}}`
	if string(b) != want {
		t.Fatalf("Marshal = %s", b)
	}
}

func TestDeltaJSONRejects(t *testing.T) {
	const item = `{"key":"movie:tmdb:603"}`
	const s = `"0000000001000.0000000000.sa"`
	for name, raw := range map[string]string{
		"kind mismatch": `{"dot":{"origin":"sa","kind":"tv","counter":1},"stamp":` + s + `,"item":` + item + `}`,
		"no stamp":      `{"dot":{"origin":"sa","kind":"movie","counter":1},"item":` + item + `}`,
		"no dot":        `{"stamp":` + s + `,"item":` + item + `}`,
		"no item":       `{"dot":{"origin":"sa","kind":"movie","counter":1},"stamp":` + s + `}`,
		"bad item":      `{"dot":{"origin":"sa","kind":"movie","counter":1},"stamp":` + s + `,"item":{"key":"x"}}`,
	} {
		var d Delta
		if err := json.Unmarshal([]byte(raw), &d); err == nil {
			t.Errorf("%s: accepted %s", name, raw)
		}
	}
}
