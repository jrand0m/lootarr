// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wake"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Reporter records integration health (health.Registry).
type Reporter interface {
	Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth
}

// Poll and housekeeping timings.
const (
	maxPollSeconds = 25 // the shared client gives one request 30 s
	minPollCycle   = time.Second
	pruneEvery     = time.Hour
	keepHistory    = 48 * time.Hour
	pollBatch      = 50
	sendBudget     = 15 * time.Second
)

// clock is what a runner needs of time; tests drive it.
type clock struct {
	now    func() time.Time
	sleep  func(ctx context.Context, d time.Duration) error
	jitter func(n int64) int64
}

// runner keeps one instance talking: a poller that fetches and handles
// updates, and a sender that delivers the outbox. Both block (long poll,
// sleep until the next due entry or a wake); neither spins.
type runner struct {
	conv   *conv
	bot    plugin.Chatbot
	repo   Repo
	rep    Reporter
	ref    domain.IntegrationRef
	clk    clock
	log    *slog.Logger
	wake   wake.Signal
	pruned time.Time
	images Images // nil: messages go out without pictures
	pace   pace

	noFeedback atomic.Bool // the module answered feedback as unsupported

	failures int // poller's consecutive failures (poller goroutine only)
}

// errRejected stops a loop: the platform refused the credentials.
var errRejected = errors.New("the chat platform rejected the bot's token")

// poll runs until ctx ends or the token is rejected.
func (r *runner) poll(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := r.pollOnce(ctx)
		if errors.Is(err, errRejected) {
			return // parked until the instance is rebuilt with other settings
		}
		if wait > 0 {
			_ = r.clk.sleep(ctx, wait)
		}
	}
}

// pollOnce makes one long poll and handles what came back; it returns how
// long to wait before the next poll. After new updates the next poll follows
// at once; an empty answer that came back early waits out the rest of the
// minimum cycle, so a server ignoring the wait cannot make the poller spin.
func (r *runner) pollOnce(ctx context.Context) (time.Duration, error) {
	start := r.clk.now()
	cursor, err := r.repo.Cursor(ctx, r.conv.inst)
	if err != nil {
		return r.failed(ctx, plugin.Wrap(plugin.ClassServerError, "read the cursor", err))
	}
	wait := min(max(r.conv.setup.PollSeconds, 0), maxPollSeconds)
	updates, err := r.bot.Poll(ctx, abi.ChatPollRequest{Offset: cursor, WaitSeconds: wait, Limit: pollBatch})
	if err != nil {
		return r.failed(ctx, err)
	}
	if r.failures > 0 {
		if r.failures >= offlineAfter {
			r.log.Info("chat bot back online", "instance", r.conv.inst, "failures", r.failures)
		}
		r.failures = 0
		r.rep.Report(r.ref, health.Observation{OK: true})
	}
	fresh := 0
	for _, u := range updates {
		if u.ID < cursor {
			continue // already confirmed: a duplicate from a retried request
		}
		fresh++
		if err := r.handle(ctx, u); err != nil {
			return r.failed(ctx, plugin.Wrap(plugin.ClassServerError, "handle an update", err))
		}
	}
	r.prune(ctx)
	if fresh > 0 {
		return 0, nil
	}
	return max(minPollCycle-r.clk.now().Sub(start), 0), nil
}

// failed counts a failure, reports it and returns the backoff.
func (r *runner) failed(ctx context.Context, err error) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	class := plugin.ClassOf(err)
	if class == plugin.ClassAuth {
		r.rep.Report(r.ref, health.Observation{Class: health.ClassAuth, Message: "the chat platform rejected the bot token; check it in the instance settings"})
		r.log.Warn("chat bot stopped: token rejected", "instance", r.conv.inst)
		return 0, errRejected
	}
	r.failures++
	wait := Delay(r.failures, plugin.RetryAfterOf(err), r.clk.jitter)
	next := r.clk.now().Add(wait)
	if class == "" {
		class = plugin.ClassUnreachable
	}
	if r.failures >= offlineAfter || class == plugin.ClassRateLimited || class == plugin.ClassConfig {
		r.rep.Report(r.ref, health.Observation{Class: string(class), Message: "offline: " + err.Error(), NextRetry: &next})
	}
	if r.failures == offlineAfter {
		r.log.Warn("chat bot offline: cannot reach the chat platform; retrying with growing pauses up to a minute",
			"instance", r.conv.inst, "err", err)
	}
	r.log.Debug("chat bot poll failed", "instance", r.conv.inst, "failures", r.failures, "retry_in", wait, "err", err)
	return wait, err
}

// handle runs one update at most once: it is recorded before it runs, and
// its replies are queued with the cursor move in one transaction.
func (r *runner) handle(ctx context.Context, u abi.ChatUpdate) error {
	now := r.clk.now()
	prev, err := r.repo.BeginUpdate(ctx, r.conv.inst, u.ID, now)
	if err != nil {
		return err
	}
	var out outcome
	switch prev {
	case store.UpdateDone:
	case store.UpdateStarted:
		if u.Type == abi.UpdateMessage {
			out = answer(u.ChatID, say("That command was interrupted by a restart and was not run again. Check /status before trying again."))
		}
	default:
		out, err = r.run(ctx, u)
		if err != nil {
			return err
		}
	}
	r.acknowledge(ctx, out.ack)
	// what ran is recorded even when shutdown starts meanwhile, so it never runs twice
	if err := r.repo.FinishUpdate(context.WithoutCancel(ctx), r.conv.inst, u.ID, now, r.conv.outbox(out.replies)); err != nil {
		return err
	}
	if len(out.replies) > 0 {
		r.wake.Poke()
	}
	return nil
}

// run answers an update: refusals at once, accepted work with its feedback.
func (r *runner) run(ctx context.Context, u abi.ChatUpdate) (outcome, error) {
	out, w, err := r.conv.accept(ctx, u)
	if w == nil || err != nil {
		return out, err
	}
	return r.attend(ctx, u, w)
}

// acknowledge answers a refused button press with its notice.
func (r *runner) acknowledge(ctx context.Context, ack *abi.ChatAnswerRequest) {
	if ack == nil || ack.ButtonID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ackBudget)
	defer cancel()
	if err := r.bot.Answer(ctx, *ack); err != nil {
		r.log.Debug("chat bot button acknowledgement", "instance", r.conv.inst, "err", err)
	}
}

func (r *runner) prune(ctx context.Context) {
	now := r.clk.now()
	if now.Sub(r.pruned) < pruneEvery {
		return
	}
	r.pruned = now
	if err := r.repo.Prune(ctx, now.Add(-keepHistory)); err != nil {
		r.log.Warn("chat bot housekeeping", "instance", r.conv.inst, "err", err)
	}
}

// send delivers the outbox until ctx ends: it sleeps until the next entry is
// due or something new is queued.
func (r *runner) send(ctx context.Context) {
	for ctx.Err() == nil {
		next := r.flush(ctx)
		var timer <-chan time.Time
		var t *time.Timer
		if !next.IsZero() {
			t = time.NewTimer(max(next.Sub(r.clk.now()), 0))
			timer = t.C
		}
		select {
		case <-ctx.Done():
		case <-r.wake:
		case <-timer:
		}
		if t != nil {
			t.Stop()
		}
	}
}

// flush sends what is due, in queue order per chat, and returns when the
// next entry is due (zero when nothing waits).
func (r *runner) flush(ctx context.Context) time.Time {
	pending, err := r.repo.Pending(ctx, r.conv.inst)
	if err != nil {
		r.log.Warn("chat bot outbox", "instance", r.conv.inst, "err", err)
		return r.clk.now().Add(maxDelay)
	}
	var next time.Time
	blocked := map[int64]bool{} // chats with an earlier entry still waiting
	for _, e := range pending {
		if ctx.Err() != nil {
			return next // shutting down: what is left waits for the next start
		}
		now := r.clk.now()
		switch {
		case !now.Before(e.ExpiresAt):
			r.note(r.repo.Drop(ctx, e.ID, "expired before it could be sent"))
			continue
		case blocked[e.ChatID] || e.NextAt.After(now):
			blocked[e.ChatID] = true
			next = earliest(next, e.NextAt)
			continue
		}
		at, stop := r.deliver(ctx, e)
		if !at.IsZero() {
			blocked[e.ChatID] = true
			next = earliest(next, at)
		}
		if stop {
			return next
		}
	}
	return next
}

// deliver sends one entry; it returns when to retry it (zero when it is
// done) and whether the connection is down for every entry.
func (r *runner) deliver(ctx context.Context, e store.ChatOutbox) (time.Time, bool) {
	// A send that started finishes (within sendBudget) even when shutdown
	// starts meanwhile: cut off after the platform took it, it would be
	// sent again after the restart. Its outcome is recorded the same way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendBudget)
	defer cancel()
	id, err := r.bot.Send(ctx, abi.ChatSendRequest{ChatID: e.ChatID, EditMessageID: e.EditID, Message: r.picture(ctx, e)})
	switch {
	case err == nil:
		r.note(r.repo.Sent(ctx, e.ID, id))
		return time.Time{}, false
	case errors.Is(err, plugin.ErrNotFound) && e.EditID != 0:
		r.note(r.repo.Resend(ctx, e.ID)) // the message to edit is gone: send a new one
		return r.clk.now(), false
	case plugin.ClassOf(err) == plugin.ClassParse || plugin.ClassOf(err) == plugin.ClassConfig || errors.Is(err, plugin.ErrNotFound):
		r.note(r.repo.Drop(ctx, e.ID, err.Error())) // the platform will never take it
		return time.Time{}, false
	}
	attempts := e.Attempts + 1
	at := r.clk.now().Add(Delay(attempts, plugin.RetryAfterOf(err), r.clk.jitter))
	r.note(r.repo.Retry(ctx, e.ID, attempts, at, err.Error()))
	return at, true
}

// Images reads a message's picture by its address (lootarr's image cache).
type Images interface {
	Photo(ctx context.Context, source string) ([]byte, error)
}

// picture readies an entry's picture for the platform: an edit that keeps
// the picture on screen uploads nothing; otherwise the image is read now,
// and a message whose picture cannot be read goes out as text.
func (r *runner) picture(ctx context.Context, e store.ChatOutbox) abi.ChatMessage {
	m := e.Message
	p := m.Photo
	switch {
	case p == nil:
		return m
	case p.Keep && e.EditID != 0:
		m.Photo = &abi.ChatPhoto{Keep: true}
		return m
	}
	m.Photo = nil
	if r.images == nil || p.Source == "" {
		return m
	}
	data, err := r.images.Photo(ctx, p.Source)
	if err != nil || len(data) == 0 {
		r.log.Debug("chat bot picture left out", "instance", r.conv.inst, "err", err)
		return m
	}
	m.Photo = &abi.ChatPhoto{Data: data}
	return m
}

func (r *runner) note(err error) {
	if err != nil {
		r.log.Warn("chat bot outbox", "instance", r.conv.inst, "err", err)
	}
}

func earliest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}
