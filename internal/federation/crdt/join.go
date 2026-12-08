// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

// Join merges a received delta (or any partial document) into the local
// document of the same item. ctx is the local causal context: this node's
// seen vector joined with its compaction floors. An incoming add tag the
// context covers but the local document no longer holds was removed and
// compacted here, so it is dropped: a stale or forgotten peer cannot bring a
// removed item back.
func Join(local Item, ctx VersionVector, in Item) Item { return JoinState(local, ctx, in, nil) }

// JoinState merges two full documents of the same item, each with the causal
// context of the node it came from (for a state transfer, the vector the
// sender reported with its first page). A tag (added or removed) one side's
// context covers but that side no longer holds is dropped from the other side
// as well. With equal contexts the join is commutative, associative and
// idempotent; Join is JoinState with no context for the incoming side.
func JoinState(a Item, ca VersionVector, b Item, cb VersionVector) Item {
	out := Item{
		Key:     a.Key,
		Adds:    map[Dot]HLC{},
		Removed: map[Dot]struct{}{},
		Fields:  joinRegisters(a.Fields, b.Fields),
		Hints:   joinRegisters(a.Hints, b.Hints),
	}
	if out.Key.IsZero() {
		out.Key = b.Key
	}
	keepTags(out.Adds, a.Adds, b, cb, laterStamp)
	keepTags(out.Adds, b.Adds, a, ca, laterStamp)
	keepTags(out.Removed, a.Removed, b, cb, either)
	keepTags(out.Removed, b.Removed, a, ca, either)
	return out
}

// keepTags copies the tags of from into dst, except those other's context
// covers while other no longer holds them (they were compacted there).
func keepTags[V any](dst, from map[Dot]V, other Item, otherCtx VersionVector, merge func(V, V) V) {
	for d, v := range from {
		if otherCtx.Covers(d) && !other.holds(d) {
			continue
		}
		if cur, ok := dst[d]; ok {
			v = merge(cur, v)
		}
		dst[d] = v
	}
}

func laterStamp(a, b HLC) HLC {
	if a.Compare(b) < 0 {
		return b
	}
	return a
}

func either(a, _ struct{}) struct{} { return a }

func joinRegisters[K comparable](a, b map[K]Register) map[K]Register {
	out := map[K]Register{}
	for _, m := range []map[K]Register{a, b} {
		for k, r := range m {
			if cur, ok := out[k]; ok {
				r = cur.Join(r)
			}
			out[k] = r
		}
	}
	return out
}
