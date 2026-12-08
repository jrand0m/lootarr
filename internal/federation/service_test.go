// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestStartRefusesAChangedNodeIDWithAConfigHealthError(t *testing.T) {
	st := testkit.Store(t).Federation()
	h := &healthLog{}
	cfg := nodeConfig("sa")
	d := Deps{Config: func() config.Federation { return cfg }, Store: st, Bus: &testkit.Recorder{}, Health: h,
		Clock: &manualClock{now: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}, Log: quietLog()}
	first := New(d)
	if err := first.Start(bg); err != nil {
		t.Fatal(err)
	}
	first.Stop()
	cfg = nodeConfig("ee")
	again := New(d)
	err := again.Start(bg)
	if !errors.Is(err, ErrNodeChanged) {
		t.Fatalf("want ErrNodeChanged, got %v", err)
	}
	if got := h.of(ConfigRef); !strings.HasPrefix(got, "config: ") || !strings.Contains(got, `"sa"`) {
		t.Fatalf("health %q", got)
	}
	if err := again.do(bg, CmdCaptureItem, func(context.Context) error { return nil }); !errors.Is(err, ErrStopped) {
		t.Fatalf("a refused service ran a command: %v", err)
	}
}

func TestCommandsRunOneAtATimeInOrder(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	var running, overlap atomic.Int32
	var mu sync.Mutex
	var order []int
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.do(bg, CmdMergeDeltas, func(context.Context) error {
				if running.Add(1) > 1 {
					overlap.Add(1)
				}
				mu.Lock()
				order = append(order, i)
				mu.Unlock()
				running.Add(-1)
				return nil
			})
		}()
	}
	wg.Wait()
	if overlap.Load() != 0 || len(order) != 20 {
		t.Fatalf("overlap %d ran %d", overlap.Load(), len(order))
	}
	var seq []int
	for i := range 3 {
		s.post(CmdCaptureItem, func(context.Context) error { mu.Lock(); seq = append(seq, i); mu.Unlock(); return nil })
	}
	_ = s.do(bg, CmdCaptureItem, func(context.Context) error { return nil })
	if len(seq) != 3 || seq[0] != 0 || seq[2] != 2 {
		t.Fatalf("posted commands out of order: %v", seq)
	}
}

func TestDoReturnsTheCommandError(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	boom := errors.New("boom")
	if err := s.do(bg, CmdApplyPending, func(context.Context) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestStopEndsTheWorkerAndPersistsTheClock(t *testing.T) {
	s, d := started(t, nodeConfig("sa"), nil)
	var stamp string
	_ = s.do(bg, CmdCaptureItem, func(context.Context) error {
		for range 5 {
			stamp = s.node.clock.Tick().String()
		}
		return nil
	})
	s.Stop()
	if err := s.do(bg, CmdCaptureItem, func(context.Context) error { return nil }); !errors.Is(err, ErrStopped) {
		t.Fatalf("command after stop: %v", err)
	}
	s.post(CmdCaptureItem, func(context.Context) error { t.Error("posted command ran after stop"); return nil })
	if n, _, _ := d.Store.Node(bg); n.HLC != stamp {
		t.Fatalf("stored clock %q, last stamp %q", n.HLC, stamp)
	}
	s.Stop() // twice is harmless
}

func TestDoGivesUpWhenTheCallerContextEnds(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	release := make(chan struct{})
	s.post(CmdSyncRound, func(context.Context) error { <-release; return nil })
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if err := s.do(ctx, CmdSyncRound, func(context.Context) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	close(release)
}

// Background work may start at any time (a peer request hashes a file), also
// while a caller waits in Settle; Settle returns once none is in flight.
func TestSettleWhileBackgroundWorkStarts(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	var ran atomic.Int32
	var settlers sync.WaitGroup
	for range 4 {
		settlers.Go(func() {
			for range 200 {
				s.Settle()
			}
		})
	}
	for range 400 {
		s.spawn(func(context.Context) { ran.Add(1) })
		s.background(func(context.Context) { ran.Add(1) })
	}
	settlers.Wait()
	s.Settle()
	if got := ran.Load(); got != 800 {
		t.Fatalf("settled with %d of 800 runs done", got)
	}
}
