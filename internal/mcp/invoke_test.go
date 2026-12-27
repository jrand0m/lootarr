// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
)

func TestInvokeRunsToolsWithoutTheMCPEndpointAndAuditsWrites(t *testing.T) {
	h := newHarness(t)
	h.setMCP(config.MCP{Enabled: false, Scope: config.MCPScopeRead})
	sub := h.bus.Subscribe(16, func(t domain.EventType) bool { return t == domain.EvMCPCalled })
	ctx := context.Background()
	res, err := h.s.Invoke(ctx, "chatbot:phone", "get_queue", json.RawMessage(`{"limit":5}`))
	if err != nil || res.Data == nil {
		t.Fatal(res, err)
	}
	if _, err := h.s.Invoke(ctx, "chatbot:phone", "set_monitored", json.RawMessage(`{"kind":"movie","id":1,"monitored":false}`)); err != nil {
		t.Fatal(err)
	}
	ev := next(t, sub)
	if d := ev.Data.(CallData); d.Tool != "set_monitored" || d.Client != "chatbot:phone" || d.Key != KeyHost || ev.Actor != "mcp:chatbot:phone" {
		t.Fatalf("only the write is audited, under the bot: %+v", d)
	}
	if _, err := h.s.Invoke(ctx, "c", "nope", nil); err == nil || !strings.Contains(err.Error(), "no nope action") {
		t.Fatal(err)
	}
	h.modes[domain.KindMovie] = domain.ModeDisabled
	_, err = h.s.Invoke(ctx, "c", "request_movie", json.RawMessage(`{"tmdbId":99}`))
	if err == nil || !strings.Contains(err.Error(), "disabled in lootarr") {
		t.Fatal(err)
	}
	ctx2, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if ev, err := sub.Next(ctx2); err != nil || ev.Data.(CallData).Outcome != outcomeRefused {
		t.Fatal("refused write audited", err)
	}
}

func TestACallThatWaitsForStorageIsRefusedNotBroken(t *testing.T) {
	for err, want := range map[error]string{nil: outcomeOK, domain.ErrStorageAway: outcomeRefused, errors.New("x"): outcomeError} {
		if got := outcomeOf(err); got != want {
			t.Errorf("%v: %s", err, got)
		}
	}
}
