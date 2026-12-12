// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"cmp"
	"slices"
	"strings"
)

// Remove returns the scheduled archives beyond the newest keep, oldest
// first. Archives of every other kind stay until someone deletes them.
func Remove(list []Archive, keep int) []Archive {
	var scheduled []Archive
	for _, a := range list {
		if a.Kind == Scheduled {
			scheduled = append(scheduled, a)
		}
	}
	if len(scheduled) <= keep {
		return nil
	}
	NewestFirst(scheduled)
	out := scheduled[keep:]
	slices.Reverse(out)
	return out
}

// NewestFirst orders archives by creation time, newest first; within one
// second the later suffix (-2, -3, …) comes first.
func NewestFirst(list []Archive) {
	slices.SortFunc(list, func(a, b Archive) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(len(b.Name), len(a.Name)), strings.Compare(b.Name, a.Name))
	})
}
