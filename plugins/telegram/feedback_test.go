// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"testing"

	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
)

func feedback(t *testing.T, h interface {
	Call(op string, req, resp any) error
}, r abi.ChatFeedbackRequest) error {
	t.Helper()
	return h.Call(abi.OpChatFeedback, r, nil)
}

// shown sends a text message with one button and returns its id.
func shown(t *testing.T, h interface {
	Call(op string, req, resp any) error
}) int64 {
	t.Helper()
	var r abi.ChatSendResponse
	msg := abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: "Dune"}}}, Buttons: [][]abi.ChatButton{{{Label: "Open", Data: "t:a"}, {Label: "↗", URL: "https://www.imdb.com/"}}}}
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, Message: msg}, &r); err != nil {
		t.Fatal(err)
	}
	return r.MessageID
}

var busy = [][]abi.ChatButton{{{Label: "⏳", Data: "busy"}}}

func TestAReceivedPressIsAnsweredWithItsNotice(t *testing.T) {
	fake, h := start(t, nil)
	if err := feedback(t, h, abi.ChatFeedbackRequest{State: abi.FeedbackReceived, ChatID: 5, ButtonID: "cb7", Text: "⏳"}); err != nil {
		t.Fatal(err)
	}
	if a := fake.Answers(); len(a) != 1 || a[0].ID != "cb7" || a[0].Text != "⏳" {
		t.Fatalf("%+v", a)
	}
	if len(fake.Actions()) != 0 {
		t.Fatal("a press's receipt is its answer")
	}
}

func TestAReceivedCommandAndWorkShowTyping(t *testing.T) {
	fake, h := start(t, nil)
	for _, s := range []string{abi.FeedbackReceived, abi.FeedbackWorking} {
		if err := feedback(t, h, abi.ChatFeedbackRequest{State: s, ChatID: 5}); err != nil {
			t.Fatal(err)
		}
	}
	if a := fake.Actions(); len(a) != 2 || a[0] != (fakebot.Action{ChatID: 5, Action: "typing"}) || a[1] != a[0] {
		t.Fatalf("%+v", a)
	}
	if len(fake.Sent()) != 0 || len(fake.Answers()) != 0 {
		t.Fatal("typing only")
	}
}

func TestWorkOnAPressedMessageMakesItsKeyboardBusyAndDoneRestoresIt(t *testing.T) {
	fake, h := start(t, nil)
	id := shown(t, h)
	if err := feedback(t, h, abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 5, MessageID: id, Buttons: busy}); err != nil {
		t.Fatal(err)
	}
	m, _ := fake.Live(5, id)
	if len(m.Buttons) != 1 || m.Buttons[0][0].Data != "busy" || m.Buttons[0][0].Text != "⏳" || m.Text != "Dune" {
		t.Fatalf("only the keyboard changes: %+v", m)
	}
	if len(fake.Actions()) != 1 {
		t.Fatal("working also shows typing")
	}
	own := [][]abi.ChatButton{{{Label: "Open", Data: "t:a"}, {Label: "↗", URL: "https://www.imdb.com/"}}}
	for _, s := range []string{abi.FeedbackDone, abi.FeedbackFailed} {
		if err := feedback(t, h, abi.ChatFeedbackRequest{State: s, ChatID: 5, MessageID: id, Buttons: own}); err != nil {
			t.Fatalf("%s: %v (an unchanged keyboard is fine)", s, err)
		}
	}
	m, _ = fake.Live(5, id)
	if len(m.Buttons[0]) != 2 || m.Buttons[0][1].URL != "https://www.imdb.com/" {
		t.Fatalf("%+v", m.Buttons)
	}
	if len(fake.Actions()) != 1 {
		t.Fatal("done and failed show no typing")
	}
}

func TestDoneWithoutAKeyboardChangesNothing(t *testing.T) {
	fake, h := start(t, nil)
	for _, s := range []string{abi.FeedbackDone, abi.FeedbackFailed} {
		if err := feedback(t, h, abi.ChatFeedbackRequest{State: s, ChatID: 5, MessageID: 3}); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.Sent()) != 0 || len(fake.Actions()) != 0 || len(fake.Answers()) != 0 {
		t.Fatal("nothing to do")
	}
}

func TestFeedbackFailuresAreClassified(t *testing.T) {
	_, h := start(t, nil)
	if err := feedback(t, h, abi.ChatFeedbackRequest{State: "dancing", ChatID: 5}); plugin.ClassOf(err) != abi.ClassParse {
		t.Fatalf("an unknown state: %v", err)
	}
	err := feedback(t, h, abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 5, MessageID: 999, Buttons: busy})
	if plugin.ClassOf(err) != abi.ClassNotFound {
		t.Fatalf("a gone message: %v", err)
	}
}

func TestAPressCarriesItsMessagesKeyboard(t *testing.T) {
	fake, h := start(t, nil)
	id := shown(t, h)
	fake.Button(5, id, "t:a")
	fake.Button(5, 404, "t:b")
	ups, err := poll(t, h, 0)
	if err != nil || len(ups) != 2 {
		t.Fatal(ups, err)
	}
	b := ups[0].Buttons
	if len(b) != 1 || len(b[0]) != 2 || b[0][0] != (abi.ChatButton{Label: "Open", Data: "t:a"}) || b[0][1] != (abi.ChatButton{Label: "↗", URL: "https://www.imdb.com/"}) {
		t.Fatalf("%+v", b)
	}
	if ups[1].Buttons != nil {
		t.Fatalf("a message without a keyboard reports none: %+v", ups[1].Buttons)
	}
}
