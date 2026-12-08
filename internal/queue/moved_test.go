// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// A user's queue move is reported (the rotation drops its downplay mark); a
// level, a refused or a failed move is not.
func TestQueueMovesAreReported(t *testing.T) {
	e, c, _ := controlEnv(t)
	d := e.grab(t, "aaa")
	var moved []int64
	e.svc.d.Moved = func(_ context.Context, id int64) { moved = append(moved, id) }
	for _, p := range []plugin.Priority{plugin.PrioTop, plugin.PrioUp, plugin.PrioDown, plugin.PrioBottom, plugin.PrioHigh} {
		if err := e.svc.SetPriority(ctx, d.ID, p); err != nil {
			t.Fatal(p, err)
		}
	}
	if !slices.Equal(moved, []int64{d.ID, d.ID, d.ID, d.ID}) {
		t.Fatalf("%v", moved)
	}
	if err := e.svc.SetPriority(ctx, d.ID, "sideways"); err == nil {
		t.Fatal("unknown priority")
	}
	c.opErr = errors.New("boom")
	if err := e.svc.SetPriority(ctx, d.ID, plugin.PrioTop); err == nil || len(moved) != 4 {
		t.Fatalf("%v %v", err, moved)
	}
	c.opErr, e.svc.d.Moved = nil, nil
	if err := e.svc.SetPriority(ctx, d.ID, plugin.PrioTop); err != nil {
		t.Fatal("no listener is fine")
	}
}
