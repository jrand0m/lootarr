// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The messages that say how an update is getting on: the waiting mark
// alone while work runs, and a failure line when it ends without a result.

// busyData is the data of the one button a busy message shows; pressing it
// does nothing.
const busyData = "busy"

// placeholder stands in for a slow command's answer, which then edits it.
func placeholder(f marks.Family) abi.ChatMessage { return say(marks.Of(f, marks.OutcomeWaiting)) }

// busyKeyboard replaces a pressed message's buttons while its work runs.
func busyKeyboard(f marks.Family) [][]abi.ChatButton {
	return [][]abi.ChatButton{{{Label: marks.Of(f, marks.OutcomeWaiting), Data: busyData}}}
}

// timedOut answers work stopped at its time budget.
func timedOut(f marks.Family) abi.ChatMessage {
	return failedSay(f, "This took too long and was stopped. Try again in a moment.")
}

// unfinished answers work that failed.
func unfinished(f marks.Family) abi.ChatMessage {
	return failedSay(f, "This could not finish. Try again in a moment.")
}

func failedSay(f marks.Family, text string) abi.ChatMessage {
	return say(marks.Of(f, marks.StatusFailed) + " " + text)
}
