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
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/wake"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// syncBuf is a goroutine-safe log sink.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// lockedReports is reports safe for the runner goroutines.
type lockedReports struct {
	mu   sync.Mutex
	list []health.Observation
}

func (r *lockedReports) Report(_ domain.IntegrationRef, o health.Observation) domain.IntegrationHealth {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, o)
	return domain.IntegrationHealth{}
}

// setupBot fails its first setups, then answers.
type setupBot struct {
	fakeBot
	failSetup int
	allowed   []int64
}

func (b *setupBot) Setup(context.Context) (abi.ChatSetup, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failSetup > 0 {
		b.failSetup--
		return abi.ChatSetup{}, errors.New("broken settings")
	}
	return abi.ChatSetup{PollSeconds: 1, AllowedUsers: b.allowed}, nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second) // only a bound for a failing test: a busy machine is slow
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestServiceRunsInstancesOffersPairingAndStops(t *testing.T) {
	st := openRepo(t)
	logs, rep := &syncBuf{}, &lockedReports{}
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: rep, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Sleep: func(ctx context.Context, d time.Duration) error { return wake.Sleep(ctx, time.Millisecond) }})
	ctx, cancel := context.WithCancel(context.Background())
	bot := &setupBot{failSetup: 1}
	s.Sync([]Instance{{Key: "phone", Bot: bot}}, true)
	if _, _, err := s.Pair(ctx, "phone"); !errors.Is(err, ErrNotRunning) {
		t.Fatal("pairing before start", err)
	}
	s.Start(ctx)
	eventually(t, "pairing code not logged", func() bool { return strings.Contains(logs.String(), "/pair ") })
	rep.mu.Lock()
	if len(rep.list) == 0 || rep.list[0].Class != "config" {
		t.Fatalf("setup failure not reported: %+v", rep.list)
	}
	rep.mu.Unlock()
	if p, ok, _ := st.Chat().Pairing(ctx, "phone"); !ok || !p.ExpiresAt.After(time.Now()) {
		t.Fatal("logged code is not stored")
	}
	code, exp, err := s.Pair(ctx, "phone")
	if err != nil || len(code) != 9 || exp.Sub(time.Now()) > pairingTTL {
		t.Fatal(code, exp, err)
	}
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); !sameHash(p.Hash, codeHash(code)) {
		t.Fatal("new code does not replace the old one")
	}
	eventually(t, "not polling", func() bool { bot.mu.Lock(); defer bot.mu.Unlock(); return len(bot.polls) > 0 })

	rebuilt := &setupBot{allowed: []int64{1}}
	s.Sync([]Instance{{Key: "phone", Bot: rebuilt}}, true)
	eventually(t, "rebuilt instance not polling", func() bool { rebuilt.mu.Lock(); defer rebuilt.mu.Unlock(); return len(rebuilt.polls) > 0 })
	s.Sync(nil, true)
	if _, _, err := s.Pair(ctx, "phone"); !errors.Is(err, ErrNotRunning) {
		t.Fatal("removed instance still pairs")
	}
	_ = st.Chat().AddUser(ctx, "phone", 3, time.Now())
	if err := s.Forget(ctx, "phone"); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.Chat().Users(ctx, "phone"); len(u) != 0 {
		t.Fatal(u)
	}
	cancel()
	s.Wait()
}

func TestNoCodeIsOfferedWhenSomeoneMayAlreadyUseTheBot(t *testing.T) {
	st := openRepo(t)
	logs := &syncBuf{}
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil))})
	ctx := context.Background()
	s.offerPairing(ctx, "a", abi.ChatSetup{AllowedUsers: []int64{1}})
	_ = st.Chat().AddUser(ctx, "b", 2, time.Now())
	s.offerPairing(ctx, "b", abi.ChatSetup{})
	s.offerPairing(ctx, "c", abi.ChatSetup{}) // not running: Pair refuses, a warning is logged
	if strings.Contains(logs.String(), "/pair ") || !strings.Contains(logs.String(), "not running") {
		t.Fatal(logs.String())
	}
}

func TestARestartKeepsAnUnexpiredPairingCode(t *testing.T) {
	st := openRepo(t)
	logs := &syncBuf{}
	now := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Now: func() time.Time { return now }})
	ctx := context.Background()
	s.running["phone"] = &live{cancel: func() {}} // as if started
	_ = st.Chat().SetPairing(ctx, "phone", codeHash("ABCD-EFGH"), now.Add(7*time.Minute))

	s.offerPairing(ctx, "phone", abi.ChatSetup{})
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); !sameHash(p.Hash, codeHash("ABCD-EFGH")) {
		t.Fatal("a restart replaced a live code")
	}
	if out := logs.String(); strings.Contains(out, "/pair ") || !strings.Contains(out, "a pairing code is active until 14:07") {
		t.Fatalf("%s", out)
	}

	now = now.Add(8 * time.Minute) // expired: a fresh one is made and logged
	s.offerPairing(ctx, "phone", abi.ChatSetup{})
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); sameHash(p.Hash, codeHash("ABCD-EFGH")) || !strings.Contains(logs.String(), "/pair ") {
		t.Fatal("no new code after expiry")
	}
}

func TestNewFillsTheClockAndRandomness(t *testing.T) {
	s := New(Deps{})
	if err := s.d.Sleep(context.Background(), 0); err != nil || s.d.Jitter(0) != 0 || s.d.Now().IsZero() || s.d.Log == nil {
		t.Fatal("defaults")
	}
	mine := func(context.Context, time.Duration) error { return errors.New("mine") }
	if err := New(Deps{Sleep: mine}).d.Sleep(context.Background(), 0); err == nil {
		t.Fatal("a given sleep was replaced")
	}
}

func TestRunnersAreAttachedOnlyToTheirInstance(t *testing.T) {
	s := New(Deps{Repo: openRepo(t).Chat(), Tools: &fakeTools{}, Health: &lockedReports{}})
	a, b := &setupBot{}, &setupBot{}
	s.running["phone"] = &live{bot: b, cancel: func() {}}
	stale := s.newRunner(Instance{Key: "phone", Bot: a}, abi.ChatSetup{})
	s.attach(Instance{Key: "phone", Bot: a}, stale)
	if s.running["phone"].runner.Load() != nil {
		t.Fatal("a rebuilt instance got the old runner")
	}
	s.attach(Instance{Key: "gone", Bot: a}, stale) // no such instance: nothing happens
	current := s.newRunner(Instance{Key: "phone", Bot: b}, abi.ChatSetup{CommandsPerMinute: 3})
	s.attach(Instance{Key: "phone", Bot: b}, current)
	if s.running["phone"].runner.Load() != current || current.conv.limit.perMinute != 3 {
		t.Fatal("not attached")
	}
	current.wake.Poke() // a wake-up while nobody listens is kept
	select {
	case <-current.wake:
	default:
		t.Fatal("wake-up lost")
	}
}

func TestSetupRetriesWithBackoffUntilItAnswers(t *testing.T) {
	var slept []time.Duration
	s := New(Deps{Repo: openRepo(t).Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Jitter: func(int64) int64 { return 0 },
		Sleep: func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }})
	setup, err := s.setup(context.Background(), Instance{Key: "phone", Bot: &setupBot{failSetup: 2}})
	if err != nil || setup.PollSeconds != 1 || len(slept) != 2 || slept[0] != 500*time.Millisecond || slept[1] != time.Second {
		t.Fatalf("%+v %v %v", setup, err, slept)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.d.Sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
	if _, err := s.setup(ctx, Instance{Key: "phone", Bot: &setupBot{failSetup: 5}}); err == nil {
		t.Fatal("a cancelled wait goes on")
	}
}

func TestPairingIsOfferedOnlyWhenNobodyMayUseTheBot(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		allowed []int64
		paired  bool
		offered bool
	}{
		"one configured user": {allowed: []int64{1}},
		"one paired user":     {paired: true},
		"nobody":              {offered: true},
	} {
		st := openRepo(t)
		logs := &syncBuf{}
		s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil))})
		s.running["phone"] = &live{cancel: func() {}}
		if tc.paired {
			_ = st.Chat().AddUser(ctx, "phone", 2, time.Now())
		}
		s.offerPairing(ctx, "phone", abi.ChatSetup{AllowedUsers: tc.allowed})
		if got := strings.Contains(logs.String(), "/pair "); got != tc.offered {
			t.Errorf("%s: offered %v\n%s", name, got, logs)
		}
	}
}

func TestNotificationFailuresAreLogged(t *testing.T) {
	st := openRepo(t)
	logs := &syncBuf{}
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil))})
	f := newRunner(t, 7)
	f.r.conv.setup.Notify = []string{abi.NotifyGrab}
	l := &live{cancel: func() {}}
	l.runner.Store(f.r)
	s.running["phone"] = l
	s.OnEvent(context.Background(), domain.Event{Type: domain.EvGrabSent})
	if strings.Contains(logs.String(), "notification") {
		t.Fatal("a queued notification logged")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.OnEvent(ctx, domain.Event{Type: domain.EvGrabSent})
	if !strings.Contains(logs.String(), "chat bot notification") {
		t.Fatalf("not logged: %s", logs)
	}
}

// slowBot's polls end only with their context and count when they did.
type slowBot struct {
	setupBot
	polling, ended chan struct{}
}

func (b *slowBot) Poll(ctx context.Context, _ abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	close(b.polling)
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	close(b.ended)
	return nil, ctx.Err()
}

func TestWaitWaitsForTheRunners(t *testing.T) {
	(*Service)(nil).Wait() // nothing to wait for
	s := New(Deps{Repo: openRepo(t).Chat(), Tools: &fakeTools{}, Health: &lockedReports{}})
	bot := &slowBot{setupBot: setupBot{allowed: []int64{1}}, polling: make(chan struct{}), ended: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	s.Sync([]Instance{{Key: "phone", Bot: bot}}, true)
	s.Start(ctx)
	select { // the runner is inside the plugin's poll; a loaded machine may take a while to get there
	case <-bot.polling:
	case <-time.After(30 * time.Second):
		t.Fatal("the runner never polled")
	}
	cancel()
	s.Wait()
	select {
	case <-bot.ended:
	default:
		t.Fatal("Wait returned before the runner stopped")
	}
}

func TestTheRunnersConversationUsesTheMarksOfItsSetup(t *testing.T) {
	s := New(Deps{Repo: openRepo(t).Chat(), Tools: &fakeTools{}, Health: &lockedReports{}})
	for setting, want := range map[string]marks.Family{"": marks.Emoji, abi.MarksEmoji: marks.Emoji, abi.MarksText: marks.Text, "bogus": marks.Emoji} {
		if got := s.newRunner(Instance{Key: "phone", Bot: &setupBot{}}, abi.ChatSetup{Marks: setting}).conv.family; got != want {
			t.Errorf("%q → %s", setting, got)
		}
	}
}
