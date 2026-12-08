// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestClockUsesTheLastLogicalValueBeforeMovingOn(t *testing.T) {
	c := NewClock("sa", HLC{Wall: 50, Logical: math.MaxUint32 - 1, Node: "sa"}, (&fakeTime{ms: 50}).now)
	if got := c.Tick(); got != (HLC{Wall: 50, Logical: math.MaxUint32, Node: "sa"}) {
		t.Fatalf("tick to the largest logical value %v", got)
	}
}

func TestHintTitleOfTheLongestAllowedLengthPasses(t *testing.T) {
	h := Hint{Title: strings.Repeat("é", maxTitle), Protocol: domain.ProtoUsenet, Size: 1, Quality: "web-1080p",
		IndexerDef: "newznab@indexer.example.com"}
	if err := h.Check(listed); err != nil {
		t.Fatalf("title of %d runes: %v", maxTitle, err)
	}
	h.Title += "é"
	if h.Check(listed) == nil {
		t.Fatal("title one rune too long passed")
	}
}

func TestDumpWritesAnAbsentItemWithASingleFieldOrHint(t *testing.T) {
	field := NewItem(movie603)
	field.Fields["monitored"] = reg("false", stamp(1, "sa"))
	hint := NewItem(series1399)
	hint.Hints[HintKey{Quality: "web-720p"}] = reg(`{"t":1}`, stamp(2, "sa"))
	want := "movie:tmdb:603\tabsent\tf:monitored=false@0000000000001.0000000000.sa\n" +
		"tv:tmdb:1399\tabsent\th:/web-720p={\"t\":1}@0000000000002.0000000000.sa\n"
	if got := string(Dump([]Item{hint, field})); got != want {
		t.Fatalf("Dump =\n%s\nwant\n%s", got, want)
	}
}

func TestJoinTakesEveryFieldOfAFullerIncomingItem(t *testing.T) {
	in := NewItem(movie603)
	in.Fields["monitored"] = reg("true", stamp(1, "ee"))
	in.Fields["profile"] = reg(`"hd"`, stamp(1, "ee"))
	got := Join(NewItem(movie603), nil, in)
	if !reflect.DeepEqual(got.Fields, in.Fields) {
		t.Fatalf("fields = %v", got.Fields)
	}
}
