// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// healthLog records health reports by ref.
type healthLog struct {
	mu   sync.Mutex
	last map[domain.IntegrationRef]string // "ok" or "<class>: <msg>"
}

func (h *healthLog) OK(ref domain.IntegrationRef) { h.set(ref, "ok") }

func (h *healthLog) Fail(ref domain.IntegrationRef, class, msg string) {
	h.set(ref, fmt.Sprintf("%s: %s", class, msg))
}

func (h *healthLog) set(ref domain.IntegrationRef, v string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last == nil {
		h.last = map[domain.IntegrationRef]string{}
	}
	h.last[ref] = v
}

func (h *healthLog) of(ref domain.IntegrationRef) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last[ref]
}

// manualClock is a wall clock that moves only by hand and never fires timers
// by itself; armed timers are kept for inspection.
type manualClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*manualTimer
}

type manualTimer struct {
	at      time.Time
	f       func()
	stopped bool
}

func (t *manualTimer) Stop() bool { was := !t.stopped; t.stopped = true; return was }

func (c *manualClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *manualClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &manualTimer{at: c.now.Add(d), f: f}
	c.timers = append(c.timers, t)
	return t
}

// armed lists the live timers' due times.
func (c *manualClock) armed() []time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []time.Time
	for _, t := range c.timers {
		if !t.stopped {
			out = append(out, t.at)
		}
	}
	return out
}

// fire moves to t and runs every live timer due by then.
func (c *manualClock) fire(t time.Time) {
	c.mu.Lock()
	c.now = t
	var due []*manualTimer
	for _, tm := range c.timers {
		if !tm.stopped && !tm.at.After(t) {
			tm.stopped = true
			due = append(due, tm)
		}
	}
	c.mu.Unlock()
	for _, tm := range due {
		tm.f()
	}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func nodeConfig(id string) config.Federation {
	return config.Federation{Enabled: true, Node: config.FederationNode{ID: id, Name: id}, Mode: "observed-remove",
		PushDelay: 2 * time.Second, SyncInterval: 5 * time.Minute, HintWait: 10 * time.Minute, SearchesPerHour: 30,
		Peers: map[string]config.FederationPeer{}}
}

// started builds and starts a service on a fresh store with the given deps
// overrides applied; it stops at cleanup.
func started(t *testing.T, cfg config.Federation, tweak func(*Deps)) (*Service, *Deps) {
	t.Helper()
	d := &Deps{Config: func() config.Federation { return cfg }, Store: testkit.Store(t).Federation(), Bus: &testkit.Recorder{},
		Health: &healthLog{}, Clock: &manualClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}, Log: quietLog()}
	if tweak != nil {
		tweak(d)
	}
	s := New(*d)
	if err := s.Start(bg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s, d
}

// mergeLocalForTest merges changes on the worker as if this node held them.
func (s *Service) mergeLocalForTest(ds ...crdt.Delta) ([]crdt.ItemKey, error) {
	var keys []crdt.ItemKey
	err := s.do(bg, CmdMergeDeltas, func(ctx context.Context) (err error) {
		keys, err = s.mergeDeltas(ctx, ds)
		return err
	})
	return keys, err
}

// searchLog is a Searcher that records normal search requests.
type searchLog struct {
	mu   sync.Mutex
	refs []domain.ItemRef
}

func (l *searchLog) Search(_ context.Context, ref domain.ItemRef) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refs = append(l.refs, ref)
	return nil
}

func (l *searchLog) searched() []domain.ItemRef {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]domain.ItemRef{}, l.refs...)
}

func (l *searchLog) SearchOne(context.Context, Target, domain.ObjectKey) ([]domain.Release, error) {
	return nil, nil
}

func (l *searchLog) GrabHinted(context.Context, Target, HintedRelease) (Decision, error) {
	return Decision{}, nil
}

func (l *searchLog) DecideHinted(context.Context, Target, HintedRelease) (Decision, error) {
	return Decision{}, nil
}
