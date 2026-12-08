// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Dump writes the observable state of items canonically: one line per item
// in key order with its presence, its fields by name and its hints by unit
// and quality, each with value and stamp. Tags and tombstones are left out
// (compaction timing differs between nodes), and so are absent items with
// nothing else to show. Nodes that agree write the same bytes.
func Dump(items []Item) []byte {
	sorted := slices.SortedFunc(slices.Values(items), func(a, b Item) int { return cmp.Compare(a.Key.String(), b.Key.String()) })
	var b strings.Builder
	for _, it := range sorted {
		if it.Present() || len(it.Fields) > 0 || len(it.Hints) > 0 {
			dumpItem(&b, it)
		}
	}
	return []byte(b.String())
}

func dumpItem(b *strings.Builder, it Item) {
	b.WriteString(it.Key.String())
	b.WriteString(map[bool]string{true: "\tpresent", false: "\tabsent"}[it.Present()])
	for _, f := range slices.Sorted(maps.Keys(it.Fields)) {
		dumpRegister(b, "f:"+f, it.Fields[f])
	}
	for _, k := range slices.SortedFunc(maps.Keys(it.Hints), compareHintKeys) {
		dumpRegister(b, "h:"+k.Unit+"/"+k.Quality, it.Hints[k])
	}
	b.WriteByte('\n')
}

func dumpRegister(b *strings.Builder, name string, r Register) {
	b.WriteString("\t" + name + "=" + string(r.Value) + "@" + r.Stamp.String())
}
