// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package httpx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// slowPaced is a client that knows ref may be asked once an hour and has
// just asked it, so the next slot is about an hour away.
func slowPaced(t *testing.T, sleep func(context.Context, time.Duration) error) (*Client, *scripted, *fakeClock, domain.IntegrationRef, *health.Registry) {
	t.Helper()
	clk := newFakeClock()
	rt := &scripted{clk: clk}
	reg := health.New(nil, nil, nil)
	if sleep == nil {
		sleep = clk.sleep
	}
	c := New(Options{Transport: rt, Now: clk.now, Sleep: sleep, Reporter: reg, Default: Limits{Rate: 1000, Burst: 1000},
		Learning: Learning{Enabled: true}})
	ref := domain.IntegrationRef{Type: "indexer", Key: "slow"}
	c.Declare(ref, time.Hour, 1)
	send(t, c.For(ref), 1)
	return c, rt, clk, ref, reg
}

func TestPacedWaitPastTheDeadlineFailsFastAsQueued(t *testing.T) {
	c, rt, clk, ref, reg := slowPaced(t, nil)
	before := clk.now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := c.For(ref).Do(mustReq(t, "GET", svc, "").WithContext(ctx))
	var q ErrQueued
	if !errors.As(err, &q) || !q.Until.After(before.Add(time.Hour)) || len(rt.at) != 1 {
		t.Fatalf("err %v, attempts %d", err, len(rt.at))
	}
	if !clk.now().Equal(before) {
		t.Fatalf("waited %v for a slot past the deadline", clk.now().Sub(before))
	}
	if plugin.ClassifyTransport(err) != plugin.ClassRateLimited {
		t.Fatalf("class %q", plugin.ClassifyTransport(err))
	}
	if at := plugin.RetryAt(err, clk.now()); at == nil || !at.Equal(q.Until) {
		t.Fatalf("retry at %v", at)
	}
	if h, _ := reg.Get(ref); h.LastErrorClass != "" {
		t.Fatalf("own pacing reported as the service's failure: %+v", h)
	}
	// the slot was not booked: a caller that may wait gets the same one
	_, err = c.For(ref).Do(mustReq(t, "GET", svc, ""))
	if err != nil || len(rt.at) != 2 || !rt.at[1].Equal(q.Until) {
		t.Fatalf("err %v, sent at %v, slot %v", err, rt.at, q.Until)
	}
}

func TestPacedWaitIsAnnounced(t *testing.T) {
	c, rt, _, ref, _ := slowPaced(t, nil)
	var got []time.Time
	ctx := WithQueueNotice(context.Background(), func(until time.Time) { got = append(got, until) })
	if _, err := c.For(ref).Do(mustReq(t, "GET", svc, "").WithContext(ctx)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Equal(rt.at[1]) {
		t.Fatalf("notices %v, sent %v", got, rt.at)
	}
	got = nil
	if _, err := c.Do(mustReq(t, "GET", "http://free.example.org/", "").WithContext(ctx)); err != nil || len(got) != 0 {
		t.Fatalf("an unpaced request announced a wait: %v %v", got, err)
	}
}

func TestCancelledWaitGivesItsSlotBack(t *testing.T) {
	var waits []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	var clk *fakeClock
	sleep := func(sctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		if len(waits) == 1 {
			cancel() // the caller gives up while queued
			return context.Canceled
		}
		return clk.sleep(sctx, d)
	}
	c, _, fc, ref, _ := slowPaced(t, sleep)
	clk = fc
	if _, err := c.For(ref).Do(mustReq(t, "GET", svc, "").WithContext(ctx)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if _, err := c.For(ref).Do(mustReq(t, "GET", svc, "")); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 2 || waits[1] != waits[0] {
		t.Fatalf("a cancelled wait kept its slot: waits %v", waits)
	}
}

func TestHostRateWaitPastTheDeadlineFailsFastAndKeepsTheToken(t *testing.T) {
	clk := newFakeClock()
	rt := &scripted{clk: clk}
	c := New(Options{Transport: rt, Now: clk.now, Sleep: clk.sleep, MaxRetries: -1})
	c.SetLimits("svc.example.org", Limits{Rate: 1.0 / 3600, Burst: 1})
	send(t, c, 1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := c.Do(mustReq(t, "GET", svc, "").WithContext(ctx))
	var q ErrQueued
	if !errors.As(err, &q) || !q.Until.Equal(clk.now().Add(time.Hour)) || len(rt.at) != 1 {
		t.Fatalf("err %v, attempts %d", err, len(rt.at))
	}
	send(t, c, 1)
	if len(rt.at) != 2 || !rt.at[1].Equal(q.Until) {
		t.Fatalf("sent at %v, slot %v", rt.at, q.Until)
	}
}

// A server error on a request without a body is retried; a hold of exactly
// the longest wait is waited out rather than failed.
func TestRetriesServerErrorsAndWaitsOutAHoldAtTheLimit(t *testing.T) {
	clk := newFakeClock()
	rt := &scripted{clk: clk, codes: []int{500, 200}}
	c := New(Options{Transport: rt, Now: clk.now, Sleep: clk.sleep, Jitter: func(int64) int64 { return 0 }})
	if resp, err := c.Do(mustReq(t, "GET", svc, "")); err != nil || resp.StatusCode != 200 || len(rt.at) != 2 {
		t.Fatalf("500 not retried: %v attempts %d", err, len(rt.at))
	}

	held := &scripted{clk: clk, codes: []int{503}, hdrs: []map[string]string{{"Retry-After": "30"}}}
	c = New(Options{Transport: held, Now: clk.now, Sleep: clk.sleep, MaxRetries: -1, Learning: Learning{Enabled: true}})
	send(t, c, 1)
	if _, err := c.Do(mustReq(t, "GET", svc, "")); err != nil || len(held.at) != 2 || held.at[1].Sub(held.at[0]) != 30*time.Second {
		t.Fatalf("a 30 s hold (the longest wait) was not waited out: %v %v", err, held.at)
	}
}

// A body that cannot be read again is never resent, even after a 429.
func TestDoesNotResendABodyThatCannotBeRewound(t *testing.T) {
	clk := newFakeClock()
	rt := &scripted{clk: clk, codes: []int{429, 200}}
	c := New(Options{Transport: rt, Now: clk.now, Sleep: clk.sleep, Jitter: func(int64) int64 { return 0 }})
	req, err := http.NewRequest("POST", svc, io.NopCloser(strings.NewReader("once")))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := c.Do(req); err != nil || resp.StatusCode != 429 || len(rt.at) != 1 {
		t.Fatalf("resent a one-shot body: %v attempts %d", err, len(rt.at))
	}
}

// nextSlot is when ref's learner would next send.
func nextSlot(c *Client, ref domain.IntegrationRef) time.Time {
	l := c.learn.get(RefKey(ref))
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.next
}

// Searches that do not send to an indexer (its host's next token is past
// their deadline) leave the indexer's own slot where it was; a search that
// is sent takes it.
func TestUnsentSearchesKeepTheIndexerSlotAndASentOneTakesIt(t *testing.T) {
	clk := newFakeClock()
	rt := &scripted{clk: clk}
	c := New(Options{Transport: rt, Now: clk.now, Sleep: clk.sleep, MaxRetries: -1, Learning: Learning{Enabled: true}})
	c.SetLimits("svc.example.org", Limits{Rate: 1.0 / 3600, Burst: 1})
	ref := domain.IntegrationRef{Type: "indexer", Key: "slow"}
	c.Declare(ref, time.Hour, 1)
	send(t, c, 1) // another caller takes the host's only token
	before := nextSlot(c, ref)
	for range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		_, err := c.For(ref).Do(mustReq(t, "GET", svc, "").WithContext(ctx))
		cancel()
		if !errors.As(err, new(ErrQueued)) {
			t.Fatalf("err %v", err)
		}
	}
	if got := nextSlot(c, ref); !got.Equal(before) || len(rt.at) != 1 {
		t.Fatalf("unsent searches moved the slot from %v to %v (attempts %d)", before, got, len(rt.at))
	}
	send(t, c.For(ref), 1)
	if got := nextSlot(c, ref); len(rt.at) != 2 || !got.After(rt.at[1]) {
		t.Fatalf("a sent search did not take its slot: next %v, sent %v", got, rt.at)
	}
}
