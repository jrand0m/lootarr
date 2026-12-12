// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package chat runs lootarr's chat bots: for each configured chat-bot
// instance a poller fetches updates through the instance's plugin (one long
// poll at a time, with jittered backoff and an offline state in health), a
// conversation answers them (only allowed or paired users), and a sender
// delivers replies from a persistent outbox with retries and expiry. The
// cursor and every handled update id are stored, so a restart or a dropped
// connection neither loses nor repeats a command.
package chat

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/wake"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Instance is one running chat-bot plugin instance.
type Instance struct {
	Key string
	Bot plugin.Chatbot
}

// Deps wire the service.
type Deps struct {
	Repo   Repo
	Tools  Tools
	Health Reporter
	Images Images // pictures of messages; nil sends them as text
	Log    *slog.Logger
	// Now, Sleep and Jitter default to the real clock and randomness.
	Now    func() time.Time
	Sleep  func(ctx context.Context, d time.Duration) error
	Jitter func(n int64) int64
}

// Service owns the runners (one writer of each instance's chat state).
type Service struct {
	d       Deps
	mu      sync.Mutex
	ctx     context.Context
	want    []Instance
	running map[string]*live
	wg      sync.WaitGroup
}

type live struct {
	bot    plugin.Chatbot
	cancel context.CancelFunc
	runner atomic.Pointer[runner] // set once the setup was read
}

// New builds the service; nothing runs until Start.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Sleep == nil {
		d.Sleep = wake.Sleep
	}
	if d.Jitter == nil {
		d.Jitter = func(n int64) int64 { return rand.Int64N(max(n, 1)) }
	}
	if d.Log == nil {
		d.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Service{d: d, running: map[string]*live{}}
}

// Start runs the instances given so far and later ones until ctx ends.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	s.Sync(nil, false)
}

// Sync makes the runners match the running instances: a new or rebuilt
// instance (another plugin value) starts, a removed one stops. Unless
// replace is set, list is ignored and the last list is applied again.
func (s *Service) Sync(list []Instance, replace bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if replace {
		s.want = list
	}
	if s.ctx == nil {
		return
	}
	seen := map[string]bool{}
	for _, in := range s.want {
		seen[in.Key] = true
		if cur, ok := s.running[in.Key]; ok && cur.bot == in.Bot {
			continue
		}
		s.stopLocked(in.Key)
		s.startLocked(in)
	}
	for key := range s.running {
		if !seen[key] {
			s.stopLocked(key)
		}
	}
}

func (s *Service) stopLocked(key string) {
	if cur, ok := s.running[key]; ok {
		cur.cancel()
		delete(s.running, key)
	}
}

func (s *Service) startLocked(in Instance) {
	ctx, cancel := context.WithCancel(s.ctx)
	s.running[in.Key] = &live{bot: in.Bot, cancel: cancel}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.run(ctx, in)
	}()
}

// Wait waits for every runner to stop (after the Start context ended); a
// nil service has none.
func (s *Service) Wait() {
	if s != nil {
		s.wg.Wait()
	}
}

func (s *Service) ref(key string) domain.IntegrationRef {
	return domain.IntegrationRef{Type: string(plugin.KindChatbot), Key: domain.ObjectKey(key)}
}

// run reads the instance's setup (retrying while the plugin cannot answer),
// offers a pairing code when nobody may use the bot yet, then polls and
// sends until ctx ends.
func (s *Service) run(ctx context.Context, in Instance) {
	setup, err := s.setup(ctx, in)
	if err != nil {
		return
	}
	r := s.newRunner(in, setup)
	s.attach(in, r)
	s.offerPairing(ctx, in.Key, setup)
	done := make(chan struct{})
	go func() { defer close(done); r.send(ctx) }()
	r.wake.Poke()
	r.poll(ctx)
	<-ctx.Done() // a parked poller (rejected token) keeps the sender for queued replies until rebuilt
	<-done
}

// newRunner builds the runner of an instance with its setup.
func (s *Service) newRunner(in Instance, setup abi.ChatSetup) *runner {
	c := &conv{inst: in.Key, repo: s.d.Repo, tools: s.d.Tools, setup: setup, family: marks.FamilyOf(setup.Marks), now: s.d.Now,
		limit: newLimiter(setup.CommandsPerMinute)}
	return &runner{conv: c, bot: in.Bot, repo: s.d.Repo, rep: s.d.Health, ref: s.ref(in.Key),
		clk: clock{now: s.d.Now, sleep: s.d.Sleep, jitter: s.d.Jitter}, log: s.d.Log, wake: wake.New(), images: s.d.Images,
		pace: defaultPace}
}

// attach makes r the instance's runner for notifications, unless the
// instance was rebuilt meanwhile (another plugin value now runs it).
func (s *Service) attach(in Instance, r *runner) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.running[in.Key]; l != nil && l.bot == in.Bot {
		l.runner.Store(r)
	}
}

func (s *Service) setup(ctx context.Context, in Instance) (abi.ChatSetup, error) {
	for failures := 1; ; failures++ {
		setup, err := in.Bot.Setup(ctx)
		if err == nil {
			return setup, nil
		}
		if ctx.Err() != nil {
			return setup, ctx.Err()
		}
		wait := Delay(failures, 0, s.d.Jitter)
		next := s.d.Now().Add(wait)
		s.d.Health.Report(s.ref(in.Key), health.Observation{Class: health.ClassConfig, Message: "the chat bot plugin cannot read its settings: " + err.Error(), NextRetry: &next})
		if s.d.Sleep(ctx, wait) != nil {
			return setup, ctx.Err()
		}
	}
}

// offerPairing creates a code and logs it when the instance has neither
// configured nor paired users and no valid code, so a fresh bot can be
// paired from the log as well as from its settings page.
func (s *Service) offerPairing(ctx context.Context, key string, setup abi.ChatSetup) {
	if len(setup.AllowedUsers) > 0 {
		return
	}
	users, err := s.d.Repo.Users(ctx, key)
	if err != nil || len(users) > 0 {
		return
	}
	// A code that is still valid survives the restart. Only its hash is
	// stored, so it cannot be shown again; the log says until when it works.
	if p, ok, err := s.d.Repo.Pairing(ctx, key); err == nil && ok && s.d.Now().Before(p.ExpiresAt) {
		s.d.Log.Warn("chat bot has no users yet: a pairing code is active until "+p.ExpiresAt.Local().Format("15:04")+
			" (press Pair a phone on its settings page for a new one)", "instance", key)
		return
	}
	code, expires, err := s.Pair(ctx, key)
	if err != nil {
		s.d.Log.Warn("chat bot pairing code", "instance", key, "err", err)
		return
	}
	s.d.Log.Warn("chat bot has no users yet: send this to the bot to pair your account (or press Pair a phone on its settings page)",
		"instance", key, "message", "/pair "+code, "expires", expires.Format(time.RFC3339))
}

// OnEvent queues an event's notification on every running instance that
// sends its group.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	s.mu.Lock()
	var runners []*runner
	for _, l := range s.running {
		if r := l.runner.Load(); r != nil {
			runners = append(runners, r)
		}
	}
	s.mu.Unlock()
	for _, r := range runners {
		if err := r.notify(ctx, ev); err != nil {
			s.d.Log.Warn("chat bot notification", "instance", r.conv.inst, "event", ev.Type, "err", err)
		}
	}
}

// ErrNotRunning is a pairing request for an instance that is not running.
var ErrNotRunning = errors.New("this chat bot is not running; save and enable the instance first")

// Pair creates a one-time pairing code for a running instance, replacing
// any earlier code; only its hash is stored.
func (s *Service) Pair(ctx context.Context, key string) (string, time.Time, error) {
	s.mu.Lock()
	_, ok := s.running[key]
	s.mu.Unlock()
	if !ok {
		return "", time.Time{}, ErrNotRunning
	}
	code, err := newCode(randReader)
	if err != nil {
		return "", time.Time{}, err
	}
	expires := s.d.Now().Add(pairingTTL)
	return code, expires, s.d.Repo.SetPairing(ctx, key, codeHash(code), expires)
}

// Forget unpairs every paired user of an instance (users listed in the
// configuration stay allowed) and withdraws its pairing code.
func (s *Service) Forget(ctx context.Context, key string) error {
	return errors.Join(s.d.Repo.ClearUsers(ctx, key), s.d.Repo.DeletePairing(ctx, key))
}
