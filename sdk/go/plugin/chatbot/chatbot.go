// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package chatbot serves the chat-bot module kind: implement Bot and call
// Serve from init. lootarr runs the loop around the module (polling with
// backoff, the cursor, retries, the conversation); a Bot only fetches
// updates, sends messages and reports its settings. Render text with HTML
// (or Escape), never by concatenating lootarr's text into markup.
package chatbot

import (
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
)

// Bot is what a chat-bot module implements.
type Bot interface {
	// Setup reports the instance's settings the host needs.
	Setup() (abi.ChatSetup, error)
	// Poll makes one request for updates with ids from r.Offset on, waiting
	// up to r.WaitSeconds for the first one.
	Poll(r abi.ChatPollRequest) ([]abi.ChatUpdate, error)
	// Send sends or edits one message.
	Send(r abi.ChatSendRequest) (int64, error)
	// Answer acknowledges a button press.
	Answer(r abi.ChatAnswerRequest) error
	// Test checks the settings against the platform.
	Test() error
}

// Actioner is implemented by a Bot that answers its settings buttons: id
// is the action's id, values the form's non-secret values. It returns an
// outcome (abi.OutcomeOK, Warn or Fail) and a plain-text result.
type Actioner interface {
	Action(id string, values map[string]any) (outcome, text string)
}

// Feedbacker is implemented by a Bot that shows how an update is getting
// on (abi.ChatFeedbackRequest): it maps each state onto what its platform
// can show and ignores the rest. Without it the host acknowledges presses
// with Answer and shows nothing else.
type Feedbacker interface {
	Feedback(r abi.ChatFeedbackRequest) error
}

// Serve registers b as the module's chat bot (and its settings actions when
// it is an Actioner).
func Serve(b Bot) {
	if a, ok := b.(Actioner); ok {
		plugin.OnAction(a.Action)
	}
	if f, ok := b.(Feedbacker); ok {
		plugin.Op(abi.OpChatFeedback, func(r abi.ChatFeedbackRequest) (plugin.Empty, error) { return plugin.Empty{}, f.Feedback(r) })
	}
	plugin.SetKind(abi.KindChatbot)
	plugin.OnTest(b.Test)
	plugin.Op(abi.OpChatSetup, func(plugin.Empty) (abi.ChatSetup, error) { return b.Setup() })
	plugin.Op(abi.OpChatPoll, func(r abi.ChatPollRequest) (abi.ChatPollResponse, error) {
		u, err := b.Poll(r)
		if u == nil {
			u = []abi.ChatUpdate{}
		}
		return abi.ChatPollResponse{Updates: u}, err
	})
	plugin.Op(abi.OpChatAnswer, func(r abi.ChatAnswerRequest) (plugin.Empty, error) { return plugin.Empty{}, b.Answer(r) })
	plugin.Op(abi.OpChatSend, func(r abi.ChatSendRequest) (abi.ChatSendResponse, error) {
		id, err := b.Send(r)
		return abi.ChatSendResponse{MessageID: id}, err
	})
}

// RetryLater is a rate_limited error asking the host to wait ms milliseconds.
func RetryLater(ms int64, format string, a ...any) error {
	e := plugin.Errorf(abi.ClassRateLimited, format, a...).(*abi.Error)
	e.RetryAfterMs = ms
	return e
}
