// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import "maps"

// Compact drops the removed tags (and the adds they cancel) that this node
// (seen) and every acknowledged peer vector (acked) have seen: nobody can
// still send them as live adds, and Join drops them if a stale peer does.
// Presence, registers and hints never change.
func Compact(it Item, seen VersionVector, acked []VersionVector) Item {
	out := Item{Key: it.Key, Adds: maps.Clone(it.Adds), Removed: maps.Clone(it.Removed),
		Fields: maps.Clone(it.Fields), Hints: maps.Clone(it.Hints)}
	everyone := Meet(append([]VersionVector{seen}, acked...)...)
	for d := range it.Removed {
		if everyone.Covers(d) {
			delete(out.Removed, d)
			delete(out.Adds, d)
		}
	}
	return out
}
