package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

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
	inst  string
	repo  Repo
	tools Tools
	setup abi.ChatSetup
	now   func() time.Time
}

// reply is one message for one chat.
type reply struct {
	chat int64
	msg  abi.ChatMessage
}

// handle answers one update; edits and other updates answer nothing.
func (c *conv) handle(ctx context.Context, u abi.ChatUpdate) ([]reply, error) {
	if u.Type != abi.UpdateMessage || u.ChatID == 0 {
		return nil, nil
	}
	cmd, isCmd := parseCommand(u.Text)
	if isCmd && cmd.name == "pair" {
		return c.pair(ctx, u, cmd.arg)
	}
	ok, err := c.allowed(ctx, u.UserID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []reply{{u.ChatID, privateMessage()}}, nil
	}
	return c.command(ctx, u, cmd)
}

func (c *conv) command(ctx context.Context, u abi.ChatUpdate, cmd command) ([]reply, error) {
	switch cmd.name {
	case "start":
		return []reply{{u.ChatID, helloMessage()}}, nil
	case "status":
		return []reply{{u.ChatID, c.status(ctx)}}, nil
	case "unpair":
		if err := c.repo.RemoveUser(ctx, c.inst, u.UserID); err != nil {
			return nil, err
		}
		msg := "This account is unpaired."
		if slices.Contains(c.setup.AllowedUsers, u.UserID) {
			msg = "This account is allowed in lootarr's configuration; remove it there to stop using the bot."
		}
		return []reply{{u.ChatID, say(msg)}}, nil
	}
	return []reply{{u.ChatID, helpMessage()}}, nil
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

// pair checks a code against the instance's live code: a match pairs the
// sender and uses the code up; too many wrong codes withdraw it.
func (c *conv) pair(ctx context.Context, u abi.ChatUpdate, code string) ([]reply, error) {
	p, ok, err := c.repo.Pairing(ctx, c.inst)
	if err != nil {
		return nil, err
	}
	switch {
	case !ok || !c.now().Before(p.ExpiresAt):
		return []reply{{u.ChatID, say("There is no valid pairing code. Press Pair a phone on the bot's page in lootarr for a new one.")}}, nil
	case code == "" || !sameHash(codeHash(code), p.Hash):
		return c.wrongCode(ctx, u, p)
	}
	if err := c.repo.AddUser(ctx, c.inst, u.UserID, c.now()); err != nil {
		return nil, err
	}
	if err := c.repo.DeletePairing(ctx, c.inst); err != nil {
		return nil, err
	}
	m := helloMessage()
	m.Lines[0] = line(bold("Paired ✅"))
	return []reply{{u.ChatID, m}}, nil
}

func (c *conv) wrongCode(ctx context.Context, u abi.ChatUpdate, p store.ChatPairing) ([]reply, error) {
	if p.Failures+1 >= maxPairingFailures {
		if err := c.repo.DeletePairing(ctx, c.inst); err != nil {
			return nil, err
		}
		return []reply{{u.ChatID, say("Wrong code. Too many wrong codes: that code is withdrawn; create a new one in lootarr.")}}, nil
	}
	if err := c.repo.PairingFailed(ctx, c.inst); err != nil {
		return nil, err
	}
	return []reply{{u.ChatID, say("Wrong code.")}}, nil
}

// client names the bot in lootarr's History.
func (c *conv) client() string { return "chatbot:" + c.inst }

// statusLimit is how many downloads /status lists.
const statusLimit = 10

func (c *conv) status(ctx context.Context) abi.ChatMessage {
	var page struct {
		Items      []download `json:"items"`
		NextCursor string     `json:"nextCursor"`
	}
	if err := c.tools.Call(ctx, c.client(), "get_queue", map[string]any{"limit": statusLimit}, &page); err != nil {
		return say("Cannot read the queue right now: " + err.Error())
	}
	return statusMessage(page.Items, page.NextCursor != "", c.unreachableClients(ctx))
}

// unreachableClients names download clients whose health is not OK, so a
// queue that may be stale says so.
func (c *conv) unreachableClients(ctx context.Context) []string {
	var h struct {
		Integrations []struct {
			Ref struct {
				Type string `json:"type"`
				Key  string `json:"key"`
			} `json:"ref"`
			Status string `json:"status"`
		} `json:"integrations"`
	}
	if c.tools.Call(ctx, c.client(), "get_health", map[string]any{}, &h) != nil {
		return nil
	}
	var out []string
	for _, i := range h.Integrations {
		if i.Ref.Type == "downloader" && badHealth(i.Status) {
			out = append(out, i.Ref.Key)
		}
	}
	return out
}

func badHealth(status string) bool {
	return status == "failing" || status == "action_needed" || status == "backed_off"
}

// outbox turns replies into outbox entries.
func (c *conv) outbox(rs []reply) []store.ChatOutbox {
	now := c.now()
	out := make([]store.ChatOutbox, 0, len(rs))
	for _, r := range rs {
		out = append(out, store.ChatOutbox{Instance: c.inst, ChatID: r.chat, Message: r.msg, NextAt: now,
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
