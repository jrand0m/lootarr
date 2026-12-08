// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func text(s string) abi.ChatMessage { return abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: s}}}} }

func TestChatCursorAndUpdatesAreIdempotent(t *testing.T) {
	ctx, r, now := context.Background(), open(t, t.TempDir()).Chat(), time.UnixMilli(1_000_000).UTC()
	if c, err := r.Cursor(ctx, "phone"); err != nil || c != 0 {
		t.Fatal(c, err)
	}
	if prev, err := r.BeginUpdate(ctx, "phone", 7, now); err != nil || prev != "" {
		t.Fatal(prev, err)
	}
	if prev, err := r.BeginUpdate(ctx, "phone", 7, now); prev != UpdateStarted || err != nil {
		t.Fatalf("second begin sees %q %v", prev, err)
	}
	reply := ChatOutbox{Instance: "phone", ChatID: 5, Message: text("hi"), NextAt: now, ExpiresAt: now.Add(time.Minute), CreatedAt: now}
	if err := r.FinishUpdate(ctx, "phone", 7, now, []ChatOutbox{reply}); err != nil {
		t.Fatal(err)
	}
	if prev, _ := r.BeginUpdate(ctx, "phone", 7, now); prev != UpdateDone {
		t.Fatalf("after finish %q", prev)
	}
	_ = r.FinishUpdate(ctx, "phone", 3, now, nil) // an older id never moves the cursor back
	if c, _ := r.Cursor(ctx, "phone"); c != 8 {
		t.Fatalf("cursor %d", c)
	}
	if c, _ := r.Cursor(ctx, "other"); c != 0 {
		t.Fatal("cursors are per instance")
	}
	if p, _ := r.Pending(ctx, "phone"); len(p) != 1 || p[0].Message.Lines[0][0].Text != "hi" || p[0].ChatID != 5 {
		t.Fatalf("%+v", p)
	}
}

func TestChatOutboxCoalescesAndMovesThroughStates(t *testing.T) {
	ctx, r, now := context.Background(), open(t, t.TempDir()).Chat(), time.UnixMilli(5_000_000).UTC()
	e := ChatOutbox{Instance: "i", ChatID: 1, Coalesce: "health:x", Message: text("one"), NextAt: now, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := r.Enqueue(ctx, e); err != nil {
		t.Fatal(err)
	}
	e.Message = text("two")
	other := e
	other.ChatID = 2
	plain := ChatOutbox{Instance: "i", ChatID: 1, Message: text("three"), NextAt: now, ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := r.Enqueue(ctx, e, other, plain, plain); err != nil {
		t.Fatal(err)
	}
	p, _ := r.Pending(ctx, "i")
	if len(p) != 4 || p[0].Message.Lines[0][0].Text != "two" || p[1].ChatID != 2 {
		t.Fatalf("%+v", p)
	}
	if err := r.Retry(ctx, p[0].ID, 2, now.Add(time.Minute), "down"); err != nil {
		t.Fatal(err)
	}
	got, ok, _ := r.Outbox(ctx, p[0].ID)
	if !ok || got.Attempts != 2 || !got.NextAt.Equal(now.Add(time.Minute)) || got.Error != "down" {
		t.Fatalf("%+v", got)
	}
	_ = r.Sent(ctx, p[0].ID, 99)
	_ = r.Drop(ctx, p[1].ID, "expired")
	_ = r.Resend(ctx, p[2].ID)
	if p, _ := r.Pending(ctx, "i"); len(p) != 2 {
		t.Fatalf("%+v", p)
	}
	got, _, _ = r.Outbox(ctx, p[0].ID)
	if got.State != OutboxSent || got.MessageID != 99 {
		t.Fatalf("%+v", got)
	}
	e.Message = text("four") // the coalesced entry was sent: a new one is queued
	_ = r.Enqueue(ctx, e)
	if p, _ := r.Pending(ctx, "i"); len(p) != 3 {
		t.Fatalf("%d", len(p))
	}
	if _, ok, _ := r.Outbox(ctx, 12345); ok {
		t.Error("missing entry found")
	}
	if err := r.Prune(ctx, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Outbox(ctx, p[0].ID); ok {
		t.Error("sent entry not pruned")
	}
}

func TestChatUsersAndPairing(t *testing.T) {
	ctx, r, now := context.Background(), open(t, t.TempDir()).Chat(), time.UnixMilli(9_000_000).UTC()
	_ = r.AddUser(ctx, "i", 20, now)
	_ = r.AddUser(ctx, "i", 10, now)
	_ = r.AddUser(ctx, "i", 10, now)
	_ = r.AddUser(ctx, "j", 30, now)
	if u, _ := r.Users(ctx, "i"); len(u) != 2 || u[0] != 10 || u[1] != 20 {
		t.Fatal(u)
	}
	_ = r.RemoveUser(ctx, "i", 10)
	if u, _ := r.Users(ctx, "i"); len(u) != 1 || u[0] != 20 {
		t.Fatal(u)
	}
	_ = r.ClearUsers(ctx, "i")
	if u, _ := r.Users(ctx, "i"); len(u) != 0 {
		t.Fatal(u)
	}
	if u, _ := r.Users(ctx, "j"); len(u) != 1 {
		t.Fatal("other instance touched")
	}
	if _, ok, _ := r.Pairing(ctx, "i"); ok {
		t.Fatal("no code yet")
	}
	_ = r.SetPairing(ctx, "i", "h1", now.Add(time.Minute))
	_ = r.PairingFailed(ctx, "i")
	_ = r.PairingFailed(ctx, "i")
	p, ok, _ := r.Pairing(ctx, "i")
	if !ok || p.Hash != "h1" || p.Failures != 2 || !p.ExpiresAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("%+v", p)
	}
	_ = r.SetPairing(ctx, "i", "h2", now.Add(2*time.Minute))
	if p, _, _ := r.Pairing(ctx, "i"); p.Hash != "h2" || p.Failures != 0 {
		t.Fatalf("replace: %+v", p)
	}
	_ = r.DeletePairing(ctx, "i")
	if _, ok, _ := r.Pairing(ctx, "i"); ok {
		t.Fatal("deleted code found")
	}
}

func TestChatTokensAreScopedExpireAndOneShotGroupsBurnTogether(t *testing.T) {
	ctx, r, now := context.Background(), open(t, t.TempDir()).Chat(), time.UnixMilli(20_000_000).UTC()
	keep := ChatToken{Instance: "i", Token: "keep", ChatID: 1, UserID: 1, Action: []byte(`{"k":"confirm"}`), Once: true, Group: "g1", ExpiresAt: now.Add(time.Minute)}
	del := keep
	del.Token, del.Action = "del", []byte(`{"k":"confirm","df":true}`)
	page := ChatToken{Instance: "i", Token: "page", ChatID: 1, UserID: 1, Action: []byte(`{"k":"page"}`), ExpiresAt: now.Add(time.Minute)}
	if err := r.PutTokens(ctx, keep, del, page); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := r.UseToken(ctx, "i", "del", 1, 2, now); st != TokenUnknown {
		t.Fatalf("another user's press: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "del", 9, 1, now); st != TokenUnknown {
		t.Fatalf("a press in another chat: %v", st)
	}
	for i := 0; i < 2; i++ {
		if tok, st, err := r.UseToken(ctx, "i", "page", 1, 1, now); err != nil || st != TokenOK || string(tok.Action) != `{"k":"page"}` || tok.ChatID != 1 {
			t.Fatalf("reusable token, press %d: %v %v", i, st, err)
		}
	}
	if tok, st, _ := r.UseToken(ctx, "i", "del", 1, 1, now); st != TokenOK || string(tok.Action) != `{"k":"confirm","df":true}` {
		t.Fatal(st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "del", 1, 1, now); st != TokenUsed {
		t.Fatalf("second press: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "keep", 1, 1, now); st != TokenUsed {
		t.Fatalf("a sibling of a used confirmation still works: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "page", 1, 1, now.Add(time.Minute)); st != TokenExpired {
		t.Fatalf("expired: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "j", "page", 1, 1, now); st != TokenUnknown {
		t.Fatalf("other instance: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "nope", 1, 1, now); st != TokenUnknown {
		t.Fatalf("unknown: %v", st)
	}
	if _, st, _ := r.UseToken(ctx, "i", "nope", 0, 0, now); st != TokenUnknown {
		t.Fatalf("unknown with zero ids: %v", st)
	}
	if err := r.Prune(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := r.UseToken(ctx, "i", "page", 1, 1, now); st != TokenUnknown {
		t.Fatalf("expired tokens are pruned: %v", st)
	}
}

func TestChatFollows(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Chat()
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if _, ok, err := r.Follower(ctx, 4); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := r.Follow(ctx, ChatFollow{Priority: 4, Instance: "phone", ChatID: 10, UserID: 11, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := r.Follow(ctx, ChatFollow{Priority: 4, Instance: "phone", ChatID: 20, UserID: 21, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	f, ok, err := r.Follower(ctx, 4)
	if err != nil || !ok || f != (ChatFollow{Priority: 4, Instance: "phone", ChatID: 20, UserID: 21, CreatedAt: at}) {
		t.Fatalf("%v %v %+v", err, ok, f)
	}
	if err := r.Unfollow(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Follower(ctx, 4); ok {
		t.Fatal("unfollowed")
	}
}
