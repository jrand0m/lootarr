// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"slices"
	"testing"
)

// item is a grouped entry: an id under a parent with a reason.
type item struct {
	parent, id int64
	reason     Reason
}

func newGrouped() *Grouped[item] {
	return NewGrouped(func(e item) Slot { return Slot{Group: e.parent, ID: e.id, Reason: e.reason} })
}

func TestAGroupKeepsOnlyItsWantedEntries(t *testing.T) {
	x := newGrouped()
	x.PutGroup(1, []item{{1, 10, ReasonMissing}, {1, 11, ReasonNotWanted}, {1, 12, ReasonCutoffUnmet}})
	x.PutGroup(2, []item{{2, 20, ReasonMissing}})
	if got := x.Of(1); !slices.Equal(got, []int64{10, 12}) {
		t.Fatalf("of 1: %v", got)
	}
	if x.Len() != 3 {
		t.Fatalf("len %d", x.Len())
	}
	if _, ok := x.Wanted(11); ok {
		t.Fatal("an entry that is not wanted was kept")
	}
	if e, ok := x.Wanted(12); !ok || e.reason != ReasonCutoffUnmet {
		t.Fatalf("12: %v %v", e, ok)
	}
	ids := x.IDs()
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{10, 12, 20}) {
		t.Fatalf("ids %v", ids)
	}
}

func TestPuttingAGroupAgainReplacesItsEntries(t *testing.T) {
	x := newGrouped()
	x.PutGroup(1, []item{{1, 10, ReasonMissing}, {1, 11, ReasonMissing}})
	x.PutGroup(2, []item{{2, 20, ReasonMissing}})
	x.PutGroup(1, []item{{1, 11, ReasonMissing}})
	if _, ok := x.Wanted(10); ok || !slices.Equal(x.Of(1), []int64{11}) {
		t.Fatalf("10 kept or group wrong: %v", x.Of(1))
	}
	x.RemoveGroup(1)
	if x.Len() != 1 || len(x.Of(1)) != 0 || !slices.Equal(x.Of(2), []int64{20}) {
		t.Fatalf("after removal: len %d, of 1 %v, of 2 %v", x.Len(), x.Of(1), x.Of(2))
	}
}

func TestPuttingOneEntryFilesOrDropsIt(t *testing.T) {
	x := newGrouped()
	x.Put(item{1, 10, ReasonMissing})
	x.Put(item{1, 11, ReasonMissing})
	if !slices.Equal(x.Of(1), []int64{10, 11}) {
		t.Fatalf("of 1: %v", x.Of(1))
	}
	x.Put(item{1, 10, ReasonNotWanted})
	if _, ok := x.Wanted(10); ok || !slices.Equal(x.Of(1), []int64{11}) {
		t.Fatalf("10 still wanted: %v", x.Of(1))
	}
	x.Put(item{1, 11, ReasonCutoffUnmet})
	if e, _ := x.Wanted(11); e.reason != ReasonCutoffUnmet || x.Len() != 1 {
		t.Fatalf("11 not replaced: %v, len %d", e, x.Len())
	}
}

func TestKeepDropsTheIDsNoLongerWantedInOrder(t *testing.T) {
	x := newGrouped()
	x.PutGroup(1, []item{{1, 10, ReasonMissing}, {1, 12, ReasonMissing}})
	ids := []int64{12, 11, 10}
	if got := x.Keep(ids); !slices.Equal(got, []int64{12, 10}) {
		t.Fatalf("keep %v", got)
	}
	if !slices.Equal(ids, []int64{12, 11, 10}) {
		t.Fatalf("the caller's ids changed: %v", ids)
	}
}

func TestPagesListOneReasonByIDAfterTheCursor(t *testing.T) {
	x := newGrouped()
	x.PutGroup(1, []item{{1, 4, ReasonMissing}, {1, 2, ReasonMissing}, {1, 3, ReasonCutoffUnmet}})
	x.PutGroup(2, []item{{2, 1, ReasonMissing}, {2, 5, ReasonMissing}})
	page, next := x.Page(ReasonMissing, 0, 2)
	if len(page) != 2 || page[0].id != 1 || page[1].id != 2 || next != 2 {
		t.Fatalf("first page %v next %d", page, next)
	}
	page, next = x.Page(ReasonMissing, next, 2)
	if len(page) != 2 || page[0].id != 4 || page[1].id != 5 || next != 0 {
		t.Fatalf("second page %v next %d", page, next)
	}
	page, next = x.Page(ReasonMissing, 1, 3)
	if len(page) != 3 || page[0].id != 2 || page[2].id != 5 || next != 0 {
		t.Fatalf("exact page %v next %d", page, next)
	}
	if page, _ := x.Page(ReasonCutoffUnmet, 3, 5); len(page) != 0 {
		t.Fatalf("the cursor is exclusive: %v", page)
	}
}

func TestCountCountsOneReason(t *testing.T) {
	x := newGrouped()
	x.PutGroup(1, []item{{1, 4, ReasonMissing}, {1, 2, ReasonMissing}, {1, 3, ReasonCutoffUnmet}})
	if x.Count(ReasonMissing) != 2 || x.Count(ReasonCutoffUnmet) != 1 {
		t.Fatalf("missing %d cutoff %d", x.Count(ReasonMissing), x.Count(ReasonCutoffUnmet))
	}
}

func TestUnkeyDropsAnIDAndTheKeysLeftEmpty(t *testing.T) {
	byKey := map[string][]int64{"a": {1, 2}, "b": {1}, "c": {3}}
	Unkey(byKey, []string{"a", "b", "missing"}, 1)
	if len(byKey) != 2 || !slices.Equal(byKey["a"], []int64{2}) || !slices.Equal(byKey["c"], []int64{3}) {
		t.Fatalf("%v", byKey)
	}
	if _, ok := byKey["missing"]; ok {
		t.Fatal("an absent key was added")
	}
}
