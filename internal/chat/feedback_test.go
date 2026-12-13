// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// quick are timings short enough for tests: a slow work is one that
// outlasts a few milliseconds.
var quick = pace{slowAfter: 5 * time.Millisecond, refresh: 10 * time.Millisecond, budget: 5 * time.Second}

func quickRunner(t *testing.T) fixture {
	f := newRunner(t, 1)
	f.r.pace = quick
	return f
}

func pressOn(id int64, buttons [][]abi.ChatButton) abi.ChatUpdate {
	return abi.ChatUpdate{ID: id, Type: abi.UpdateButton, ChatID: 1, UserID: 1, MessageID: 77, ButtonID: "cb", Data: "x", Buttons: buttons}
}

var keyboard = [][]abi.ChatButton{{{Label: "Open", Data: "t:abc"}, {Label: "IMDb", URL: "https://www.imdb.com/"}}}

func (b *fakeBot) seen() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.events)
}

func (b *fakeBot) feedbacks() []abi.ChatFeedbackRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.feedback)
}

func (b *fakeBot) sends() []abi.ChatSendRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.sent)
}

// working counts the working feedbacks so far.
func (b *fakeBot) working() int {
	n := 0
	for _, r := range b.feedbacks() {
		if r.State == abi.FeedbackWorking {
			n++
		}
	}
	return n
}

// noted is a work that records itself and answers out.
func noted(b *fakeBot, out outcome) work {
	return func(context.Context) (outcome, error) {
		b.note("work")
		return out, nil
	}
}

// until is a work that waits for ok, then answers out.
func until(t *testing.T, ok func() bool, out outcome, err error) work {
	return func(context.Context) (outcome, error) {
		eventually(t, "the work waited in vain", ok)
		return out, err
	}
}

func TestTheReceiptOfACommandGoesOutBeforeItsWork(t *testing.T) {
	f := quickRunner(t)
	f.r.pace.slowAfter = time.Hour
	if _, err := f.r.attend(t.Context(), update(1, 1, "/search dune"), noted(f.bot, answer(1, say("done")))); err != nil {
		t.Fatal(err)
	}
	if got := f.bot.seen(); len(got) != 2 || got[0] != "feedback:received" || got[1] != "work" {
		t.Fatalf("%v", got)
	}
	if r := f.bot.feedbacks()[0]; r.ChatID != 1 || r.ButtonID != "" || r.MessageID != 0 {
		t.Fatalf("a command's receipt names its chat only: %+v", r)
	}
}

func TestTheReceiptOfAPressGoesOutBeforeItsWork(t *testing.T) {
	f := quickRunner(t)
	if _, err := f.r.attend(t.Context(), pressOn(1, keyboard), noted(f.bot, outcome{})); err != nil {
		t.Fatal(err)
	}
	got := f.bot.seen()
	if len(got) < 2 || got[0] != "feedback:received" || got[1] != "work" {
		t.Fatalf("%v", got)
	}
	if r := f.bot.feedbacks()[0]; r.ButtonID != "cb" || r.ChatID != 1 || r.Text != "" {
		t.Fatalf("%+v", r)
	}
}

// toolNotes notes every tool call as work in the bot's order.
type toolNotes struct {
	Tools
	bot *fakeBot
}

func (n toolNotes) Call(ctx context.Context, client, tool string, args, out any) error {
	n.bot.note("tool")
	return n.Tools.Call(ctx, client, tool, args, out)
}

func TestAPolledCommandIsReceivedBeforeAnyToolRuns(t *testing.T) {
	f := quickRunner(t)
	f.r.conv.tools = toolNotes{Tools: &fakeTools{}, bot: f.bot}
	f.bot.answers = []pollAnswer{{updates: []abi.ChatUpdate{update(10, 1, "/status")}}}
	if _, err := f.r.pollOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := f.bot.seen()
	if len(got) < 2 || got[0] != "feedback:received" || got[1] != "tool" {
		t.Fatalf("%v", got)
	}
}

func TestAModuleWithoutFeedbackIsAnsweredFirstAndAskedOnce(t *testing.T) {
	f := quickRunner(t)
	f.r.pace.slowAfter = time.Hour
	f.bot.feedbackErr = fmt.Errorf("chat_feedback: %w", plugin.ErrUnsupported)
	for i := range 2 {
		if _, err := f.r.attend(t.Context(), pressOn(int64(i), keyboard), noted(f.bot, outcome{})); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(f.bot.seen(), ","); got != "feedback:received,answer,work,answer,work" {
		t.Fatal(got)
	}
	if _, err := f.r.attend(t.Context(), update(3, 1, "/help"), noted(f.bot, outcome{})); err != nil {
		t.Fatal(err)
	}
	if got := f.bot.seen(); got[len(got)-1] != "work" || len(got) != 6 {
		t.Fatalf("a command has no fallback receipt: %v", got)
	}
}

func TestRefusedPressesKeepTheirNoticeAndRunNothing(t *testing.T) {
	f := quickRunner(t)
	f.bot.answers = []pollAnswer{{updates: []abi.ChatUpdate{
		{ID: 1, Type: abi.UpdateButton, ChatID: 1, UserID: 1, MessageID: 7, ButtonID: "a", Data: "nope"},
		{ID: 2, Type: abi.UpdateButton, ChatID: 1, UserID: 1, MessageID: 7, ButtonID: "b", Data: busyData},
	}}}
	if _, err := f.r.pollOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.bot.seen(), ","); got != "answer,answer" {
		t.Fatal(got)
	}
	if f.bot.acks[0].Text != "This button is not from lootarr." || f.bot.acks[1].Text != "" || f.bot.acks[1].ButtonID != "b" {
		t.Fatalf("%+v", f.bot.acks)
	}
}

func TestASlowCommandGetsAPlaceholderThatItsResultEdits(t *testing.T) {
	f := quickRunner(t)
	sentOne := func() bool { return len(f.bot.sends()) == 1 }
	out, err := f.r.attend(t.Context(), update(1, 1, "/search dune"),
		until(t, sentOne, outcome{replies: []reply{{chat: 1, msg: say("first")}, {chat: 1, msg: say("second")}}}, nil))
	if err != nil {
		t.Fatal(err)
	}
	p := f.bot.sends()[0]
	if p.EditMessageID != 0 || texts(p.Message)[0] != "⏳" {
		t.Fatalf("placeholder: %+v", p)
	}
	if out.replies[0].editID != 101 || out.replies[1].editID != 0 {
		t.Fatalf("the first new message edits the placeholder: %+v", out.replies)
	}
	if got := f.bot.seen(); got[0] != "feedback:received" || got[1] != "send" || got[2] != "feedback:working" {
		t.Fatalf("typing again after the placeholder: %v", got)
	}
}

func TestAPlaceholderUsesTheInstancesMarks(t *testing.T) {
	f := quickRunner(t)
	f.r.conv.family = marks.Text
	_, _ = f.r.attend(t.Context(), update(1, 1, "/status"), until(t, func() bool { return len(f.bot.sends()) == 1 }, outcome{}, nil))
	if got := texts(f.bot.sends()[0].Message)[0]; got != marks.Of(marks.Text, marks.OutcomeWaiting) {
		t.Fatal(got)
	}
}

func TestAFastCommandGetsNoPlaceholder(t *testing.T) {
	f := quickRunner(t)
	f.r.pace.slowAfter = time.Hour
	out, _ := f.r.attend(t.Context(), update(1, 1, "/help"), noted(f.bot, answer(1, say("help"))))
	if len(f.bot.sends()) != 0 || out.replies[0].editID != 0 {
		t.Fatalf("%v %+v", f.bot.seen(), out.replies)
	}
}

func TestAResultIsNewWhenThePlaceholderCouldNotBeSent(t *testing.T) {
	f := quickRunner(t)
	f.bot.sendErr = []error{errors.New("down")}
	failed := func() bool { return slices.Contains(f.bot.seen(), "send failed") }
	out, _ := f.r.attend(t.Context(), update(1, 1, "/status"), until(t, failed, answer(1, say("result")), nil))
	if out.replies[0].editID != 0 {
		t.Fatalf("%+v", out.replies)
	}
}

func TestASlowPressTurnsItsKeyboardBusyUntilTheResultReplacesIt(t *testing.T) {
	f := quickRunner(t)
	busy := func() bool { return f.bot.working() > 0 }
	result := outcome{replies: []reply{{chat: 1, msg: say("page"), editID: 77}}}
	out, err := f.r.attend(t.Context(), pressOn(1, keyboard), until(t, busy, result, nil))
	if err != nil || len(out.replies) != 1 || out.replies[0].editID != 77 {
		t.Fatalf("%+v %v", out, err)
	}
	fb := f.bot.feedbacks()
	w := fb[1]
	if w.State != abi.FeedbackWorking || w.MessageID != 77 || len(w.Buttons) != 1 || len(w.Buttons[0]) != 1 ||
		w.Buttons[0][0].Data != busyData || w.Buttons[0][0].Label != "⏳" {
		t.Fatalf("busy keyboard: %+v", w)
	}
	if last := fb[len(fb)-1]; last.State != abi.FeedbackWorking {
		t.Fatalf("the result replaces the keyboard; nothing restores it: %+v", last)
	}
	if len(f.bot.sends()) != 0 {
		t.Fatal("a press gets no placeholder")
	}
}

func TestAPressWhoseWorkLeavesTheMessageGetsItsKeyboardBack(t *testing.T) {
	f := quickRunner(t)
	busy := func() bool { return f.bot.working() > 0 }
	if _, err := f.r.attend(t.Context(), pressOn(1, keyboard), until(t, busy, answer(1, say("elsewhere")), nil)); err != nil {
		t.Fatal(err)
	}
	fb := f.bot.feedbacks()
	last := fb[len(fb)-1]
	if last.State != abi.FeedbackDone || last.MessageID != 77 || last.Buttons[0][1].URL != "https://www.imdb.com/" {
		t.Fatalf("%+v", last)
	}
}

func TestAPressOnAMessageWithoutAKnownKeyboardOnlyShowsTyping(t *testing.T) {
	f := quickRunner(t)
	busy := func() bool { return f.bot.working() > 0 }
	if _, err := f.r.attend(t.Context(), pressOn(1, nil), until(t, busy, outcome{}, nil)); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.bot.feedbacks()[1:] {
		if r.MessageID != 0 || r.Buttons != nil || r.State != abi.FeedbackWorking {
			t.Fatalf("%+v", r)
		}
	}
}

func TestTypingIsRefreshedWhileTheWorkLasts(t *testing.T) {
	f := quickRunner(t)
	thrice := func() bool { return f.bot.working() >= 3 }
	if _, err := f.r.attend(t.Context(), update(1, 1, "/search x"), until(t, thrice, outcome{}, nil)); err != nil {
		t.Fatal(err)
	}
	n := f.bot.working()
	time.Sleep(4 * quick.refresh)
	if f.bot.working() != n {
		t.Fatal("typing went on after the work ended")
	}
}

// overrun is a work that runs until its time is up.
func overrun(ctx context.Context) (outcome, error) {
	<-ctx.Done()
	return outcome{}, ctx.Err()
}

func TestACommandPastItsBudgetEndsInTheTimedOutLine(t *testing.T) {
	f := quickRunner(t)
	f.r.pace.budget = 50 * time.Millisecond
	out, err := f.r.attend(t.Context(), update(1, 1, "/search x"), overrun)
	if err != nil || len(out.replies) != 1 || out.replies[0].editID != 101 ||
		texts(out.replies[0].msg)[0] != "❌ This took too long and was stopped. Try again in a moment." {
		t.Fatalf("%+v %v", out.replies, err)
	}
}

func TestAPressPastItsBudgetGetsItsKeyboardBackAndTheLine(t *testing.T) {
	f := quickRunner(t)
	f.r.pace.budget = 50 * time.Millisecond
	out, err := f.r.attend(t.Context(), pressOn(1, keyboard), overrun)
	if err != nil || len(out.replies) != 1 || out.replies[0].editID != 0 || !strings.Contains(texts(out.replies[0].msg)[0], "too long") {
		t.Fatalf("%+v %v", out.replies, err)
	}
	fb := f.bot.feedbacks()
	if last := fb[len(fb)-1]; last.State != abi.FeedbackFailed || last.MessageID != 77 || last.Buttons[0][0].Data != "t:abc" {
		t.Fatalf("%+v", last)
	}
}

func TestAFailedWorkShowsTheFailureAndReturnsItsError(t *testing.T) {
	f := quickRunner(t)
	boom := errors.New("database is locked")
	placed := func() bool { return len(f.bot.sends()) == 1 }
	_, err := f.r.attend(t.Context(), update(1, 1, "/status"), until(t, placed, outcome{}, boom))
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	s := f.bot.sends()
	if len(s) != 2 || s[1].EditMessageID != 101 || texts(s[1].Message)[0] != "❌ This could not finish. Try again in a moment." {
		t.Fatalf("%+v", s)
	}
	f = quickRunner(t)
	busy := func() bool { return f.bot.working() > 0 }
	if _, err := f.r.attend(t.Context(), pressOn(1, keyboard), until(t, busy, outcome{}, boom)); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	fb := f.bot.feedbacks()
	if last := fb[len(fb)-1]; last.State != abi.FeedbackFailed || last.Buttons[0][0].Data != "t:abc" {
		t.Fatalf("%+v", last)
	}
}

func TestAWorkCutByShutdownIsNotATimeout(t *testing.T) {
	f := quickRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	out, err := f.r.attend(ctx, update(1, 1, "/status"), overrun)
	if !errors.Is(err, context.Canceled) || len(out.replies) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestAFailedReceiptStillRunsTheWork(t *testing.T) {
	f := quickRunner(t)
	f.bot.feedbackErr = errors.New("timeout")
	out, err := f.r.attend(t.Context(), update(1, 1, "/help"), noted(f.bot, answer(1, say("help"))))
	if err != nil || len(out.replies) != 1 || !slices.Contains(f.bot.seen(), "work") {
		t.Fatalf("%v %v", f.bot.seen(), err)
	}
}

// busyPress is an attention on a slow press whose keyboard shows busy.
func busyPress(f fixture, message int64) *attention {
	u := pressOn(1, keyboard)
	u.MessageID = message
	return &attention{r: f.r, u: u, busy: true}
}

func TestAPlaceholderWithTheFirstIdIsStillEditedByTheResult(t *testing.T) {
	f := quickRunner(t)
	a := &attention{r: f.r, u: update(1, 1, "/status"), placeholder: 1}
	out := a.done(t.Context(), answer(1, say("result")))
	if out.replies[0].editID != 1 || a.placeholder != 0 {
		t.Fatalf("%+v placeholder=%d", out.replies, a.placeholder)
	}
}

func TestAResultEditingAnotherMessageKeepsItsTargetAndGivesTheKeyboardBack(t *testing.T) {
	f := quickRunner(t)
	a := busyPress(f, 77)
	out := a.done(t.Context(), outcome{replies: []reply{{chat: 1, msg: say("card"), editID: 5}}})
	if out.replies[0].editID != 5 {
		t.Fatalf("the reply keeps its own target: %+v", out.replies)
	}
	fb := f.bot.feedbacks()
	if len(fb) != 1 || fb[0].State != abi.FeedbackDone || fb[0].MessageID != 77 {
		t.Fatalf("the pressed message gets its keyboard back: %+v", fb)
	}
}

func TestAResultReplacingThePressedMessageWithTheFirstIdLeavesItsKeyboard(t *testing.T) {
	f := quickRunner(t)
	a := busyPress(f, 1)
	a.done(t.Context(), outcome{replies: []reply{{chat: 1, msg: say("page"), editID: 1}}})
	if fb := f.bot.feedbacks(); len(fb) != 0 {
		t.Fatalf("the result replaced the keyboard; nothing restores it: %+v", fb)
	}
}

func TestAFailureEditsAPlaceholderWithTheFirstId(t *testing.T) {
	f := quickRunner(t)
	a := &attention{r: f.r, u: update(1, 1, "/status"), placeholder: 1}
	a.failed(t.Context())
	s := f.bot.sends()
	if len(s) != 1 || s[0].EditMessageID != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestOnlyAFailedFeedbackIsLogged(t *testing.T) {
	f := quickRunner(t)
	var buf strings.Builder
	f.r.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.r.signal(t.Context(), abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 1})
	if buf.Len() != 0 {
		t.Fatalf("a delivered feedback logs nothing: %s", buf.String())
	}
	f.bot.feedbackErr = errors.New("timeout")
	f.r.signal(t.Context(), abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 1})
	if !strings.Contains(buf.String(), "chat bot feedback") || !strings.Contains(buf.String(), "timeout") {
		t.Fatalf("a failed feedback is logged: %q", buf.String())
	}
}

func TestAResultThatEditsItsOwnMessageLeavesThePlaceholderForTheNextNewOne(t *testing.T) {
	f := quickRunner(t)
	a := &attention{r: f.r, u: update(1, 1, "/status"), placeholder: 9}
	out := a.done(t.Context(), outcome{replies: []reply{{chat: 1, msg: say("card"), editID: 5}, {chat: 1, msg: say("new")}}})
	if out.replies[0].editID != 5 || out.replies[1].editID != 9 {
		t.Fatalf("%+v", out.replies)
	}
}
