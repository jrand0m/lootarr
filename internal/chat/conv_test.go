// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// fakeTools answers tools from a map of results (or errors).
type fakeTools struct {
	results map[string]any
	errs    map[string]error
	calls   []string
	args    map[string][]map[string]any
	budget  map[string]time.Duration // the time each tool was last given; 0 = no deadline
}

func (f *fakeTools) Call(ctx context.Context, client, tool string, args, out any) error {
	f.calls = append(f.calls, client+" "+tool)
	if f.budget == nil {
		f.budget = map[string]time.Duration{}
	}
	f.budget[tool] = 0
	if dl, ok := ctx.Deadline(); ok {
		f.budget[tool] = time.Until(dl)
	}
	if f.args == nil {
		f.args = map[string][]map[string]any{}
	}
	var a map[string]any
	_ = decode(args, &a)
	f.args[tool] = append(f.args[tool], a)
	if err := f.errs[tool]; err != nil {
		return err
	}
	return decode(f.results[tool], out)
}

func openRepo(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

var t0 = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func newConv(t *testing.T, tools *fakeTools, allowed ...int64) (*conv, store.Chat, *time.Time) {
	now := t0
	repo := openRepo(t).Chat()
	return &conv{inst: "phone", repo: repo, tools: tools, setup: abi.ChatSetup{AllowedUsers: allowed}, now: func() time.Time { return now }}, repo, &now
}

func msgFrom(user int64, text string) abi.ChatUpdate {
	return abi.ChatUpdate{ID: 1, Type: abi.UpdateMessage, ChatID: user, UserID: user, Text: text}
}

// one is the text of the only reply, or a description of what went wrong.
func one(o outcome, err error) string {
	if err != nil || len(o.replies) != 1 {
		return fmt.Sprintf("ERROR: %d replies, %v", len(o.replies), err)
	}
	return strings.Join(texts(o.replies[0].msg), "\n")
}

func TestStrangersGetOnlyThePrivateNotice(t *testing.T) {
	tools := &fakeTools{}
	c, _, _ := newConv(t, tools)
	for _, text := range []string{"/status", "/start", "hello"} {
		if got := one(c.handle(context.Background(), msgFrom(9, text))); !strings.Contains(got, "private") {
			t.Fatalf("%q → %s", text, got)
		}
	}
	if len(tools.calls) != 0 {
		t.Fatalf("a stranger reached the tools: %v", tools.calls)
	}
	edited := msgFrom(9, "/status")
	edited.Type = abi.UpdateEdited
	if o, err := c.handle(context.Background(), edited); len(o.replies) != 0 || err != nil {
		t.Fatal("an edit is never run")
	}
}

func TestPairingWithAOneTimeCode(t *testing.T) {
	ctx := context.Background()
	c, repo, now := newConv(t, &fakeTools{})
	if got := one(c.handle(ctx, msgFrom(5, "/pair ABCD-EFGH"))); !strings.Contains(got, "no valid pairing code") {
		t.Fatal(got)
	}
	_ = repo.SetPairing(ctx, "phone", codeHash("ABCD-EFGH"), now.Add(pairingTTL))
	if got := one(c.handle(ctx, msgFrom(5, "/pair WRONG-CODE"))); got != "⚠️ Wrong code." {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(5, "/pair abcd efgh"))); !strings.HasPrefix(got, "✅ Paired\n") {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(5, "/start"))); !strings.HasPrefix(got, "Hello") {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(6, "/pair ABCD-EFGH"))); !strings.Contains(got, "no valid pairing code") {
		t.Fatal("a used code paired again: " + got)
	}
	if got := one(c.handle(ctx, msgFrom(5, "/unpair"))); got != "This account is unpaired." {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(5, "/start"))); !strings.Contains(got, "private") {
		t.Fatal("unpaired user still in")
	}
}

func TestPairingCodesExpireAndWithdrawAfterFiveFailures(t *testing.T) {
	ctx := context.Background()
	c, repo, now := newConv(t, &fakeTools{})
	_ = repo.SetPairing(ctx, "phone", codeHash("ABCD-EFGH"), now.Add(pairingTTL))
	for i := 0; i < 4; i++ {
		one(c.handle(ctx, msgFrom(5, "/pair")))
	}
	if got := one(c.handle(ctx, msgFrom(5, "/pair NOPE"))); !strings.Contains(got, "withdrawn") {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(5, "/pair ABCD-EFGH"))); !strings.Contains(got, "no valid pairing code") {
		t.Fatal("withdrawn code still works")
	}
	_ = repo.SetPairing(ctx, "phone", codeHash("ABCD-EFGH"), now.Add(pairingTTL))
	*now = now.Add(pairingTTL)
	if got := one(c.handle(ctx, msgFrom(5, "/pair ABCD-EFGH"))); !strings.Contains(got, "no valid pairing code") {
		t.Fatal("expired code works")
	}
}

func TestConfiguredUsersNeedNoPairing(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{}, 42)
	if got := one(c.handle(context.Background(), msgFrom(42, "/whatever"))); !strings.HasPrefix(got, "lootarr\n\n/search TEXT\nfind movies") {
		t.Fatal(got)
	}
	if got := one(c.handle(context.Background(), msgFrom(42, "/unpair"))); !strings.Contains(got, "configuration") {
		t.Fatal(got)
	}
}

func TestStatusListsTheClientsTorrents(t *testing.T) {
	tools := &fakeTools{results: map[string]any{
		"list_client_torrents": map[string]any{"items": []map[string]any{{"name": "Dune", "state": "downloading", "progress": 0.5, "speed": 2e6, "eta": 120, "kind": "movie"}},
			"total": 12, "counts": map[string]int{"downloading": 12}, "downSpeed": 2e6, "unreachable": []string{"box"}},
	}}
	c, _, _ := newConv(t, tools, 1)
	got := one(c.handle(context.Background(), msgFrom(1, "/status")))
	want := "🟢 12 · ↓ 2.0 MB/s\n🟢 🎬 🟩🟩🟨⬜⬜ ···· · Dune · 02m · 2.0 MB/s\n+11 more\n⚠️ Last known state: cannot reach box"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	if len(tools.calls) != 1 || tools.calls[0] != "chatbot:phone list_client_torrents" {
		t.Fatal(tools.calls)
	}
	has(t, tap(t, c, said(t, c, "/status"), "🔄 Refresh"), "🟢 12 · ↓")
	tools.errs = map[string]error{"list_client_torrents": errors.New("no download clients")}
	if got := one(c.handle(context.Background(), msgFrom(1, "/status"))); got != "⚠️ Cannot read the download clients right now: no download clients." {
		t.Fatal(got)
	}
}

func TestOutboxEntriesExpire(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{})
	out := c.outbox([]reply{{chat: 7, msg: say("hi"), editID: 3}})
	if len(out) != 1 || out[0].ChatID != 7 || out[0].EditID != 3 || out[0].Instance != "phone" || !out[0].ExpiresAt.Equal(t0.Add(replyTTL)) || !out[0].NextAt.Equal(t0) {
		t.Fatalf("%+v", out)
	}
}

func TestDecodeRefusesWhatCannotBeEncoded(t *testing.T) {
	var v any
	if err := decode(make(chan int), &v); err == nil {
		t.Fatal("channel encoded")
	}
}
