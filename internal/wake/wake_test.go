// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wake

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPokesCollapseAndNeverBlock(t *testing.T) {
	s := New()
	s.Poke()
	s.Poke() // would block on a full channel without the default
	select {
	case <-s:
	default:
		t.Fatal("no wake-up pending")
	}
	select {
	case <-s:
		t.Fatal("two wake-ups were kept")
	default:
	}
}

func TestSleepEndsWithItsContext(t *testing.T) {
	if err := Sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Fatal(err)
	}
}

func TestAZeroSleepOnlyReportsTheContext(t *testing.T) {
	if Sleep(context.Background(), 0) != nil || Sleep(context.Background(), -time.Second) != nil {
		t.Fatal("a live context")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 64; i++ { // a zero timer racing the context would answer nil sometimes
		if !errors.Is(Sleep(ctx, 0), context.Canceled) {
			t.Fatal("an ended context")
		}
	}
}
