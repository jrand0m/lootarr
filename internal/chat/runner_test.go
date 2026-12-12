// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wake"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// fakeBot answers polls from a script and records sends.
type fakeBot struct {
	mu      sync.Mutex
	polls   []abi.ChatPollRequest
	answers []pollAnswer
	sendErr []error
	sent    []abi.ChatSendRequest
	acks    []abi.ChatAnswerRequest
	onPoll  func()
	ackErr  error

	feedback    []abi.ChatFeedbackRequest
	feedbackErr error
	events      []string // what reached the platform and the work, in order
}

func (b *fakeBot) Answer(_ context.Context, r abi.ChatAnswerRequest) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.acks = append(b.acks, r)
	b.events = append(b.events, "answer")
	return b.ackErr
}

func (b *fakeBot) Feedback(_ context.Context, r abi.ChatFeedbackRequest) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, "feedback:"+r.State)
	if b.feedbackErr != nil {
		return b.feedbackErr
	}
	b.feedback = append(b.feedback, r)
	return nil
}

// note records an event of the work in the platform's order.
func (b *fakeBot) note(e string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, e)
}

type pollAnswer struct {
	updates []abi.ChatUpdate
	err     error
}

func (b *fakeBot) Test(context.Context) error { return nil }
func (b *fakeBot) Setup(context.Context) (abi.ChatSetup, error) {
	return abi.ChatSetup{PollSeconds: 25}, nil
}
func (b *fakeBot) Poll(_ context.Context, r abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.polls = append(b.polls, r)
	if b.onPoll != nil {
		b.onPoll()
	}
	if len(b.answers) == 0 {
		return nil, nil
	}
	a := b.answers[0]
	b.answers = b.answers[1:]
	return a.updates, a.err
}

func (b *fakeBot) Send(_ context.Context, r abi.ChatSendRequest) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.sendErr) > 0 {
		err := b.sendErr[0]
		b.sendErr = b.sendErr[1:]
		if err != nil {
			b.events = append(b.events, "send failed")
			return 0, err
		}
	}
	b.sent = append(b.sent, r)
	b.events = append(b.events, map[bool]string{true: "edit", false: "send"}[r.EditMessageID != 0])
	return int64(100 + len(b.sent)), nil
}

// reports records health observations.
type reports struct{ list []health.Observation }

func (r *reports) Report(_ domain.IntegrationRef, o health.Observation) domain.IntegrationHealth {
	r.list = append(r.list, o)
	return domain.IntegrationHealth{}
}

type fixture struct {
	r    *runner
	bot  *fakeBot
	rep  *reports
	repo store.Chat
	now  *time.Time
}

func newRunner(t *testing.T, allowed ...int64) fixture {
	now := t0
	st := openRepo(t)
	bot, rep := &fakeBot{}, &reports{}
	c := &conv{inst: "phone", repo: st.Chat(), tools: &fakeTools{}, setup: abi.ChatSetup{AllowedUsers: allowed, PollSeconds: 40},
		now: func() time.Time { return now }}
	r := &runner{conv: c, bot: bot, repo: st.Chat(), rep: rep, ref: domain.IntegrationRef{Type: "chatbot", Key: "phone"},
		clk: clock{now: func() time.Time { return now }, sleep: func(context.Context, time.Duration) error { return nil },
			jitter: func(int64) int64 { return 0 }},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)), wake: wake.New(), pace: defaultPace}
	return fixture{r: r, bot: bot, rep: rep, repo: st.Chat(), now: &now}
}

func update(id, user int64, text string) abi.ChatUpdate {
	return abi.ChatUpdate{ID: id, Type: abi.UpdateMessage, ChatID: user, UserID: user, Text: text}
}

func TestPollHandlesEachUpdateOnceAndMovesTheCursor(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1)
	edited := update(11, 1, "/start")
	edited.Type = abi.UpdateEdited
	f.bot.answers = []pollAnswer{
		{updates: []abi.ChatUpdate{update(10, 1, "/start"), edited, update(10, 1, "/start")}},
		{updates: []abi.ChatUpdate{update(10, 1, "/start"), update(12, 1, "/help")}}, // a retried request repeats 10
	}
	for i := 0; i < 2; i++ {
		if wait, err := f.r.pollOnce(ctx); wait != 0 || err != nil {
			t.Fatal(wait, err)
		}
	}
	if f.bot.polls[0].Offset != 0 || f.bot.polls[0].WaitSeconds != maxPollSeconds || f.bot.polls[1].Offset != 12 {
		t.Fatalf("%+v", f.bot.polls)
	}
	if c, _ := f.repo.Cursor(ctx, "phone"); c != 13 {
		t.Fatal(c)
	}
	p, _ := f.repo.Pending(ctx, "phone")
	if len(p) != 2 || !strings.HasPrefix(texts(p[0].Message)[0], "Hello") || texts(p[1].Message)[0] != "lootarr" {
		t.Fatalf("each command once, the edit never: %d", len(p))
	}
}

func TestACommandInterruptedByARestartIsNotRunAgain(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1)
	_, _ = f.repo.BeginUpdate(ctx, "phone", 5, t0) // the previous run died here
	f.bot.answers = []pollAnswer{{updates: []abi.ChatUpdate{update(5, 1, "/status")}}}
	_, _ = f.r.pollOnce(ctx)
	p, _ := f.repo.Pending(ctx, "phone")
	if len(p) != 1 || !strings.Contains(texts(p[0].Message)[0], "interrupted") {
		t.Fatalf("%+v", p)
	}
	if len(f.r.conv.tools.(*fakeTools).calls) != 0 {
		t.Fatal("the interrupted command ran again")
	}
}

func TestFailuresBackOffGoOfflineAndRecover(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	down := plugin.Wrap(plugin.ClassUnreachable, "connection reset", nil)
	f.bot.answers = []pollAnswer{{err: down}, {err: down}, {err: down}, {}}
	var waits []time.Duration
	for i := 0; i < 3; i++ {
		w, _ := f.r.pollOnce(ctx)
		waits = append(waits, w)
	}
	if waits[0] != 500*time.Millisecond || waits[1] != time.Second || waits[2] != 2*time.Second {
		t.Fatal(waits)
	}
	if len(f.rep.list) != 1 || f.rep.list[0].Class != "unreachable" || !f.rep.list[0].NextRetry.Equal(t0.Add(2*time.Second)) {
		t.Fatalf("offline only after three failures: %+v", f.rep.list)
	}
	_, _ = f.r.pollOnce(ctx)
	if len(f.rep.list) != 2 || !f.rep.list[1].OK {
		t.Fatalf("recovery reported: %+v", f.rep.list)
	}
	_, _ = f.r.pollOnce(ctx)
	if len(f.rep.list) != 2 {
		t.Fatal("OK is reported once, after failures")
	}
}

func TestRateLimitWaitsWhatTheServerAsks(t *testing.T) {
	f := newRunner(t)
	limited := plugin.Errorf(plugin.ClassRateLimited, "too many requests")
	limited.RetryAfter = 7 * time.Second
	f.bot.answers = []pollAnswer{{err: limited}}
	if w, _ := f.r.pollOnce(context.Background()); w != 7*time.Second {
		t.Fatal(w)
	}
	if len(f.rep.list) != 1 || f.rep.list[0].Class != "rate_limited" {
		t.Fatalf("%+v", f.rep.list)
	}
}

func TestARejectedTokenParksThePoller(t *testing.T) {
	f := newRunner(t)
	f.bot.answers = []pollAnswer{{err: plugin.Errorf(plugin.ClassAuth, "401 Unauthorized")}, {}}
	done := make(chan struct{})
	go func() { f.r.poll(context.Background()); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second): // only a bound for a failing test
		t.Fatal("poller kept going after the token was rejected")
	}
	if len(f.bot.polls) != 1 || f.rep.list[0].Class != "auth" {
		t.Fatalf("%d polls %+v", len(f.bot.polls), f.rep.list)
	}
}

func TestAServerIgnoringTheWaitDoesNotMakeThePollerSpin(t *testing.T) {
	f := newRunner(t)
	var slept []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	f.r.clk.sleep = func(context.Context, time.Duration) error { return nil }
	f.r.clk.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		if len(slept) == 3 {
			cancel()
		}
		return nil
	}
	f.r.poll(ctx)
	if len(slept) != 3 || slept[0] != minPollCycle {
		t.Fatal(slept)
	}
}

func TestFlushSendsInOrderRetriesAndDropsExpired(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	q := func(chat int64, text string, ttl time.Duration) store.ChatOutbox {
		return store.ChatOutbox{Instance: "phone", ChatID: chat, Message: say(text), NextAt: t0, ExpiresAt: t0.Add(ttl), CreatedAt: t0}
	}
	_ = f.repo.Enqueue(ctx, q(1, "old", 0), q(1, "a", time.Hour), q(1, "b", time.Hour), q(2, "c", time.Hour))
	down := plugin.Wrap(plugin.ClassTimeout, "timeout", nil)
	f.bot.sendErr = []error{down}
	next := f.r.flush(ctx)
	if len(f.bot.sent) != 0 || !next.Equal(t0.Add(500*time.Millisecond)) {
		t.Fatalf("a failed send stops the round: %d %v", len(f.bot.sent), next)
	}
	*f.now = next
	if next := f.r.flush(ctx); !next.IsZero() || len(f.bot.sent) != 3 {
		t.Fatalf("%v %d", next, len(f.bot.sent))
	}
	order := []string{texts(f.bot.sent[0].Message)[0], texts(f.bot.sent[1].Message)[0], texts(f.bot.sent[2].Message)[0]}
	if strings.Join(order, ",") != "a,b,c" {
		t.Fatal(order)
	}
	if p, _ := f.repo.Pending(ctx, "phone"); len(p) != 0 {
		t.Fatal("left over")
	}
}

func TestFlushTurnsAGoneEditIntoASendAndDropsWhatTheServerRefuses(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	edit := store.ChatOutbox{Instance: "phone", ChatID: 1, EditID: 50, Message: say("e"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	bad := store.ChatOutbox{Instance: "phone", ChatID: 2, Message: say("x"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	_ = f.repo.Enqueue(ctx, edit, bad)
	f.bot.sendErr = []error{plugin.ErrNotFound, plugin.Errorf(plugin.ClassParse, "bad request")}
	next := f.r.flush(ctx)
	if !next.Equal(t0) {
		t.Fatal(next)
	}
	f.r.flush(ctx)
	if len(f.bot.sent) != 1 || f.bot.sent[0].EditMessageID != 0 || f.bot.sent[0].ChatID != 1 {
		t.Fatalf("%+v", f.bot.sent)
	}
	if p, _ := f.repo.Pending(ctx, "phone"); len(p) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestSendWakesOnNewEntries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := newRunner(t)
	go f.r.send(ctx)
	_ = f.repo.Enqueue(ctx, store.ChatOutbox{Instance: "phone", ChatID: 1, Message: say("hi"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0})
	f.r.wake.Poke()
	deadline := time.Now().Add(30 * time.Second) // only a bound for a failing test: a busy machine is slow
	for {
		f.bot.mu.Lock()
		n := len(f.bot.sent)
		f.bot.mu.Unlock()
		if n == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("not sent")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFlushStopsTakingEntriesOnShutdown(t *testing.T) {
	f := newRunner(t)
	_ = f.repo.Enqueue(context.Background(), store.ChatOutbox{Instance: "phone", ChatID: 1, Message: say("x"), NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.r.flush(ctx)
	if len(f.bot.sent) != 0 {
		t.Fatal("sent during shutdown")
	}
}

func TestGoingOfflineIsLoggedOnceAndRecoveryOnce(t *testing.T) {
	f := newRunner(t)
	var logs bytes.Buffer
	f.r.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	down := plugin.Wrap(plugin.ClassTimeout, "chat_poll waited 35s for the network without an answer", nil)
	for i := 0; i < 6; i++ {
		f.bot.answers = append(f.bot.answers, pollAnswer{err: down})
	}
	f.bot.answers = append(f.bot.answers, pollAnswer{})
	for i := 0; i < 7; i++ {
		_, _ = f.r.pollOnce(context.Background())
	}
	out := logs.String()
	if strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, "chat bot offline") {
		t.Fatalf("offline should be one warning:\n%s", out)
	}
	if strings.Count(out, "level=INFO") != 1 || !strings.Contains(out, "chat bot back online") {
		t.Fatalf("recovery should be one info line:\n%s", out)
	}
	if strings.Contains(out, token) {
		t.Fatal("token")
	}
}

const token = "never-in-logs"

func TestButtonPressesAreAcknowledged(t *testing.T) {
	f := newRunner(t, 1)
	f.bot.answers = []pollAnswer{{updates: []abi.ChatUpdate{{ID: 3, Type: abi.UpdateButton, ChatID: 1, UserID: 1, ButtonID: "cb7", Data: "t:gone"}}}}
	_, _ = f.r.pollOnce(context.Background())
	if len(f.bot.acks) != 1 || f.bot.acks[0].ButtonID != "cb7" || !strings.Contains(f.bot.acks[0].Text, "not available") {
		t.Fatalf("%+v", f.bot.acks)
	}
	f.r.acknowledge(context.Background(), nil)
	f.r.acknowledge(context.Background(), &abi.ChatAnswerRequest{})
	if len(f.bot.acks) != 1 {
		t.Fatal("empty acknowledgements sent")
	}
}
