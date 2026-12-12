// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"maps"
	"slices"
	"sync"

	"github.com/jrand0m/lootarr/internal/guard"
)

// Slot places one entry of a grouped wanted index: the parent it belongs to
// (an artist, a series, an author), its own id and why it is wanted.
type Slot struct {
	Group, ID int64
	Reason    Reason
}

// Grouped is the wanted index of a kind whose items sit under a parent:
// albums under artists, episodes under series, book units under authors.
// Entries that are not wanted are never kept.
type Grouped[E any] struct {
	mu      sync.RWMutex
	items   map[int64]E
	byGroup map[int64]map[int64]bool
	slot    func(E) Slot
}

// NewGrouped returns an empty index; slot places each entry.
func NewGrouped[E any](slot func(E) Slot) *Grouped[E] {
	return &Grouped[E]{items: map[int64]E{}, byGroup: map[int64]map[int64]bool{}, slot: slot}
}

// PutGroup replaces a parent's wanted entries.
func (x *Grouped[E]) PutGroup(group int64, entries []E) {
	guard.Do(&x.mu, func() {
		x.dropGroup(group)
		for _, e := range entries {
			x.put(e)
		}
	})
}

// Put files one entry, dropping it when it is not wanted.
func (x *Grouped[E]) Put(e E) {
	guard.Do(&x.mu, func() {
		sl := x.slot(e)
		delete(x.items, sl.ID)
		delete(x.byGroup[sl.Group], sl.ID)
		x.put(e)
	})
}

func (x *Grouped[E]) put(e E) {
	sl := x.slot(e)
	if sl.Reason == ReasonNotWanted {
		return
	}
	x.items[sl.ID] = e
	if x.byGroup[sl.Group] == nil {
		x.byGroup[sl.Group] = map[int64]bool{}
	}
	x.byGroup[sl.Group][sl.ID] = true
}

// RemoveGroup drops a parent's entries.
func (x *Grouped[E]) RemoveGroup(group int64) { guard.Do(&x.mu, func() { x.dropGroup(group) }) }

func (x *Grouped[E]) dropGroup(group int64) {
	for id := range x.byGroup[group] {
		delete(x.items, id)
	}
	delete(x.byGroup, group)
}

// Wanted reports whether an item is in the index.
func (x *Grouped[E]) Wanted(id int64) (E, bool) {
	var e E
	ok := guard.Read(x.mu.RLocker(), func() (found bool) { e, found = x.items[id]; return found })
	return e, ok
}

// Keep returns, in order, the ids still in the index.
func (x *Grouped[E]) Keep(ids []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { _, ok := x.Wanted(id); return !ok })
}

// Of lists a parent's wanted ids, ascending.
func (x *Grouped[E]) Of(group int64) []int64 {
	return guard.Read(x.mu.RLocker(), func() []int64 { return slices.Sorted(maps.Keys(x.byGroup[group])) })
}

// IDs lists the wanted ids.
func (x *Grouped[E]) IDs() []int64 { return LockedIDs(&x.mu, x.items) }

// Count is the number of wanted items with reason r.
func (x *Grouped[E]) Count(r Reason) int {
	return LockedCount(&x.mu, x.items, func(e E) Reason { return x.slot(e).Reason }, r)
}

// Len is the number of wanted items.
func (x *Grouped[E]) Len() int { return guard.Read(x.mu.RLocker(), func() int { return len(x.items) }) }

// Page lists the entries of one reason by ascending id after cursor; next
// is the cursor of the following page (0 = none).
func (x *Grouped[E]) Page(reason Reason, cursor int64, limit int) ([]E, int64) {
	return lockedPage(&x.mu, x.items, func(e E) bool { return x.slot(e).Reason == reason }, cursor, limit)
}

// lockedPage lists, under the read lock, the entries of m that match by
// ascending id after cursor, at most limit; next is the last id listed when
// more follow (0 = none).
func lockedPage[E any](mu *sync.RWMutex, m map[int64]E, match func(E) bool, cursor int64, limit int) ([]E, int64) {
	mu.RLock()
	defer mu.RUnlock()
	ids := make([]int64, 0, len(m))
	for id, e := range m {
		if id > cursor && match(e) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var next int64
	if len(ids) > limit {
		ids, next = ids[:limit], ids[limit-1]
	}
	out := make([]E, len(ids))
	for i, id := range ids {
		out[i] = m[id]
	}
	return out, next
}
