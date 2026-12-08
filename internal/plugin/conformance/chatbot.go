// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Chatbot checks a chat bot. Offline: its setup answers usable values (a
// wait the host can poll with, a message limit). Live (a test instance's
// settings): the self-test passes and a poll that does not wait answers
// updates whose ids increase and whose types are known.
func Chatbot(t T, c plugin.Chatbot, live bool) {
	t.Helper()
	s, err := c.Setup(ctx(t))
	must(t, "Setup", err)
	if s.PollSeconds < 1 || s.PollSeconds > 50 {
		t.Errorf("setup: pollSeconds %d is outside 1–50", s.PollSeconds)
	}
	if s.MaxText < 1 {
		t.Errorf("setup: maxText %d must be positive", s.MaxText)
	}
	for _, u := range s.AllowedUsers {
		if u <= 0 {
			t.Errorf("setup: allowed user id %d is not a user id", u)
		}
	}
	if !live {
		return
	}
	must(t, "Test", c.Test(ctx(t)))
	ups, err := c.Poll(ctx(t), abi.ChatPollRequest{Offset: 0, WaitSeconds: 0, Limit: 10})
	must(t, "Poll", err)
	checkUpdates(t, ups)
}

var updateTypes = map[string]bool{abi.UpdateMessage: true, abi.UpdateEdited: true, abi.UpdateButton: true, abi.UpdateOther: true}

func checkUpdates(t T, ups []abi.ChatUpdate) {
	t.Helper()
	for i, u := range ups {
		if !updateTypes[u.Type] {
			t.Errorf("update %d: unknown type %q", u.ID, u.Type)
		}
		if i > 0 && u.ID <= ups[i-1].ID {
			t.Errorf("update ids must increase: %d after %d", u.ID, ups[i-1].ID)
		}
	}
}
