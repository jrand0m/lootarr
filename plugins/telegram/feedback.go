// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"strings"

	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
)

// Feedback shows how an update is getting on: a received press is answered
// (its spinner stops, with the notice as a toast), a received or running
// command shows "typing", and a keyboard given with working, done or failed
// replaces the buttons of that message.
func (b bot) Feedback(r abi.ChatFeedbackRequest) error {
	switch r.State {
	case abi.FeedbackReceived:
		if r.ButtonID != "" {
			return b.Answer(abi.ChatAnswerRequest{ButtonID: r.ButtonID, Text: r.Text})
		}
		return typing(r.ChatID)
	case abi.FeedbackWorking:
		if err := typing(r.ChatID); err != nil {
			return err
		}
		return rekey(r)
	case abi.FeedbackDone, abi.FeedbackFailed:
		return rekey(r)
	}
	return plugin.Errorf(abi.ClassParse, "unknown feedback state %q", r.State)
}

func typing(chat int64) error {
	return call("POST", "sendChatAction", nil, map[string]any{"chat_id": chat, "action": "typing"}, nil)
}

// rekey shows r's keyboard on r's message, when both are given; a keyboard
// already shown is fine.
func rekey(r abi.ChatFeedbackRequest) error {
	keys := buttons(r.Buttons)
	if r.MessageID == 0 || keys == nil {
		return nil
	}
	err := call("POST", "editMessageReplyMarkup", nil, map[string]any{"chat_id": r.ChatID, "message_id": r.MessageID, "reply_markup": keys}, nil)
	if err != nil && strings.Contains(err.Error(), "message is not modified") {
		return nil
	}
	return err
}
