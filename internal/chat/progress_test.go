// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// progressSamples are the states a slow command or press shows.
func progressSamples() []sample {
	fixed := func(m func(marks.Family) abi.ChatMessage) renderFn {
		return func(_ *testing.T, f marks.Family) abi.ChatMessage { return m(f) }
	}
	return []sample{
		{typ: "progress", name: "placeholder", title: "A slow command · working", render: fixed(placeholder)},
		{typ: "progress", name: "busy-keyboard", title: "A slow press · its message while working", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			tools := &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": movies(3)}}}
			m := said(t, talk(t, f, tools), "/movie dune")
			m.Buttons = busyKeyboard(f)
			return m
		}},
		{typ: "progress", name: "timed-out", title: "Work stopped at its time budget", render: fixed(timedOut)},
		{typ: "progress", name: "failed", title: "Work that could not finish", render: fixed(unfinished)},
	}
}

func init() { sampleSets = append(sampleSets, progressSamples) }

func TestProgressMessagesSpeakInTheFamilysMarks(t *testing.T) {
	for _, f := range []marks.Family{marks.Emoji, marks.Text} {
		wait, failed := marks.Of(f, marks.OutcomeWaiting), marks.Of(f, marks.StatusFailed)
		if got := texts(placeholder(f)); len(got) != 1 || got[0] != wait {
			t.Fatalf("the placeholder is the mark alone: %q", got)
		}
		if k := busyKeyboard(f); len(k) != 1 || len(k[0]) != 1 || k[0][0].Label != wait || k[0][0].Data != busyData {
			t.Fatalf("%+v", k)
		}
		if got := texts(timedOut(f))[0]; got != failed+" This took too long and was stopped. Try again in a moment." {
			t.Fatal(got)
		}
		if got := texts(unfinished(f))[0]; got != failed+" This could not finish. Try again in a moment." {
			t.Fatal(got)
		}
	}
}
