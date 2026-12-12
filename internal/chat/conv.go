// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Repo is the state the chat service keeps (store.Chat).
type Repo interface {
	Cursor(ctx context.Context, instance string) (int64, error)
	BeginUpdate(ctx context.Context, instance string, id int64, now time.Time) (string, error)
	FinishUpdate(ctx context.Context, instance string, id int64, now time.Time, replies []store.ChatOutbox) error
	Enqueue(ctx context.Context, entries ...store.ChatOutbox) error
	Pending(ctx context.Context, instance string) ([]store.ChatOutbox, error)
	Sent(ctx context.Context, id, messageID int64) error
	Retry(ctx context.Context, id int64, attempts int, next time.Time, reason string) error
	Resend(ctx context.Context, id int64) error
	Drop(ctx context.Context, id int64, reason string) error
	Users(ctx context.Context, instance string) ([]int64, error)
	AddUser(ctx context.Context, instance string, user int64, now time.Time) error
	RemoveUser(ctx context.Context, instance string, user int64) error
	ClearUsers(ctx context.Context, instance string) error
	SetPairing(ctx context.Context, instance, hash string, expires time.Time) error
	Pairing(ctx context.Context, instance string) (store.ChatPairing, bool, error)
	PairingFailed(ctx context.Context, instance string) error
	DeletePairing(ctx context.Context, instance string) error
	PutTokens(ctx context.Context, tokens ...store.ChatToken) error
	UseToken(ctx context.Context, instance, token string, chat, user int64, now time.Time) (store.ChatToken, store.TokenStatus, error)
	Follow(ctx context.Context, f store.ChatFollow) error
	Follower(ctx context.Context, priority int64) (store.ChatFollow, bool, error)
	Unfollow(ctx context.Context, priority int64) error
	Prune(ctx context.Context, before time.Time) error
}

// Tools runs lootarr's assistant tools in-process and decodes the
// structured result into out.
type Tools interface {
	Call(ctx context.Context, client, tool string, args, out any) error
}

// replyTTL is how long a reply to a command stays worth sending.
const replyTTL = 10 * time.Minute

// conv is the conversation of one instance.
type conv struct {
	inst   string
	repo   Repo
	tools  Tools
	setup  abi.ChatSetup
	family marks.Family // the marks the messages use
	now    func() time.Time
	limit  *limiter
}

// reply is one message for one chat; editID names a message to replace.
type reply struct {
	chat   int64
	msg    abi.ChatMessage
	editID int64
}

// outcome is what handling an update produced: replies and, for a button
// press, its acknowledgement.
type outcome struct {
	replies []reply
	ack     *abi.ChatAnswerRequest
}

func answer(chat int64, m abi.ChatMessage) outcome {
	return outcome{replies: []reply{{chat: chat, msg: m}}}
}

// work is the slow part of handling an update (a command, a button's
// action); it runs after the update was acknowledged.
type work func(context.Context) (outcome, error)

// handle answers one update; edits and other updates answer nothing.
func (c *conv) handle(ctx context.Context, u abi.ChatUpdate) (outcome, error) {
	out, w, err := c.accept(ctx, u)
	if w == nil || err != nil {
		return out, err
	}
	return w(ctx)
}

// accept makes the quick checks of an update: it returns either the final
// outcome (a refusal, nothing to do) or the work to run.
func (c *conv) accept(ctx context.Context, u abi.ChatUpdate) (outcome, work, error) {
	switch {
	case u.ChatID == 0:
		return outcome{}, nil, nil
	case u.Type == abi.UpdateMessage:
		return c.message(ctx, u)
	case u.Type == abi.UpdateButton:
		return c.button(ctx, u)
	}
	return outcome{}, nil, nil
}

func (c *conv) message(ctx context.Context, u abi.ChatUpdate) (outcome, work, error) {
	if ok, warn := c.allow(u.UserID); !ok {
		return c.slowDown(u.ChatID, warn), nil, nil
	}
	cmd, _ := parseCommand(u.Text)
	if cmd.name == "pair" {
		return outcome{}, func(ctx context.Context) (outcome, error) { return c.pair(ctx, u, cmd.arg) }, nil
	}
	ok, err := c.allowed(ctx, u.UserID)
	if err != nil || !ok {
		return answer(u.ChatID, privateMessage()), nil, err
	}
	return outcome{}, func(ctx context.Context) (outcome, error) { return c.command(ctx, u, cmd) }, nil
}

// allow applies the rate limit (none when the conversation has no limiter).
func (c *conv) allow(user int64) (ok, warn bool) {
	if c.limit == nil {
		return true, false
	}
	return c.limit.allow(user, c.now())
}

func (c *conv) slowDown(chat int64, warn bool) outcome {
	if !warn {
		return outcome{}
	}
	return answer(chat, warnSay(c.family, "Slow down a little: too many commands. Try again in a minute."))
}

// commands maps command names onto their handlers.
func (c *conv) commands() map[string]func(context.Context, abi.ChatUpdate, string) (outcome, error) {
	search := func(kind string) func(context.Context, abi.ChatUpdate, string) (outcome, error) {
		return func(ctx context.Context, u abi.ChatUpdate, q string) (outcome, error) {
			return c.search(ctx, u, kind, q)
		}
	}
	return map[string]func(context.Context, abi.ChatUpdate, string) (outcome, error){
		"start": func(_ context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
			return answer(u.ChatID, helloMessage(c.family)), nil
		},
		"priority": c.priorityCommand, "prio": c.priorityCommand, "prioritise": c.priorityCommand,
		"pause": c.downloadHandler("pause"), "resume": c.downloadHandler("resume"), "info": c.downloadHandler("info"),
		"status": c.statusCommand, "health": c.health, "unpair": c.unpair, "remove": c.remove,
		"cleanup": c.cleanupCommand,
		"search":  search(""), "movie": search("movie"), "tv": search("tv"), "series": search("tv"), "music": search("music"),
	}
}

func (c *conv) command(ctx context.Context, u abi.ChatUpdate, cmd command) (outcome, error) {
	if run, ok := c.commands()[cmd.name]; ok {
		return run(ctx, u, cmd.arg)
	}
	return answer(u.ChatID, helpMessage(c.family)), nil
}

func (c *conv) unpair(ctx context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
	if err := c.repo.RemoveUser(ctx, c.inst, u.UserID); err != nil {
		return outcome{}, err
	}
	msg := "This account is unpaired."
	if slices.Contains(c.setup.AllowedUsers, u.UserID) {
		msg = "This account is allowed in lootarr's configuration; remove it there to stop using the bot."
	}
	return answer(u.ChatID, say(msg)), nil
}

func (c *conv) allowed(ctx context.Context, user int64) (bool, error) {
	if user == 0 {
		return false, nil
	}
	if slices.Contains(c.setup.AllowedUsers, user) {
		return true, nil
	}
	users, err := c.repo.Users(ctx, c.inst)
	return slices.Contains(users, user), err
}

// recipients are the users notifications go to: configured and paired.
func (c *conv) recipients(ctx context.Context) ([]int64, error) {
	users, err := c.repo.Users(ctx, c.inst)
	out := append([]int64{}, c.setup.AllowedUsers...)
	for _, u := range users {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out, err
}

// pair checks a code against the instance's live code: a match pairs the
// sender and uses the code up; too many wrong codes withdraw it.
func (c *conv) pair(ctx context.Context, u abi.ChatUpdate, code string) (outcome, error) {
	p, ok, err := c.repo.Pairing(ctx, c.inst)
	if err != nil {
		return outcome{}, err
	}
	switch {
	case !ok || !c.now().Before(p.ExpiresAt):
		return answer(u.ChatID, warnSay(c.family, "There is no valid pairing code. Press Pair a phone on the bot's page in lootarr for a new one.")), nil
	case code == "" || !sameHash(codeHash(code), p.Hash):
		return c.wrongCode(ctx, u, p)
	}
	if err := c.repo.AddUser(ctx, c.inst, u.UserID, c.now()); err != nil {
		return outcome{}, err
	}
	if err := c.repo.DeletePairing(ctx, c.inst); err != nil {
		return outcome{}, err
	}
	return answer(u.ChatID, greeting(marks.Of(c.family, marks.OutcomeDone)+" Paired", c.family)), nil
}

func (c *conv) wrongCode(ctx context.Context, u abi.ChatUpdate, p store.ChatPairing) (outcome, error) {
	if p.Failures+1 >= maxPairingFailures {
		if err := c.repo.DeletePairing(ctx, c.inst); err != nil {
			return outcome{}, err
		}
		return answer(u.ChatID, refusedSay(c.family, "Wrong code. Too many wrong codes: that code is withdrawn; create a new one in lootarr.")), nil
	}
	if err := c.repo.PairingFailed(ctx, c.inst); err != nil {
		return outcome{}, err
	}
	return answer(u.ChatID, warnSay(c.family, "Wrong code.")), nil
}

// client names the bot in lootarr's History.
func (c *conv) client() string { return "chatbot:" + c.inst }

// call runs a tool for the bot.
func (c *conv) call(ctx context.Context, tool string, args, out any) error {
	return c.tools.Call(ctx, c.client(), tool, args, out)
}

// lookupBudget bounds one lookup at the metadata providers made for a chat:
// an overloaded provider answers in time or its kind is reported as not
// answering, while the others' results are shown.
const lookupBudget = 12 * time.Second

// lookup is call for a read-only lookup at the providers, within lookupBudget.
func (c *conv) lookup(ctx context.Context, tool string, args, out any) error {
	ctx, cancel := context.WithTimeout(ctx, lookupBudget)
	defer cancel()
	return c.call(ctx, tool, args, out)
}

// statusLimit is how many torrents /status lists.
const statusLimit = 10

func (c *conv) statusCommand(ctx context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
	m, err := c.statusView(ctx, u)
	return answer(u.ChatID, m), err
}

// statusView lists what the download clients hold, all categories, active
// first, with an info button per listed download of lootarr's and a Refresh
// button that edit the message in place.
func (c *conv) statusView(ctx context.Context, u abi.ChatUpdate) (abi.ChatMessage, error) {
	var st torrentStatus
	if err := c.call(ctx, "list_client_torrents", map[string]any{"limit": statusLimit}, &st); err != nil {
		return warnSay(c.family, "Cannot read the download clients right now: "+toolError(err)), nil
	}
	m, shown := statusMessage(st, c.family, cmp.Or(c.setup.MaxText, platform.Text))
	info, err := c.infoKeyboard(ctx, u, st.Items[:shown])
	if err != nil {
		return m, err
	}
	tok, err := c.token(ctx, u, action{Kind: actRefresh}, browseTTL, "")
	m.Buttons = append(info, []abi.ChatButton{{Label: marks.Of(c.family, marks.ActionRefresh) + " Refresh", Data: tok}})
	return m, err
}

// outbox turns replies into outbox entries.
func (c *conv) outbox(rs []reply) []store.ChatOutbox {
	now := c.now()
	out := make([]store.ChatOutbox, 0, len(rs))
	for _, r := range rs {
		out = append(out, store.ChatOutbox{Instance: c.inst, ChatID: r.chat, EditID: r.editID, Message: r.msg, NextAt: now,
			ExpiresAt: now.Add(replyTTL), CreatedAt: now})
	}
	return out
}

// decode is json round-tripping for tool results held as any.
func decode(data any, out any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode tool result: %w", err)
	}
	return json.Unmarshal(b, out)
}

// toolError is a tool failure as one plain sentence.
func toolError(err error) string { return strings.TrimSuffix(err.Error(), ".") + "." }
