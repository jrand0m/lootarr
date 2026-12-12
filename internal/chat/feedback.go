// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The user sees at once that an update was taken, and sees it being worked
// on: the receipt goes out before the work starts; work still running after
// a moment gets a placeholder (a command) or a busy keyboard (a press), and
// "working" is repeated while it lasts; the result replaces both, and work
// that runs out of time or fails ends in a failure line.

// pace times the feedback of one update.
type pace struct {
	slowAfter time.Duration // work running this long gets a placeholder or busy keyboard
	refresh   time.Duration // how often "working" is repeated
	budget    time.Duration // how long work may run
}

// defaultPace: platforms show "working" for about five seconds.
var defaultPace = pace{slowAfter: time.Second, refresh: 4 * time.Second, budget: time.Minute}

// ackBudget bounds one acknowledgement or feedback call: a lost one only
// leaves the user waiting a little longer, and the work waits for a receipt.
const ackBudget = 2 * time.Second

// attend runs the work of an accepted update with its feedback.
func (r *runner) attend(ctx context.Context, u abi.ChatUpdate, w work) (outcome, error) {
	a := &attention{r: r, u: u, stop: make(chan struct{}), ended: make(chan struct{})}
	r.signal(ctx, abi.ChatFeedbackRequest{State: abi.FeedbackReceived, ChatID: u.ChatID, ButtonID: u.ButtonID})
	wctx, cancel := context.WithTimeout(ctx, r.pace.budget)
	defer cancel()
	go a.watch(wctx)
	out, err := w(wctx)
	close(a.stop)
	<-a.ended
	switch {
	case err == nil:
		return a.done(ctx, out), nil
	case ctx.Err() != nil:
		return out, err // shutting down: the update is not finished, as before
	case errors.Is(wctx.Err(), context.DeadlineExceeded):
		return a.timedOut(ctx), nil
	}
	a.failed(ctx)
	return out, err
}

// signal sends one feedback; a module without feedback gets a press's
// receipt as an answer, and is not asked for feedback again.
func (r *runner) signal(ctx context.Context, req abi.ChatFeedbackRequest) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ackBudget)
	defer cancel()
	err := plugin.ErrUnsupported
	if !r.noFeedback.Load() {
		err = r.bot.Feedback(ctx, req)
	}
	if errors.Is(err, plugin.ErrUnsupported) {
		r.noFeedback.Store(true)
		err = r.answerInstead(ctx, req)
	}
	if err != nil {
		r.log.Debug("chat bot feedback", "instance", r.conv.inst, "state", req.State, "err", err)
	}
}

func (r *runner) answerInstead(ctx context.Context, req abi.ChatFeedbackRequest) error {
	if req.State != abi.FeedbackReceived || req.ButtonID == "" {
		return nil
	}
	return r.bot.Answer(ctx, abi.ChatAnswerRequest{ButtonID: req.ButtonID, Text: req.Text})
}

// attention is the feedback of one update while its work runs. The watcher
// owns placeholder and busy until ended is closed; only then are they read.
type attention struct {
	r           *runner
	u           abi.ChatUpdate
	stop, ended chan struct{}
	placeholder int64 // the placeholder message's id, 0 when none was sent
	busy        bool  // the pressed message shows the busy keyboard
}

// watch shows the working state once the work is slow, then repeats
// "working" until the work ends or runs out of time.
func (a *attention) watch(ctx context.Context) {
	defer close(a.ended)
	if !a.wait(ctx, a.r.pace.slowAfter) {
		return
	}
	a.slow(ctx)
	for a.wait(ctx, a.r.pace.refresh) {
		a.r.signal(ctx, a.working())
	}
}

// wait reports whether d passed with the work still running.
func (a *attention) wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-a.stop:
	case <-ctx.Done():
	}
	return false
}

// slow shows the working state: a press's busy keyboard, or a command's
// placeholder followed by "working" again (a sent message ends it).
func (a *attention) slow(ctx context.Context) {
	req := a.working()
	if a.u.Type == abi.UpdateButton && len(a.u.Buttons) > 0 {
		req.MessageID, req.Buttons = a.u.MessageID, busyKeyboard(a.r.conv.family)
		a.busy = true
	}
	if a.u.Type == abi.UpdateMessage {
		a.placeholder = a.send(ctx, abi.ChatSendRequest{ChatID: a.u.ChatID, Message: placeholder(a.r.conv.family)})
	}
	a.r.signal(ctx, req)
}

func (a *attention) working() abi.ChatFeedbackRequest {
	return abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: a.u.ChatID}
}

// send sends or edits one message at once; it returns its id, 0 when the
// platform did not take it.
func (a *attention) send(ctx context.Context, req abi.ChatSendRequest) int64 {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ackBudget)
	defer cancel()
	id, err := a.r.bot.Send(ctx, req)
	if err != nil {
		a.r.log.Debug("chat bot progress message", "instance", a.r.conv.inst, "err", err)
		return 0
	}
	return id
}

// done hands the result over: its first new message in the chat edits the
// placeholder, and a busy keyboard the result does not replace comes back.
func (a *attention) done(ctx context.Context, out outcome) outcome {
	replaced := false
	for i, rp := range out.replies {
		if rp.chat != a.u.ChatID {
			continue
		}
		if rp.editID == 0 && a.placeholder != 0 {
			out.replies[i].editID, a.placeholder = a.placeholder, 0
		}
		replaced = replaced || (rp.editID == a.u.MessageID && rp.editID != 0)
	}
	if !replaced {
		a.restore(ctx, abi.FeedbackDone)
	}
	return out
}

// timedOut is the answer to work stopped at its budget.
func (a *attention) timedOut(ctx context.Context) outcome {
	a.restore(ctx, abi.FeedbackFailed)
	return outcome{replies: []reply{{chat: a.u.ChatID, msg: timedOut(a.r.conv.family), editID: a.placeholder}}}
}

// failed shows the failure of work whose update stays unfinished: nothing
// it queued goes out, so the placeholder is edited and the keyboard restored
// here.
func (a *attention) failed(ctx context.Context) {
	a.restore(ctx, abi.FeedbackFailed)
	if a.placeholder != 0 {
		a.send(ctx, abi.ChatSendRequest{ChatID: a.u.ChatID, EditMessageID: a.placeholder, Message: unfinished(a.r.conv.family)})
	}
}

// restore puts the pressed message's own keyboard back when it is busy.
func (a *attention) restore(ctx context.Context, state string) {
	if !a.busy {
		return
	}
	a.r.signal(ctx, abi.ChatFeedbackRequest{State: state, ChatID: a.u.ChatID, MessageID: a.u.MessageID, Buttons: a.u.Buttons})
}
