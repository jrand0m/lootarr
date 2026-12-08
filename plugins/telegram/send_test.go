// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugintest"
)

func send(t *testing.T, h *plugintest.Harness, r abi.ChatSendRequest) int64 {
	t.Helper()
	var out abi.ChatSendResponse
	if err := h.Call(abi.OpChatSend, r, &out); err != nil {
		t.Fatalf("send %+v: %v", r, err)
	}
	return out.MessageID
}

func view(text string, photo *abi.ChatPhoto) abi.ChatMessage {
	return abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: text, Style: abi.StyleBold}}, {{Text: "IMDb", Style: abi.StyleLink, URL: "https://www.imdb.com/title/tt1/"}}},
		Buttons: [][]abi.ChatButton{{{Label: "Download", Data: "t:a"}, {Label: "↗", URL: "https://www.imdb.com/title/tt1/"}}}, Photo: photo}
}

func jpeg() *abi.ChatPhoto { return &abi.ChatPhoto{Data: []byte("\xff\xd8jpeg")} }

func TestAPhotoMessageHasTheLinesAsItsCaptionAndLinkButtons(t *testing.T) {
	fake, h := start(t, nil)
	id := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("Dune <2021>", jpeg())})
	m, ok := fake.Live(5, id)
	if !ok || !m.HasPhoto || string(m.Photo) != "\xff\xd8jpeg" || m.ParseMode != "HTML" ||
		m.Text != "<b>Dune &lt;2021&gt;</b>\n<a href=\"https://www.imdb.com/title/tt1/\">IMDb</a>" {
		t.Fatalf("%+v", m)
	}
	if b := m.Buttons[0]; b[0].Data != "t:a" || b[0].URL != "" || b[1].URL != "https://www.imdb.com/title/tt1/" || b[1].Data != "" {
		t.Fatalf("%+v", b)
	}
}

func TestACaptionFitsTelegramsCaptionLimit(t *testing.T) {
	fake, h := start(t, nil)
	msg := view("x", jpeg())
	for range 40 {
		msg.Lines = append(msg.Lines, []abi.ChatSpan{{Text: strings.Repeat("y", 60)}})
	}
	m, _ := fake.Live(5, send(t, h, abi.ChatSendRequest{ChatID: 5, Message: msg}))
	if n := len([]rune(m.Text)); n > maxCaption+200 || !strings.Contains(m.Text, "more") {
		t.Fatalf("%d %q", n, m.Text[len(m.Text)-30:])
	}
	text := view("x", nil)
	text.Lines = msg.Lines
	if m, _ := fake.Live(5, send(t, h, abi.ChatSendRequest{ChatID: 5, Message: text})); strings.Contains(m.Text, "more") {
		t.Fatal("a text message has the longer limit")
	}
}

func TestEditsOfTheSameKindStayInPlace(t *testing.T) {
	fake, h := start(t, nil)
	id := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("one", jpeg())})
	if got := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: id, Message: view("two", jpeg())}); got != id {
		t.Fatalf("media edit moved the message: %d", got)
	}
	if got := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: id, Message: view("three", &abi.ChatPhoto{Keep: true})}); got != id {
		t.Fatalf("caption edit moved the message: %d", got)
	}
	sent := fake.Sent()
	if len(sent) != 3 || len(fake.Deleted()) != 0 || sent[1].Photo == nil || sent[2].Photo != nil || !strings.Contains(sent[2].Text, "three") ||
		len(sent[2].Buttons) != 1 {
		t.Fatalf("%+v", sent)
	}
	if got := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: id, Message: view("three", &abi.ChatPhoto{Keep: true})}); got != id {
		t.Fatal("an unchanged caption is delivered")
	}
}

func TestAChangeOfKindReplacesTheMessage(t *testing.T) {
	fake, h := start(t, nil)
	list := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("list", nil)})
	detail := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: list, Message: view("detail", jpeg())})
	if detail == list {
		t.Fatal("text cannot become a photo in place")
	}
	if _, ok := fake.Live(5, list); ok {
		t.Fatal("the list is still there")
	}
	if m, ok := fake.Live(5, detail); !ok || !m.HasPhoto || !strings.Contains(m.Text, "detail") {
		t.Fatalf("%+v", m)
	}
	back := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: detail, Message: view("list again", nil)})
	if m, ok := fake.Live(5, back); !ok || m.HasPhoto || back == detail {
		t.Fatalf("%+v", m)
	}
	if d := fake.Deleted(); len(d) != 2 || d[0] != [2]int64{5, list} || d[1] != [2]int64{5, detail} {
		t.Fatalf("%v", d)
	}
}

func TestAKeptPictureOnATextMessageEditsTheText(t *testing.T) {
	fake, h := start(t, nil)
	id := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("picture failed", nil)})
	if got := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: id, Message: view("toggled", &abi.ChatPhoto{Keep: true})}); got != id {
		t.Fatal(got)
	}
	if m, _ := fake.Live(5, id); m.HasPhoto || !strings.Contains(m.Text, "toggled") {
		t.Fatalf("%+v", m)
	}
}

func TestAReplacementSendsEvenWhenTheOldMessageCannotBeDeleted(t *testing.T) {
	fake, h := start(t, nil)
	list := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("list", nil)})
	fake.Fail(fakebot.Fault{Method: "deleteMessage", Status: 400})
	if detail := send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: list, Message: view("detail", jpeg())}); detail == list {
		t.Fatal(detail)
	}
	fake.Fail(fakebot.Fault{Method: "sendPhoto", Status: 502})
	var out abi.ChatSendResponse
	err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, EditMessageID: list, Message: view("again", jpeg())}, &out)
	if plugin.ClassOf(err) != abi.ClassServerError {
		t.Fatalf("a failed send fails the replacement, to be retried: %v", err)
	}
}

func TestButtonsWithoutASafeTargetAreLeftOut(t *testing.T) {
	k := buttons([][]abi.ChatButton{{{Label: "a", Data: "t:1"}, {Label: "b", URL: "javascript:x"}, {Label: "c"}}, {{Label: "d", URL: "http://x"}}})
	if len(k.Inline) != 1 || len(k.Inline[0]) != 1 || k.Inline[0][0].Data != "t:1" {
		t.Fatalf("%+v", k)
	}
}

func TestACaptionEditWithoutButtonsSendsNoKeyboard(t *testing.T) {
	fake, h := start(t, nil)
	id := send(t, h, abi.ChatSendRequest{ChatID: 5, Message: view("one", jpeg())})
	plain := abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: "done"}}}, Photo: &abi.ChatPhoto{Keep: true}}
	send(t, h, abi.ChatSendRequest{ChatID: 5, EditMessageID: id, Message: plain})
	if m, _ := fake.Live(5, id); m.Text != "done" || len(m.Buttons) != 0 {
		t.Fatalf("%+v", m)
	}
}
