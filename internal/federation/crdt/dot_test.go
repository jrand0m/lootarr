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

var (
	saMovie = Stream{Origin: "sa", Kind: domain.KindMovie}
	saMusic = Stream{Origin: "sa", Kind: domain.KindMusic}
	eeMusic = Stream{Origin: "ee", Kind: domain.KindMusic}
	eeTV    = Stream{Origin: "ee", Kind: domain.KindTV}
)

func TestStreamTextRoundTrip(t *testing.T) {
	if got := saMusic.String(); got != "sa/music" {
		t.Fatalf("String() = %q", got)
	}
	s, err := ParseStream("ee2/tv")
	if err != nil || s != (Stream{Origin: "ee2", Kind: domain.KindTV}) {
		t.Fatalf("ParseStream = %v, %v", s, err)
	}
	s, err = ParseStream("sa~k2x9/movie")
	if err != nil || s != (Stream{Origin: "sa~k2x9", Kind: domain.KindMovie}) {
		t.Fatalf("ParseStream of an incarnation = %v, %v", s, err)
	}
	for _, bad := range []string{"", "sa", "sa/", "/music", "sa/book", "sa/films", "Sa/music", "sa/music/1", "s a/music",
		"sa~/music", "~k2/music", "sa~K2/music", "sa~k2~k3/music", "sa~k-2/music", "2a~k2/music"} {
		if s, err := ParseStream(bad); err == nil {
			t.Errorf("ParseStream(%q) = %v, want an error", bad, s)
		}
	}
}

func TestDotJSONIsAnObject(t *testing.T) {
	d := Dot{Stream: saMusic, Counter: 413}
	b, err := json.Marshal(d)
	if err != nil || string(b) != `{"origin":"sa","kind":"music","counter":413}` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var back Dot
	if err := json.Unmarshal(b, &back); err != nil || back != d {
		t.Fatalf("Unmarshal = %v, %v", back, err)
	}
	for _, bad := range []string{
		`{"origin":"sa","kind":"music","counter":0}`,
		`{"origin":"sa","kind":"music"}`,
		`{"origin":"SA","kind":"music","counter":1}`,
		`{"origin":"sa","kind":"book","counter":1}`,
		`{"origin":"sa","kind":"music","counter":-1}`,
		`[]`,
	} {
		if err := json.Unmarshal([]byte(bad), &back); err == nil {
			t.Errorf("Unmarshal(%s) accepted", bad)
		}
	}
}

func TestOriginNamesTheNodeAndItsIncarnation(t *testing.T) {
	if got := OriginOf("sa", "k2x9"); got != "sa~k2x9" {
		t.Fatalf("OriginOf = %q", got)
	}
	if got := OriginOf("sa", ""); got != "sa" {
		t.Fatalf("OriginOf without an incarnation = %q", got)
	}
	for origin, node := range map[string]string{"sa~k2x9": "sa", "sa": "sa", "ee2~0": "ee2"} {
		if got := NodeOf(origin); got != node {
			t.Errorf("NodeOf(%q) = %q, want %q", origin, got, node)
		}
		if got := (Stream{Origin: origin, Kind: domain.KindTV}).Node(); got != node {
			t.Errorf("Stream %q Node() = %q, want %q", origin, got, node)
		}
	}
}

func TestDotJSONKeepsTheIncarnation(t *testing.T) {
	d := Dot{Stream: Stream{Origin: "sa~k2x9", Kind: domain.KindMovie}, Counter: 3}
	b, _ := json.Marshal(d)
	var back Dot
	if err := json.Unmarshal(b, &back); err != nil || back != d {
		t.Fatalf("%s: Unmarshal = %v, %v", b, back, err)
	}
}

func TestDotCompareOrdersByStreamThenCounter(t *testing.T) {
	a := Dot{Stream: eeMusic, Counter: 9}
	b := Dot{Stream: saMusic, Counter: 1}
	c := Dot{Stream: saMusic, Counter: 2}
	if a.Compare(b) >= 0 || b.Compare(c) >= 0 || c.Compare(a) <= 0 || b.Compare(b) != 0 {
		t.Fatal("dot order wrong")
	}
}

func TestVersionVectorAdvancesOnlyOverContiguousCounters(t *testing.T) {
	v := VersionVector{}
	held := map[uint64]bool{2: true, 3: true, 5: true}
	has := func(c uint64) bool { return held[c] }
	if v.Advance(saMusic, has) || v[saMusic] != 0 {
		t.Fatalf("advanced over a gap: %v", v)
	}
	held[1] = true
	if !v.Advance(saMusic, has) || v[saMusic] != 3 {
		t.Fatalf("after the gap filled: %v", v)
	}
	if v.Advance(saMusic, has) || v[saMusic] != 3 {
		t.Fatalf("moved past the next gap: %v", v)
	}
	held[4] = true
	if !v.Advance(saMusic, has) || v[saMusic] != 5 {
		t.Fatalf("after the second gap filled: %v", v)
	}
}

func TestVersionVectorCovers(t *testing.T) {
	v := VersionVector{saMusic: 3}
	cases := map[Dot]bool{
		{Stream: saMusic, Counter: 1}: true,
		{Stream: saMusic, Counter: 3}: true,
		{Stream: saMusic, Counter: 4}: false,
		{Stream: eeMusic, Counter: 1}: false,
		{Stream: saMovie, Counter: 1}: false,
	}
	for d, want := range cases {
		if got := v.Covers(d); got != want {
			t.Errorf("Covers(%v) = %v, want %v", d, got, want)
		}
	}
	var none VersionVector
	if none.Covers(Dot{Stream: saMusic, Counter: 1}) {
		t.Fatal("nil vector covers a dot")
	}
}

func TestVersionVectorJoinTakesTheMaxPerStream(t *testing.T) {
	a := VersionVector{saMusic: 3, eeMusic: 9}
	b := VersionVector{saMusic: 5, eeTV: 2}
	want := VersionVector{saMusic: 5, eeMusic: 9, eeTV: 2}
	if got := a.Join(b); !reflect.DeepEqual(got, want) {
		t.Fatalf("Join = %v", got)
	}
	if got := b.Join(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("Join is not commutative: %v", got)
	}
	if a[saMusic] != 3 || len(b) != 2 {
		t.Fatal("Join changed its inputs")
	}
}

func TestMeetTakesTheMinPerStream(t *testing.T) {
	a := VersionVector{saMusic: 3, eeMusic: 9, eeTV: 4}
	b := VersionVector{saMusic: 5, eeMusic: 2}
	want := VersionVector{saMusic: 3, eeMusic: 2}
	if got := Meet(a, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("Meet = %v", got)
	}
	if got := Meet(a); !reflect.DeepEqual(got, a) {
		t.Fatalf("Meet of one = %v", got)
	}
	if got := Meet(); len(got) != 0 {
		t.Fatalf("Meet of none = %v", got)
	}
}

func TestMissingListsWhatTheOtherLacks(t *testing.T) {
	mine := VersionVector{saMusic: 7, eeMusic: 4, eeTV: 2, saMovie: 1}
	theirs := VersionVector{saMusic: 3, eeMusic: 4, eeTV: 5}
	want := []Span{
		{Stream: saMovie, After: 0, Upto: 1},
		{Stream: saMusic, After: 3, Upto: 7},
	}
	if got := mine.Missing(theirs); !reflect.DeepEqual(got, want) {
		t.Fatalf("Missing = %v", got)
	}
	if got := theirs.Missing(theirs); len(got) != 0 {
		t.Fatalf("Missing of itself = %v", got)
	}
}

func TestOnlyKeepsTheGivenKinds(t *testing.T) {
	v := VersionVector{saMusic: 7, eeMusic: 4, eeTV: 2, saMovie: 1}
	want := VersionVector{saMusic: 7, eeMusic: 4, saMovie: 1}
	if got := v.Only(domain.KindMusic, domain.KindMovie); !reflect.DeepEqual(got, want) {
		t.Fatalf("Only = %v", got)
	}
}

func TestVersionVectorJSON(t *testing.T) {
	v := VersionVector{saMusic: 412, eeMusic: 37}
	b, err := json.Marshal(v)
	if err != nil || string(b) != `{"ee/music":37,"sa/music":412}` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var back VersionVector
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, v) {
		t.Fatalf("Unmarshal = %v, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"sa/films":1}`), &back); err == nil {
		t.Fatal("Unmarshal accepted a bad stream")
	}
}
