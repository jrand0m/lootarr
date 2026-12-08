// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"math"
	"slices"
	"sort"
	"testing"
)

func TestHLCOrderIsWallThenLogicalThenNode(t *testing.T) {
	ordered := []HLC{
		{Wall: 1, Logical: 0, Node: "b"},
		{Wall: 1, Logical: 1, Node: "a"},
		{Wall: 1, Logical: 1, Node: "b"},
		{Wall: 2, Logical: 0, Node: "a"},
		{Wall: 2, Logical: math.MaxUint32, Node: "a"},
		{Wall: 10, Logical: 0, Node: "a"},
	}
	for i := range ordered {
		for j := range ordered {
			want := cmpInt(i, j)
			if got := ordered[i].Compare(ordered[j]); got != want {
				t.Errorf("%v vs %v = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func TestHLCStringSortsLikeCompare(t *testing.T) {
	stamps := []HLC{
		{Wall: 1764590000123, Logical: math.MaxUint32, Node: "a"},
		{Wall: 1764590000123, Logical: 9, Node: "zz"},
		{Wall: 1764590000124, Logical: 0, Node: "a"},
		{Wall: 1764590000123, Logical: 10, Node: "a"},
		{Wall: 999, Logical: 0, Node: "a"},
	}
	byString := slices.Clone(stamps)
	sort.Slice(byString, func(i, j int) bool { return byString[i].String() < byString[j].String() })
	byCompare := slices.Clone(stamps)
	slices.SortFunc(byCompare, HLC.Compare)
	if !slices.Equal(byString, byCompare) {
		t.Fatalf("string order %v differs from compare order %v", byString, byCompare)
	}
}

func TestHLCStringFormat(t *testing.T) {
	h := HLC{Wall: 1764590000123, Logical: math.MaxUint32, Node: "sa"}
	if got, want := h.String(), "1764590000123.4294967295.sa"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	if got, want := (HLC{Wall: 5, Logical: 7, Node: "ee2"}).String(), "0000000000005.0000000007.ee2"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestParseHLCRoundTrip(t *testing.T) {
	for _, h := range []HLC{
		{Wall: 0, Logical: 0, Node: "a"},
		{Wall: 1764590000123, Logical: math.MaxUint32, Node: "ee2"},
		{Wall: 9999999999999, Logical: 1, Node: "sa"},
	} {
		got, err := ParseHLC(h.String())
		if err != nil || got != h {
			t.Errorf("ParseHLC(%q) = %v, %v; want %v", h.String(), got, err, h)
		}
	}
}

func TestParseHLCRejects(t *testing.T) {
	for _, s := range []string{
		"",
		"1764590000123.0000000001",
		"1764590000123.0000000001.",
		"176459000012.0000000001.sa",
		"1764590000123.000001.sa",
		"1764590000123.4294967296.sa",
		"-764590000123.0000000001.sa",
		"1764590000123.0000000001.Sa",
		"1764590000123.0000000001.s.a",
		"1764590000123.+000000001.sa",
		"x764590000123.0000000001.sa",
	} {
		if h, err := ParseHLC(s); err == nil {
			t.Errorf("ParseHLC(%q) = %v, want an error", s, h)
		}
	}
}

func TestHLCJSONIsItsString(t *testing.T) {
	h := HLC{Wall: 42, Logical: 3, Node: "sa"}
	b, err := json.Marshal(h)
	if err != nil || string(b) != `"0000000000042.0000000003.sa"` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var back HLC
	if err := json.Unmarshal(b, &back); err != nil || back != h {
		t.Fatalf("Unmarshal = %v, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`"nonsense"`), &back); err == nil {
		t.Fatal("Unmarshal accepted a malformed stamp")
	}
}

func TestHLCIsZero(t *testing.T) {
	if !(HLC{}).IsZero() || (HLC{Node: "a"}).IsZero() {
		t.Fatal("IsZero wrong")
	}
}

type fakeTime struct{ ms int64 }

func (f *fakeTime) now() int64 { return f.ms }

func TestClockTickFollowsTheWallClock(t *testing.T) {
	ft := &fakeTime{ms: 100}
	c := NewClock("sa", HLC{}, ft.now)
	if got := c.Tick(); got != (HLC{Wall: 100, Node: "sa"}) {
		t.Fatalf("first tick %v", got)
	}
	if got := c.Tick(); got != (HLC{Wall: 100, Logical: 1, Node: "sa"}) {
		t.Fatalf("same-ms tick %v", got)
	}
	ft.ms = 200
	if got := c.Tick(); got != (HLC{Wall: 200, Node: "sa"}) {
		t.Fatalf("later tick %v", got)
	}
}

func TestClockTickIsMonotonicWhenTheWallClockStepsBack(t *testing.T) {
	ft := &fakeTime{ms: 1000}
	c := NewClock("sa", HLC{}, ft.now)
	prev := c.Tick()
	for _, ms := range []int64{900, 10, 1000, 999, 1001, 5} {
		ft.ms = ms
		next := c.Tick()
		if next.Compare(prev) <= 0 {
			t.Fatalf("tick at %d went back: %v after %v", ms, next, prev)
		}
		prev = next
	}
}

func TestClockResumesAfterTheLastStampOfAnEarlierRun(t *testing.T) {
	last := HLC{Wall: 5000, Logical: 7, Node: "sa"}
	c := NewClock("sa", last, (&fakeTime{ms: 10}).now)
	if got := c.Tick(); got != (HLC{Wall: 5000, Logical: 8, Node: "sa"}) {
		t.Fatalf("tick after restart %v", got)
	}
	if c.Last() != (HLC{Wall: 5000, Logical: 8, Node: "sa"}) {
		t.Fatalf("Last() = %v", c.Last())
	}
}

func TestClockLogicalOverflowMovesToTheNextMillisecond(t *testing.T) {
	c := NewClock("sa", HLC{Wall: 50, Logical: math.MaxUint32, Node: "sa"}, (&fakeTime{ms: 50}).now)
	if got := c.Tick(); got != (HLC{Wall: 51, Node: "sa"}) {
		t.Fatalf("tick after max logical %v", got)
	}
}

func TestClockObserveOrdersAfterARemoteStamp(t *testing.T) {
	ft := &fakeTime{ms: 100}
	c := NewClock("sa", HLC{}, ft.now)
	c.Tick()
	got := c.Observe(HLC{Wall: 500, Logical: 3, Node: "ee"})
	if got != (HLC{Wall: 500, Logical: 4, Node: "sa"}) {
		t.Fatalf("observe of a future stamp %v", got)
	}
	if next := c.Tick(); next != (HLC{Wall: 500, Logical: 5, Node: "sa"}) {
		t.Fatalf("tick after observe %v", next)
	}
}

func TestClockObserveOfAnOlderStampOnlyTicks(t *testing.T) {
	ft := &fakeTime{ms: 100}
	c := NewClock("sa", HLC{}, ft.now)
	c.Tick()
	if got := c.Observe(HLC{Wall: 50, Logical: 9, Node: "ee"}); got != (HLC{Wall: 100, Logical: 1, Node: "sa"}) {
		t.Fatalf("observe of an older stamp %v", got)
	}
	ft.ms = 300
	if got := c.Observe(HLC{Wall: 200, Logical: 9, Node: "ee"}); got != (HLC{Wall: 300, Node: "sa"}) {
		t.Fatalf("wall clock ahead of both %v", got)
	}
}

func TestClockObserveWhenAllThreeShareTheMillisecond(t *testing.T) {
	ft := &fakeTime{ms: 100}
	c := NewClock("sa", HLC{Wall: 100, Logical: 2, Node: "sa"}, ft.now)
	if got := c.Observe(HLC{Wall: 100, Logical: 7, Node: "ee"}); got != (HLC{Wall: 100, Logical: 8, Node: "sa"}) {
		t.Fatalf("observe at the same ms %v", got)
	}
	if got := c.Observe(HLC{Wall: 100, Logical: 1, Node: "ee"}); got != (HLC{Wall: 100, Logical: 9, Node: "sa"}) {
		t.Fatalf("observe of a smaller logical %v", got)
	}
}
