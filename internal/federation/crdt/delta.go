// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Delta is one change: a partial document of one item, tagged with the dot
// of its stream and stamped with the clock of its origin. It is the unit of
// the change log, of pushes and of anti-entropy.
type Delta struct {
	Dot   Dot  `json:"dot"`
	Stamp HLC  `json:"stamp"`
	Item  Item `json:"item"`
}

// UnmarshalJSON parses a delta and checks that its dot, stamp and item
// belong together.
func (d *Delta) UnmarshalJSON(b []byte) error {
	type plain Delta
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if p.Stamp.IsZero() || p.Item.Key.IsZero() {
		return errors.New("delta without a stamp or an item")
	}
	if p.Dot.Stream.Kind != p.Item.Key.Kind() {
		return fmt.Errorf("delta %s/%d is not on a stream of the %s item", p.Dot.Stream, p.Dot.Counter, p.Item.Key)
	}
	*d = Delta(p)
	return nil
}
