// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// faultyRepo fails chosen writes and counts prunes.
type faultyRepo struct {
	store.Chat
	finishErr, sentErr error
	prunes             []time.Time
}

func (f *faultyRepo) FinishUpdate(ctx context.Context, i string, id int64, now time.Time, r []store.ChatOutbox) error {
	if f.finishErr != nil {
		return f.finishErr
	}
	return f.Chat.FinishUpdate(ctx, i, id, now, r)
}

func (f *faultyRepo) Sent(ctx context.Context, id, msg int64) error {
	if f.sentErr != nil {
		return f.sentErr
	}
	return f.Chat.Sent(ctx, id, msg)
}

func (f *faultyRepo) Prune(ctx context.Context, before time.Time) error {
	f.prunes = append(f.prunes, before)
	return f.Chat.Prune(ctx, before)
}

func withFaults(f fixture) *faultyRepo {
	fr := &faultyRepo{Chat: f.repo}
	f.r.repo, f.r.conv.repo = fr, fr
	return fr
}

func logTo(f fixture) *bytes.Buffer {
	var b bytes.Buffer
	f.r.log = slog.New(slog.NewTextHandler(&b, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return &b
}

func sleeps(f fixture, ctx context.Context, cancel func(), after int) *[]time.Duration {
	var got []time.Duration
	f.r.clk.sleep = func(_ context.Context, d time.Duration) error {
		got = append(got, d)
		if len(got) == after {
			cancel()
		}
		return nil
	}
	return &got
}

func TestThePollLoopWaitsOnlyWhatItMust(t *testing.T) {
	// a failure waits its backoff, not the minimum cycle
	f := newRunner(t)
	f.bot.answers = []pollAnswer{{err: plugin.Wrap(plugin.ClassUnreachable, "down", nil)}}
	ctx, cancel := context.WithCancel(context.Background())
	got := sleeps(f, ctx, cancel, 1)
	f.r.poll(ctx)
	if len(*got) != 1 || (*got)[0] != 500*time.Millisecond {
		t.Fatalf("%v", *got)
	}
	// a poll that took 300 ms waits the rest of the second
	f = newRunner(t)
	f.bot.onPoll = func() { *f.now = f.now.Add(300 * time.Millisecond) }
	ctx, cancel = context.WithCancel(context.Background())
	got = sleeps(f, ctx, cancel, 1)
	f.r.poll(ctx)
	if (*got)[0] != 700*time.Millisecond {
		t.Fatalf("%v", *got)
	}
	// a poll one nanosecond short of the cycle still waits that nanosecond
	f = newRunner(t)
	f.bot.onPoll = func() { *f.now = f.now.Add(minPollCycle - 1) }
	ctx, cancel = context.WithCancel(context.Background())
	got = sleeps(f, ctx, cancel, 1)
	f.r.poll(ctx)
	if (*got)[0] != 1 {
		t.Fatalf("%v", *got)
	}
	// a long poll needs no wait at all
	f = newRunner(t)
	polls := 0
	ctx, cancel = context.WithCancel(context.Background())
	f.bot.onPoll = func() {
		*f.now = f.now.Add(2 * time.Second)
		if polls++; polls == 3 {
			cancel()
		}
	}
	got = sleeps(f, ctx, cancel, 99)
	f.r.poll(ctx)
	if len(*got) != 0 {
		t.Fatalf("slept after long polls: %v", *got)
	}
}

func TestPollAsksForTheConfiguredWait(t *testing.T) {
	for in, want := range map[int]int{0: 0, -5: 0, 1: 1, 25: 25, 40: maxPollSeconds} {
		f := newRunner(t)
		f.r.conv.setup.PollSeconds = in
		_, _ = f.r.pollOnce(context.Background())
		if f.bot.polls[0].WaitSeconds != want {
			t.Errorf("%d → %d", in, f.bot.polls[0].WaitSeconds)
		}
	}
}

func TestRecoveryIsReportedAfterAnyFailureAndLoggedAfterOffline(t *testing.T) {
	down := plugin.Wrap(plugin.ClassUnreachable, "down", nil)
	f := newRunner(t)
	logs := logTo(f)
	f.bot.answers = []pollAnswer{{err: down}, {}}
	_, _ = f.r.pollOnce(context.Background())
	_, _ = f.r.pollOnce(context.Background())
	if len(f.rep.list) != 1 || !f.rep.list[0].OK || strings.Contains(logs.String(), "back online") {
		t.Fatalf("one failure: %+v\n%s", f.rep.list, logs)
	}
	f = newRunner(t)
	logs = logTo(f)
	f.bot.answers = []pollAnswer{{err: down}, {err: down}, {err: down}, {}}
	for i := 0; i < 4; i++ {
		_, _ = f.r.pollOnce(context.Background())
	}
	if !strings.Contains(logs.String(), "back online") {
		t.Fatalf("three failures then recovery: %s", logs)
	}
	f = newRunner(t)
	f.bot.answers = []pollAnswer{{err: plugin.Errorf(plugin.ClassAuth, "no")}}
	if w, err := f.r.pollOnce(context.Background()); w != 0 || !errors.Is(err, errRejected) {
		t.Fatalf("%v %v", w, err)
	}
}

func TestHandleSurfacesStoreFailuresAndWakesOnlyForReplies(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1)
	fr := withFaults(f)
	fr.finishErr = errors.New("disk full")
	if err := f.r.handle(ctx, update(1, 1, "/help")); err == nil {
		t.Fatal("a failed write is not an error")
	}
	fr.finishErr = nil
	edited := update(2, 1, "/help")
	edited.Type = abi.UpdateEdited
	_ = f.r.handle(ctx, edited)
	select {
	case <-f.r.wake:
		t.Fatal("woken without a reply")
	default:
	}
	_ = f.r.handle(ctx, update(3, 1, "/help"))
	select {
	case <-f.r.wake:
	default:
		t.Fatal("not woken for a reply")
	}
}

func TestAcknowledgementFailuresAreOnlyLogged(t *testing.T) {
	f := newRunner(t)
	logs := logTo(f)
	f.r.acknowledge(context.Background(), &abi.ChatAnswerRequest{ButtonID: "a"})
	if strings.Contains(logs.String(), "acknowledgement") {
		t.Fatal("a delivered acknowledgement logged")
	}
	f.bot.ackErr = errors.New("too old")
	f.r.acknowledge(context.Background(), &abi.ChatAnswerRequest{ButtonID: "b"})
	if !strings.Contains(logs.String(), "acknowledgement") {
		t.Fatal("a failed acknowledgement not logged")
	}
}

func TestPruneRunsHourlyKeepingTwoDays(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	fr := withFaults(f)
	f.r.prune(ctx)
	f.r.prune(ctx)
	*f.now = f.now.Add(pruneEvery)
	f.r.prune(ctx)
	if len(fr.prunes) != 2 || !fr.prunes[0].Equal(t0.Add(-keepHistory)) {
		t.Fatalf("%v", fr.prunes)
	}
}

func TestSendRetriesOnItsOwnClock(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := newRunner(t)
	f.r.clk.now = time.Now
	f.bot.sendErr = []error{plugin.Wrap(plugin.ClassTimeout, "slow", nil)}
	now := time.Now()
	_ = f.repo.Enqueue(ctx, store.ChatOutbox{Instance: "phone", ChatID: 1, Message: say("x"), NextAt: now, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	go f.r.send(ctx)
	eventually(t, "the retry never ran", func() bool { f.bot.mu.Lock(); defer f.bot.mu.Unlock(); return len(f.bot.sent) == 1 })
}

func TestFlushOrderAndDropRules(t *testing.T) {
	ctx := context.Background()
	q := func(chat, edit int64, text string, next time.Time) store.ChatOutbox {
		return store.ChatOutbox{Instance: "phone", ChatID: chat, EditID: edit, Message: say(text), NextAt: next, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	}
	// an entry not due yet waits, alone in its chat
	f := newRunner(t)
	_ = f.repo.Enqueue(ctx, q(1, 0, "later", t0.Add(time.Minute)))
	if next := f.r.flush(ctx); len(f.bot.sent) != 0 || !next.Equal(t0.Add(time.Minute)) {
		t.Fatalf("%d %v", len(f.bot.sent), next)
	}
	// a gone edit is resent before what follows it in the chat
	f = newRunner(t)
	_ = f.repo.Enqueue(ctx, q(1, 1, "edit", t0), q(1, 0, "after", t0))
	f.bot.sendErr = []error{plugin.ErrNotFound}
	f.r.flush(ctx)
	if len(f.bot.sent) != 0 {
		t.Fatal("the next message overtook the resend")
	}
	f.r.flush(ctx)
	if len(f.bot.sent) != 2 || texts(f.bot.sent[0].Message)[0] != "edit" || f.bot.sent[0].EditMessageID != 0 {
		t.Fatalf("%+v", f.bot.sent)
	}
	// refused sends are dropped and the round goes on; a not-found send is dropped too
	for _, refusal := range []error{plugin.Errorf(plugin.ClassConfig, "blocked"), plugin.ErrNotFound, plugin.Errorf(plugin.ClassParse, "bad")} {
		f = newRunner(t)
		_ = f.repo.Enqueue(ctx, q(1, 0, "refused", t0), q(2, 0, "fine", t0))
		f.bot.sendErr = []error{refusal}
		f.r.flush(ctx)
		if p, _ := f.repo.Pending(ctx, "phone"); len(p) != 0 || len(f.bot.sent) != 1 || texts(f.bot.sent[0].Message)[0] != "fine" {
			t.Fatalf("%v: %d pending, sent %d", refusal, len(p), len(f.bot.sent))
		}
	}
	// an edit that times out is retried as an edit, counting attempts
	f = newRunner(t)
	_ = f.repo.Enqueue(ctx, q(1, 1, "edit", t0))
	f.bot.sendErr = []error{plugin.Wrap(plugin.ClassTimeout, "slow", nil), plugin.Wrap(plugin.ClassTimeout, "slow", nil)}
	f.r.flush(ctx)
	p, _ := f.repo.Pending(ctx, "phone")
	if len(p) != 1 || p[0].Attempts != 1 || p[0].EditID != 1 {
		t.Fatalf("%+v", p)
	}
	*f.now = p[0].NextAt
	f.r.flush(ctx)
	if p, _ := f.repo.Pending(ctx, "phone"); p[0].Attempts != 2 {
		t.Fatalf("%+v", p)
	}
}

func TestOutboxBookkeepingFailuresAreLogged(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	logs := logTo(f)
	fr := withFaults(f)
	_ = f.repo.Enqueue(ctx, store.ChatOutbox{Instance: "phone", ChatID: 1, Message: say("x"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0})
	f.r.flush(ctx)
	if strings.Contains(logs.String(), "outbox") {
		t.Fatal("a clean round logged")
	}
	fr.sentErr = errors.New("disk full")
	_ = f.repo.Enqueue(ctx, store.ChatOutbox{Instance: "phone", ChatID: 2, Message: say("y"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0})
	f.r.flush(ctx)
	if !strings.Contains(logs.String(), "disk full") {
		t.Fatal("not logged")
	}
}

func TestACancelledPollAsksForNoWait(t *testing.T) {
	f := newRunner(t)
	f.bot.answers = []pollAnswer{{err: context.Canceled}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if w, err := f.r.pollOnce(ctx); w != 0 || err == nil {
		t.Fatal(w, err)
	}
}

func TestAnEntryNotDueHoldsBackItsChat(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	later := store.ChatOutbox{Instance: "phone", ChatID: 1, Message: say("first"), NextAt: t0.Add(time.Minute), ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	now := later
	now.Message, now.NextAt = say("second"), t0
	_ = f.repo.Enqueue(ctx, later, now)
	f.r.flush(ctx)
	if len(f.bot.sent) != 0 {
		t.Fatal("the second message overtook the first")
	}
}

// A poll that brought updates is followed by the next one at once: a person
// typing a second command right after the first is not kept waiting for the
// rest of a poll cycle.
func TestAPollWithUpdatesPollsAgainAtOnce(t *testing.T) {
	f := newRunner(t)
	start := abi.ChatUpdate{ID: 1, Type: abi.UpdateMessage, ChatID: 9, UserID: 9, Text: "/start"}
	// the second answer repeats the first update only: nothing new, so it waits like an empty one
	f.bot.answers = []pollAnswer{{updates: []abi.ChatUpdate{start}}, {updates: []abi.ChatUpdate{start}}}
	ctx, cancel := context.WithCancel(context.Background())
	polls := 0
	f.bot.onPoll = func() {
		if polls++; polls == 3 {
			cancel()
		}
	}
	got := sleeps(f, ctx, cancel, 99)
	f.r.poll(ctx)
	if len(*got) != 2 || (*got)[0] != minPollCycle {
		t.Fatalf("slept %v over %d polls; want only the empty polls' cycles", *got, polls)
	}
}
