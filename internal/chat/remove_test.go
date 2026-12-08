// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func libTools() *fakeTools {
	return &fakeTools{results: map[string]any{
		"search_library": map[string]any{"items": []map[string]any{{"kind": "movie", "id": 3, "title": "Dune", "year": 2021}, {"kind": "tv", "id": 8, "title": "Dune Saga"}}},
		"cancel_request": map[string]any{"removedDownloads": 1},
	}}
}

func TestRemoveAsksToConfirmAndRunsOnce(t *testing.T) {
	ctx := context.Background()
	tools := libTools()
	c, _, now := newConv(t, tools, 1)
	list := only(t)(c.handle(ctx, msgFrom(1, "/remove dune")))
	if strings.Join(labels(list.msg), "|") != "🎬 Dune (2021)|📺 Dune Saga" || tools.args["search_library"][0]["query"] != "dune" {
		t.Fatal(labels(list.msg))
	}
	confirm := only(t)(c.handle(ctx, press(t, list.msg, "🎬 Dune (2021)", 1)))
	if texts(confirm.msg)[0] != "Remove Dune (2021) from lootarr?" || strings.Join(labels(confirm.msg), "|") != "Remove, keep files|🗑️ Remove and delete files|Cancel" {
		t.Fatal(texts(confirm.msg), labels(confirm.msg))
	}
	done := only(t)(c.handle(ctx, press(t, confirm.msg, "Remove, keep files", 1)))
	if got := strings.Join(texts(done.msg), "\n"); got != "🗑️ Removed Dune (2021)\nNo longer wanted; 1 queued downloads removed; files kept." {
		t.Fatal(got)
	}
	if a := tools.args["cancel_request"]; len(a) != 1 || a[0]["kind"] != "movie" || a[0]["id"] != 3.0 || a[0]["deleteFiles"] != false {
		t.Fatal(a)
	}
	for _, label := range []string{"Remove, keep files", "🗑️ Remove and delete files", "Cancel"} {
		o, err := c.handle(ctx, press(t, confirm.msg, label, 1))
		if err != nil || len(o.replies) != 0 || o.ack == nil || o.ack.Text != "Already done." {
			t.Fatalf("%s pressed again: %+v %v", label, o, err)
		}
	}
	if len(tools.args["cancel_request"]) != 1 {
		t.Fatal("removed twice")
	}

	confirm = only(t)(c.handle(ctx, press(t, list.msg, "📺 Dune Saga", 1)))
	*now = now.Add(confirmTTL)
	o, _ := c.handle(ctx, press(t, confirm.msg, "🗑️ Remove and delete files", 1))
	if len(o.replies) != 0 || o.ack.Text != "This button has expired; send the command again." || len(tools.args["cancel_request"]) != 1 {
		t.Fatalf("an expired confirmation acted: %+v", o)
	}
}

func TestRemoveWithFilesCancelAndFailures(t *testing.T) {
	ctx := context.Background()
	tools := libTools()
	c, _, _ := newConv(t, tools, 1)
	list := only(t)(c.handle(ctx, msgFrom(1, "/remove dune")))
	confirm := only(t)(c.handle(ctx, press(t, list.msg, "📺 Dune Saga", 1)))
	done := only(t)(c.handle(ctx, press(t, confirm.msg, "🗑️ Remove and delete files", 1)))
	if !strings.HasSuffix(texts(done.msg)[1], "files deleted.") || tools.args["cancel_request"][0]["deleteFiles"] != true {
		t.Fatal(texts(done.msg))
	}
	confirm = only(t)(c.handle(ctx, press(t, list.msg, "🎬 Dune (2021)", 1)))
	if got := only(t)(c.handle(ctx, press(t, confirm.msg, "Cancel", 1))); texts(got.msg)[0] != "Cancelled. Nothing was removed." {
		t.Fatal(texts(got.msg))
	}
	tools.errs = map[string]error{"cancel_request": errors.New("cannot reach box")}
	confirm = only(t)(c.handle(ctx, press(t, list.msg, "🎬 Dune (2021)", 1)))
	if got := only(t)(c.handle(ctx, press(t, confirm.msg, "Remove, keep files", 1))); texts(got.msg)[0] != "🚫 Could not remove Dune (2021): cannot reach box. Nothing was changed." {
		t.Fatal(texts(got.msg))
	}
	cases := map[string]string{"/remove": "What should I remove? For example: /remove dune"}
	for in, want := range cases {
		if got := one(c.handle(ctx, msgFrom(1, in))); got != want {
			t.Errorf("%s → %q", in, got)
		}
	}
	tools.results["search_library"] = map[string]any{"items": []any{}}
	if got := one(c.handle(ctx, msgFrom(1, "/remove zzz"))); got != "Nothing in the library matches “zzz”." {
		t.Fatal(got)
	}
	tools.errs["search_library"] = errors.New("busy")
	if got := one(c.handle(ctx, msgFrom(1, "/remove zzz"))); got != "⚠️ Cannot search the library right now: busy." {
		t.Fatal(got)
	}
}

func TestButtonsAreRefusedToOthersAndWhenBroken(t *testing.T) {
	ctx := context.Background()
	tools := libTools()
	c, repo, _ := newConv(t, tools, 1, 2)
	list := only(t)(c.handle(ctx, msgFrom(1, "/remove dune")))
	pressed := press(t, list.msg, "🎬 Dune (2021)", 1)
	cases := []struct {
		name string
		u    abi.ChatUpdate
		ack  string
	}{
		{"another allowed user", withUser(pressed, 2), "This button is not available; send the command again."},
		{"a stranger", withUser(pressed, 9), "This bot is private."},
		{"not ours", withData(pressed, "x:1"), "This button is not from lootarr."},
		{"unknown", withData(pressed, "t:NOPE"), "This button is not available; send the command again."},
	}
	for _, tc := range cases {
		o, err := c.handle(ctx, tc.u)
		if err != nil || len(o.replies) != 0 || o.ack == nil || o.ack.Text != tc.ack {
			t.Errorf("%s: %+v %v", tc.name, o, err)
		}
	}
	// the owner's button still works after the refusals
	if got := only(t)(c.handle(ctx, pressed)); texts(got.msg)[0] != "Remove Dune (2021) from lootarr?" {
		t.Fatal(texts(got.msg))
	}
	// an action that cannot be read, or that lost its item, changes nothing
	for _, raw := range []string{`not json`, `{"k":"confirm"}`, `{"k":"remove"}`, `{"k":"pick"}`, `{"k":"profile"}`, `{"k":"what"}`} {
		data, _ := c.token(ctx, pressed, action{}, browseTTL, "")
		tok := strings.TrimPrefix(data, dataPrefix)
		_ = repo.PutTokens(ctx, storeToken(c, tok+"x", raw))
		o, err := c.handle(ctx, withData(pressed, data+"x"))
		if err != nil || (len(o.replies) == 1 && !strings.Contains(texts(o.replies[0].msg)[0], "send the command again")) ||
			(len(o.replies) == 0 && o.ack.Text != "This button is broken; send the command again.") {
			t.Errorf("%s: %+v %v", raw, o, err)
		}
	}
	if len(tools.args["cancel_request"]) != 0 {
		t.Fatal("a broken button removed something")
	}
}

func TestConfirmViewWithoutAnItem(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{}, 1)
	for _, f := range []func() (abi.ChatMessage, error){
		func() (abi.ChatMessage, error) { return c.confirmView(context.Background(), msgFrom(1, ""), action{}) },
		func() (abi.ChatMessage, error) { return c.removeItem(context.Background(), action{}) },
		func() (abi.ChatMessage, error) { return c.itemView(context.Background(), msgFrom(1, ""), action{}) },
		func() (abi.ChatMessage, error) {
			return c.itemView(context.Background(), msgFrom(1, ""), action{Pick: &candidate{Kind: "book"}})
		},
		func() (abi.ChatMessage, error) { return c.seasonView(context.Background(), msgFrom(1, ""), action{}) },
		func() (abi.ChatMessage, error) { return c.episodesView(context.Background(), msgFrom(1, ""), action{}) },
		func() (abi.ChatMessage, error) {
			return c.albumView(context.Background(), msgFrom(1, ""), action{Pick: &candidate{}})
		},
		func() (abi.ChatMessage, error) {
			return c.get(context.Background(), msgFrom(1, ""), action{Pick: &candidate{}})
		},
		func() (abi.ChatMessage, error) { return c.add(context.Background(), nil, download{}, profileChoice{}) },
	} {
		if m, err := f(); err != nil || !strings.Contains(texts(m)[0], "broken") {
			t.Errorf("%v %v", texts(m), err)
		}
	}
}

func withUser(u abi.ChatUpdate, user int64) abi.ChatUpdate  { u.UserID, u.ChatID = user, user; return u }
func withData(u abi.ChatUpdate, data string) abi.ChatUpdate { u.Data = data; return u }

func storeToken(c *conv, tok, raw string) store.ChatToken {
	return store.ChatToken{Instance: c.inst, Token: tok, ChatID: 1, UserID: 1, Action: []byte(raw), ExpiresAt: c.now().Add(time.Hour)}
}
