// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

type stubBot struct {
	setup   abi.ChatSetup
	updates []abi.ChatUpdate
	testErr error
	asked   *abi.ChatPollRequest
}

func (b stubBot) Test(context.Context) error                   { return b.testErr }
func (b stubBot) Setup(context.Context) (abi.ChatSetup, error) { return b.setup, nil }
func (b stubBot) Poll(_ context.Context, r abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	if b.asked != nil {
		*b.asked = r
	}
	return b.updates, nil
}
func (b stubBot) Send(context.Context, abi.ChatSendRequest) (int64, error) { return 1, nil }
func (b stubBot) Answer(context.Context, abi.ChatAnswerRequest) error      { return nil }
func (b stubBot) Feedback(context.Context, abi.ChatFeedbackRequest) error  { return nil }

func TestChatbotSuite(t *testing.T) {
	good := stubBot{setup: abi.ChatSetup{PollSeconds: 25, MaxText: 4096, AllowedUsers: []int64{1}},
		updates: []abi.ChatUpdate{{ID: 1, Type: abi.UpdateMessage}, {ID: 2, Type: abi.UpdateButton}}}
	if c := Run("ok", func(t T) { Chatbot(t, good, true) }); !c.Passed {
		t.Fatal(c.Problems)
	}
	bad := stubBot{setup: abi.ChatSetup{PollSeconds: 0, MaxText: 0, AllowedUsers: []int64{-3}},
		updates: []abi.ChatUpdate{{ID: 5, Type: "weird"}, {ID: 5, Type: abi.UpdateOther}}}
	c := Run("bad", func(t T) { Chatbot(t, bad, true) })
	got := strings.Join(c.Problems, "\n")
	for _, want := range []string{"pollSeconds 0", "maxText 0", "-3 is not a user id", `unknown type "weird"`, "must increase"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	offline := bad
	offline.updates = nil
	if c := Run("offline", func(t T) { Chatbot(t, offline, false) }); len(c.Problems) != 3 {
		t.Fatal(c.Problems)
	}
	failing := good
	failing.testErr = errors.New("401")
	if c := Run("auth", func(t T) { Chatbot(t, failing, true) }); c.Passed || !strings.Contains(c.Problems[0], "Test: 401") {
		t.Fatal(c.Problems)
	}
	big := good
	big.setup.PollSeconds = 51
	if c := Run("wait", func(t T) { Chatbot(t, big, false) }); c.Passed {
		t.Fatal("a 51 s wait passed")
	}
}

func TestChatbotSuiteBoundaries(t *testing.T) {
	var asked abi.ChatPollRequest
	edge := stubBot{setup: abi.ChatSetup{PollSeconds: 50, MaxText: 1, AllowedUsers: []int64{1}}, asked: &asked}
	if c := Run("edge", func(t T) { Chatbot(t, edge, true) }); !c.Passed {
		t.Fatal(c.Problems)
	}
	if asked.Offset != 0 || asked.WaitSeconds != 0 {
		t.Fatalf("the live poll must not wait: %+v", asked)
	}
	low := stubBot{setup: abi.ChatSetup{PollSeconds: 1, MaxText: 1, AllowedUsers: []int64{0}}}
	if c := Run("zero user", func(t T) { Chatbot(t, low, false) }); len(c.Problems) != 1 || !strings.Contains(c.Problems[0], "0 is not a user id") {
		t.Fatal(c.Problems)
	}
	back := stubBot{setup: edge.setup, updates: []abi.ChatUpdate{{ID: 7, Type: abi.UpdateMessage}, {ID: 5, Type: abi.UpdateMessage}}}
	if c := Run("order", func(t T) { Chatbot(t, back, true) }); len(c.Problems) != 1 || c.Problems[0] != "update ids must increase: 5 after 7" {
		t.Fatal(c.Problems)
	}
}
