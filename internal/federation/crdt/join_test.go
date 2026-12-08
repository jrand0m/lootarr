// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func stamp(wall int64, node string) HLC { return HLC{Wall: wall, Node: node} }

func dot(origin string, n uint64) Dot {
	return Dot{Stream: Stream{Origin: origin, Kind: domain.KindMovie}, Counter: n}
}

func reg(v string, s HLC) Register { return Register{Value: json.RawMessage(v), Stamp: s} }

var movie603 = ItemKey{kind: domain.KindMovie, scheme: "tmdb", id: "603"}

func TestNewItemIsAbsentAndEmpty(t *testing.T) {
	it := NewItem(movie603)
	if it.Key != movie603 || it.Present() || it.Adds == nil || it.Removed == nil || it.Fields == nil || it.Hints == nil {
		t.Fatalf("NewItem = %+v", it)
	}
}

func TestPresentIsAddsMinusRemoved(t *testing.T) {
	it := NewItem(movie603)
	it.Adds[dot("sa", 1)] = stamp(1, "sa")
	if !it.Present() {
		t.Fatal("added item not present")
	}
	it.Removed[dot("sa", 1)] = struct{}{}
	if it.Present() {
		t.Fatal("removed item present")
	}
	it.Adds[dot("ee", 1)] = stamp(2, "ee")
	if !it.Present() {
		t.Fatal("item with an unremoved add not present")
	}
}

func TestJoinUnitesRemovedAndAdds(t *testing.T) {
	local := NewItem(movie603)
	local.Adds[dot("sa", 1)] = stamp(1, "sa")
	in := NewItem(movie603)
	in.Adds[dot("ee", 1)] = stamp(2, "ee")
	in.Removed[dot("sa", 1)] = struct{}{}
	got := Join(local, VersionVector{}, in)
	want := NewItem(movie603)
	want.Adds[dot("sa", 1)] = stamp(1, "sa")
	want.Adds[dot("ee", 1)] = stamp(2, "ee")
	want.Removed[dot("sa", 1)] = struct{}{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Join = %+v", got)
	}
}

func TestJoinKeepsTheRegisterWithTheGreaterStamp(t *testing.T) {
	local := NewItem(movie603)
	local.Fields["monitored"] = reg("true", stamp(5, "sa"))
	local.Fields["profile"] = reg(`"hd"`, stamp(1, "sa"))
	in := NewItem(movie603)
	in.Fields["monitored"] = reg("false", stamp(4, "ee"))
	in.Fields["profile"] = reg(`"uhd"`, stamp(1, "ee"))
	in.Fields["minAvailability"] = reg(`"released"`, stamp(2, "ee"))
	got := Join(local, nil, in)
	want := map[string]Register{
		"monitored":       reg("true", stamp(5, "sa")),
		"profile":         reg(`"hd"`, stamp(1, "sa")),
		"minAvailability": reg(`"released"`, stamp(2, "ee")),
	}
	if !reflect.DeepEqual(got.Fields, want) {
		t.Fatalf("fields = %v", got.Fields)
	}
}

func TestRegisterJoinBreaksAStampTieByValue(t *testing.T) {
	a, b := reg("1", stamp(1, "sa")), reg("2", stamp(1, "sa"))
	if !reflect.DeepEqual(a.Join(b), b.Join(a)) || !reflect.DeepEqual(a.Join(b), b) {
		t.Fatalf("tie: %v / %v", a.Join(b), b.Join(a))
	}
}

func TestJoinKeepsHintsPerUnitAndQuality(t *testing.T) {
	local := NewItem(movie603)
	local.Hints[HintKey{Unit: "S01E01", Quality: "web-1080p"}] = reg(`{"a":1}`, stamp(9, "sa"))
	local.Hints[HintKey{Unit: "S01E01", Quality: "web-720p"}] = reg(`{"a":2}`, stamp(1, "sa"))
	in := NewItem(movie603)
	in.Hints[HintKey{Unit: "S01E01", Quality: "web-1080p"}] = reg(`{"a":3}`, stamp(3, "ee"))
	in.Hints[HintKey{Unit: "S01E02", Quality: "web-1080p"}] = reg(`{"a":4}`, stamp(3, "ee"))
	got := Join(local, nil, in)
	want := map[HintKey]Register{
		{Unit: "S01E01", Quality: "web-1080p"}: reg(`{"a":1}`, stamp(9, "sa")),
		{Unit: "S01E01", Quality: "web-720p"}:  reg(`{"a":2}`, stamp(1, "sa")),
		{Unit: "S01E02", Quality: "web-1080p"}: reg(`{"a":4}`, stamp(3, "ee")),
	}
	if !reflect.DeepEqual(got.Hints, want) {
		t.Fatalf("hints = %v", got.Hints)
	}
}

func TestJoinDropsCompactedAddsAPeerSendsAgain(t *testing.T) {
	// sa:1 was added, removed and compacted here: the context covers it and
	// the document no longer holds it.
	local := NewItem(movie603)
	local.Adds[dot("sa", 2)] = stamp(2, "sa")
	ctx := VersionVector{dot("sa", 1).Stream: 2}
	in := NewItem(movie603)
	in.Adds[dot("sa", 1)] = stamp(1, "sa")
	in.Adds[dot("ee", 1)] = stamp(3, "ee")
	got := Join(local, ctx, in)
	want := map[Dot]HLC{dot("sa", 2): stamp(2, "sa"), dot("ee", 1): stamp(3, "ee")}
	if !reflect.DeepEqual(got.Adds, want) {
		t.Fatalf("adds = %v", got.Adds)
	}
}

func TestJoinKeepsACoveredAddTheDocumentStillHolds(t *testing.T) {
	local := NewItem(movie603)
	local.Removed[dot("sa", 1)] = struct{}{}
	ctx := VersionVector{dot("sa", 1).Stream: 1}
	in := NewItem(movie603)
	in.Adds[dot("sa", 1)] = stamp(1, "sa")
	got := Join(local, ctx, in)
	if _, ok := got.Adds[dot("sa", 1)]; !ok || got.Present() {
		t.Fatalf("Join = %+v", got)
	}
	local = NewItem(movie603)
	local.Adds[dot("sa", 1)] = stamp(1, "sa")
	if got := Join(local, ctx, in); !got.Present() {
		t.Fatal("a duplicate add of a held dot was dropped")
	}
}

func TestJoinDoesNotReviveACompactedTombstone(t *testing.T) {
	local := NewItem(movie603)
	ctx := VersionVector{dot("sa", 1).Stream: 1}
	in := NewItem(movie603)
	in.Removed[dot("sa", 1)] = struct{}{}
	if got := Join(local, ctx, in); len(got.Removed) != 0 {
		t.Fatalf("tombstone came back: %v", got.Removed)
	}
	if got := Join(local, VersionVector{}, in); len(got.Removed) != 1 {
		t.Fatalf("removal of an unseen tag lost: %v", got.Removed)
	}
}

func TestJoinStateDropsLocalAddsTheSendersContextCompacted(t *testing.T) {
	// A stale node still holds sa:1; the sender removed and compacted it.
	local := NewItem(movie603)
	local.Adds[dot("sa", 1)] = stamp(1, "sa")
	local.Adds[dot("ee", 4)] = stamp(4, "ee")
	in := NewItem(movie603)
	in.Fields["monitored"] = reg("true", stamp(5, "sa"))
	inCtx := VersionVector{dot("sa", 1).Stream: 3}
	got := JoinState(local, VersionVector{}, in, inCtx)
	if _, ok := got.Adds[dot("sa", 1)]; ok {
		t.Fatalf("compacted add survived: %v", got.Adds)
	}
	if _, ok := got.Adds[dot("ee", 4)]; !ok || !got.Present() {
		t.Fatalf("unseen add dropped: %v", got.Adds)
	}
}

func TestJoinTakesTheKeyOfAnEmptyLocal(t *testing.T) {
	in := NewItem(movie603)
	if got := Join(Item{}, nil, in); got.Key != movie603 {
		t.Fatalf("key = %v", got.Key)
	}
}

func TestJoinDoesNotChangeItsInputs(t *testing.T) {
	local := NewItem(movie603)
	local.Adds[dot("sa", 1)] = stamp(1, "sa")
	in := NewItem(movie603)
	in.Adds[dot("ee", 1)] = stamp(1, "ee")
	in.Fields["monitored"] = reg("true", stamp(1, "ee"))
	Join(local, nil, in)
	if len(local.Adds) != 1 || len(local.Fields) != 0 || len(in.Adds) != 1 {
		t.Fatal("Join mutated an input")
	}
}

// randomItem draws documents from small pools so joins collide.
func randomItem(r *rand.Rand) Item {
	it := NewItem(movie603)
	origins := []string{"sa", "ee", "ef"}
	for range r.IntN(5) {
		d := dot(origins[r.IntN(3)], uint64(1+r.IntN(4)))
		it.Adds[d] = stamp(int64(r.IntN(3)), d.Stream.Origin)
	}
	for range r.IntN(3) {
		it.Removed[dot(origins[r.IntN(3)], uint64(1+r.IntN(4)))] = struct{}{}
	}
	for range r.IntN(3) {
		it.Fields[[]string{"monitored", "profile"}[r.IntN(2)]] = reg(fmt.Sprint(r.IntN(3)), stamp(int64(r.IntN(3)), origins[r.IntN(3)]))
	}
	for range r.IntN(3) {
		it.Hints[HintKey{Unit: []string{"", "S01"}[r.IntN(2)], Quality: "flac"}] = reg(fmt.Sprint(r.IntN(3)), stamp(int64(r.IntN(3)), origins[r.IntN(3)]))
	}
	return it
}

func randomVector(r *rand.Rand) VersionVector {
	v := VersionVector{}
	for _, o := range []string{"sa", "ee", "ef"} {
		v[dot(o, 1).Stream] = uint64(r.IntN(4))
	}
	return v
}

func TestJoinLawsWithEqualContexts(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 2000 {
		a, b, c := randomItem(r), randomItem(r), randomItem(r)
		ctx := randomVector(r)
		if i%3 == 0 {
			ctx = nil
		}
		j := func(x, y Item) Item { return JoinState(x, ctx, y, ctx) }
		if !reflect.DeepEqual(j(a, b), j(b, a)) {
			t.Fatalf("not commutative:\n%+v\n%+v\nctx %v", a, b, ctx)
		}
		if !reflect.DeepEqual(j(j(a, b), c), j(a, j(b, c))) {
			t.Fatalf("not associative:\n%+v\n%+v\n%+v\nctx %v", a, b, c, ctx)
		}
		if !reflect.DeepEqual(j(a, a), a) {
			t.Fatalf("not idempotent: %+v", a)
		}
	}
}

func TestDeltaJoinWithoutContextIsALattice(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 1000 {
		a, b, c := randomItem(r), randomItem(r), randomItem(r)
		j := func(x, y Item) Item { return Join(x, nil, y) }
		if !reflect.DeepEqual(j(a, b), j(b, a)) || !reflect.DeepEqual(j(j(a, b), c), j(a, j(b, c))) || !reflect.DeepEqual(j(a, a), a) {
			t.Fatalf("delta join laws broken:\n%+v\n%+v\n%+v", a, b, c)
		}
	}
}

func TestItemJSONRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 200 {
		it := randomItem(r)
		b, err := json.Marshal(it)
		if err != nil {
			t.Fatal(err)
		}
		var back Item
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatalf("Unmarshal(%s): %v", b, err)
		}
		if !reflect.DeepEqual(back, it) {
			t.Fatalf("round trip:\n%+v\n%+v", it, back)
		}
	}
}

func TestItemJSONShape(t *testing.T) {
	it := NewItem(movie603)
	it.Adds[dot("sa", 2)] = stamp(2, "sa")
	it.Adds[dot("ee", 1)] = stamp(1, "ee")
	it.Removed[dot("ee", 1)] = struct{}{}
	it.Fields["monitored"] = reg("true", stamp(3, "sa"))
	it.Hints[HintKey{Unit: "", Quality: "bluray-1080p"}] = reg(`{"title":"x"}`, stamp(4, "sa"))
	b, err := json.Marshal(it)
	want := `{"key":"movie:tmdb:603",` +
		`"adds":[{"dot":{"origin":"ee","kind":"movie","counter":1},"s":"0000000000001.0000000000.ee"},` +
		`{"dot":{"origin":"sa","kind":"movie","counter":2},"s":"0000000000002.0000000000.sa"}],` +
		`"removed":[{"origin":"ee","kind":"movie","counter":1}],` +
		`"fields":{"monitored":{"v":true,"s":"0000000000003.0000000000.sa"}},` +
		`"hints":[{"unit":"","quality":"bluray-1080p","v":{"title":"x"},"s":"0000000000004.0000000000.sa"}]}`
	if err != nil || string(b) != want {
		t.Fatalf("Marshal =\n%s\nwant\n%s", b, want)
	}
	if b, _ := json.Marshal(NewItem(movie603)); string(b) != `{"key":"movie:tmdb:603"}` {
		t.Fatalf("empty item = %s", b)
	}
}

func TestItemJSONCompactsRegisterValues(t *testing.T) {
	var it Item
	raw := `{"key":"movie:tmdb:603","fields":{"profile":{"v": { "k" : "hd" },"s":"0000000000003.0000000000.sa"}}}`
	if err := json.Unmarshal([]byte(raw), &it); err != nil {
		t.Fatal(err)
	}
	if got := string(it.Fields["profile"].Value); got != `{"k":"hd"}` {
		t.Fatalf("value = %s", got)
	}
}

func TestItemJSONRejects(t *testing.T) {
	const s = `"0000000000001.0000000000.sa"`
	const d = `{"origin":"sa","kind":"movie","counter":1}`
	for name, raw := range map[string]string{
		"no key":              `{}`,
		"bad key":             `{"key":"movie:x:1"}`,
		"add without stamp":   `{"key":"movie:tmdb:603","adds":[{"dot":` + d + `}]}`,
		"add of another kind": `{"key":"movie:tmdb:603","adds":[{"dot":{"origin":"sa","kind":"tv","counter":1},"s":` + s + `}]}`,
		"bad add dot":         `{"key":"movie:tmdb:603","adds":[{"dot":{"origin":"sa","kind":"movie","counter":0},"s":` + s + `}]}`,
		"removed of another":  `{"key":"movie:tmdb:603","removed":[{"origin":"sa","kind":"music","counter":1}]}`,
		"bad field name":      `{"key":"movie:tmdb:603","fields":{"a b":{"v":1,"s":` + s + `}}}`,
		"field without stamp": `{"key":"movie:tmdb:603","fields":{"monitored":{"v":true}}}`,
		"field not an object": `{"key":"movie:tmdb:603","fields":{"monitored":true}}`,
		"field without value": `{"key":"movie:tmdb:603","fields":{"monitored":{"s":` + s + `}}}`,
		"bad hint key":        `{"key":"movie:tmdb:603","hints":[{"unit":"x","quality":"flac","v":{},"s":` + s + `}]}`,
		"hint without stamp":  `{"key":"movie:tmdb:603","hints":[{"unit":"","quality":"flac","v":{}}]}`,
		"not an object":       `[]`,
	} {
		var it Item
		if err := json.Unmarshal([]byte(raw), &it); err == nil {
			t.Errorf("%s: accepted %s", name, raw)
		}
	}
}

func TestNewRegister(t *testing.T) {
	r, err := NewRegister(json.RawMessage(` [ 1, 2 ] `), stamp(1, "sa"))
	if err != nil || string(r.Value) != "[1,2]" || r.Stamp != stamp(1, "sa") {
		t.Fatalf("NewRegister = %+v, %v", r, err)
	}
	for _, bad := range []struct {
		v string
		s HLC
	}{{"", stamp(1, "sa")}, {"{", stamp(1, "sa")}, {"1", HLC{}}} {
		if _, err := NewRegister(json.RawMessage(bad.v), bad.s); err == nil {
			t.Errorf("NewRegister(%q, %v) accepted", bad.v, bad.s)
		}
	}
}
