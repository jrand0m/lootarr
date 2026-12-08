// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import "fmt"

// Mode is the membership mode every node of a federation shares.
type Mode string

const (
	// ObservedRemove replicates removals: an item stays present while some
	// add tag is not removed (add-wins).
	ObservedRemove Mode = "observed-remove"
	// GrowOnly replicates additions only: removals stay on the node that
	// made them.
	GrowOnly Mode = "grow-only"
)

// ParseMode reads a configured mode.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case ObservedRemove, GrowOnly:
		return m, nil
	}
	return "", fmt.Errorf("unknown membership mode %q (observed-remove or grow-only)", s)
}
