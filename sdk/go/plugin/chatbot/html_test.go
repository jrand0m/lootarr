// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chatbot

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugintest"
)

func msg(lines ...[]abi.ChatSpan) abi.ChatMessage { return abi.ChatMessage{Lines: lines} }

func TestHTMLEscapesEveryTextAndOnlyEmitsItsOwnTags(t *testing.T) {
	m := msg(
		[]abi.ChatSpan{{Text: "Dune <b>&</b> \"x\"", Style: abi.StyleBold}, {Text: " 50%"}},
		[]abi.ChatSpan{{Text: "<a href=x>y</a>", Style: abi.StyleItalic}, {Text: "<script>", Style: abi.StyleCode}},
		[]abi.ChatSpan{{Text: "odd", Style: "<u>"}},
	)
	got, cut := HTML(m, 4096)
	want := "<b>Dune &lt;b&gt;&amp;&lt;/b&gt; &quot;x&quot;</b> 50%\n<i>&lt;a href=x&gt;y&lt;/a&gt;</i><code>&lt;script&gt;</code>\nodd"
	if got != want || cut != 0 {
		t.Fatalf("got %q cut %d", got, cut)
	}
}

func TestHTMLCutsWholeLinesToTheLimit(t *testing.T) {
	m := msg([]abi.ChatSpan{{Text: "first"}}, []abi.ChatSpan{{Text: strings.Repeat("x", 30)}}, []abi.ChatSpan{{Text: "third"}})
	got, cut := HTML(m, 30)
	if got != "first\n… and 2 more" || cut != 2 {
		t.Fatalf("got %q cut %d", got, cut)
	}
	if got, cut := HTML(msg([]abi.ChatSpan{{Text: strings.Repeat("y", 50)}}), 20); len([]rune(got)) > 20 || cut != 1 {
		t.Fatalf("one long line: %q %d", got, cut)
	}
}

func TestHTMLCountsVisibleCharacters(t *testing.T) {
	// "&" is one visible character even though it is sent as "&amp;".
	m := msg([]abi.ChatSpan{{Text: strings.Repeat("&", 10), Style: abi.StyleBold}})
	if got, cut := HTML(m, 10); cut != 0 || got != "<b>"+strings.Repeat("&amp;", 10)+"</b>" {
		t.Fatalf("got %q cut %d", got, cut)
	}
}

func TestHTMLEmptyMessageIsAPlaceholder(t *testing.T) {
	if got, _ := HTML(abi.ChatMessage{}, 100); got != "…" {
		t.Fatalf("got %q", got)
	}
}

func lines(n int, text string) abi.ChatMessage {
	var m abi.ChatMessage
	for i := 0; i < n; i++ {
		m.Lines = append(m.Lines, []abi.ChatSpan{{Text: text}})
	}
	return m
}

func TestHTMLKeepsLinesUpToAnExactFit(t *testing.T) {
	long := strings.Repeat("a", 8) // three of them need 26 characters
	// one line, a newline and "… and 2 more" are exactly 21 characters
	if got, cut := HTML(lines(3, long), 21); got != long+"\n… and 2 more" || cut != 2 {
		t.Fatalf("%q %d", got, cut)
	}
	// with one character less the more line no longer fits: the first line ends with "…"
	if got, cut := HTML(lines(3, long), 20); got != long+"…" || cut != 3 {
		t.Fatalf("%q %d", got, cut)
	}
	// four lines and "… and 2 more" fill 48 exactly; the count's digits matter
	if got, cut := HTML(lines(6, long), 48); cut != 2 || !strings.HasSuffix(got, "… and 2 more") {
		t.Fatalf("%q %d", got, cut)
	}
	if _, cut := HTML(abi.ChatMessage{}, 10); cut != 0 {
		t.Fatal("nothing was cut from an empty message")
	}
}

func TestHTMLCutsInsideAndBetweenSpans(t *testing.T) {
	if got, _ := HTML(msg([]abi.ChatSpan{{Text: "long text"}}), 1); got != "…" {
		t.Fatalf("limit 1: %q", got)
	}
	exact := msg([]abi.ChatSpan{{Text: "abcd", Style: abi.StyleBold}, {Text: "zz", Style: abi.StyleBold}})
	if got, _ := HTML(exact, 5); got != "<b>abcd</b>…" {
		t.Fatalf("a span that fills the room ends the text: %q", got)
	}
	room := msg([]abi.ChatSpan{{Text: "abc", Style: abi.StyleBold}, {Text: "zzz", Style: abi.StyleBold}})
	if got, _ := HTML(room, 5); got != "<b>abc</b><b>z</b>…" {
		t.Fatalf("one character of room is used: %q", got)
	}
}

// serveBot is a minimal bot for checking what Serve registers.
type serveBot struct{}

func (serveBot) Setup() (abi.ChatSetup, error)                      { return abi.ChatSetup{PollSeconds: 3}, nil }
func (serveBot) Poll(abi.ChatPollRequest) ([]abi.ChatUpdate, error) { return nil, nil }
func (serveBot) Send(abi.ChatSendRequest) (int64, error)            { return 9, nil }
func (serveBot) Answer(abi.ChatAnswerRequest) error                 { return nil }
func (serveBot) Test() error                                        { return nil }

type actingBot struct{ serveBot }

func (actingBot) Action(id string, _ map[string]any) (string, string) {
	return abi.OutcomeOK, "did " + id
}

func TestServeRegistersTheKindAndOptionalActions(t *testing.T) {
	h := plugintest.New(plugintest.Host{})
	Serve(serveBot{})
	caps, _ := h.Capabilities()
	if caps.Kind != abi.KindChatbot || strings.Join(caps.Ops, ",") != "chat_answer,chat_poll,chat_send,chat_setup,test" {
		t.Fatalf("%+v", caps)
	}
	var polled abi.ChatPollResponse
	if err := h.Call(abi.OpChatPoll, abi.ChatPollRequest{}, &polled); err != nil || polled.Updates == nil {
		t.Fatalf("no updates are an empty list: %+v %v", polled, err)
	}
	var sent abi.ChatSendResponse
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{}, &sent); err != nil || sent.MessageID != 9 {
		t.Fatal(sent, err)
	}
	Serve(actingBot{})
	var res abi.ActionResult
	if err := h.Call(abi.OpAction, abi.ActionRequest{ID: "x"}, &res); err != nil || res.Text != "did x" {
		t.Fatal(res, err)
	}
	if e := RetryLater(1500, "wait"); e.(*abi.Error).RetryAfterMs != 1500 || e.(*abi.Error).Class != abi.ClassRateLimited {
		t.Fatal(e)
	}
}

type feedingBot struct {
	serveBot
	got *[]abi.ChatFeedbackRequest
}

func (b feedingBot) Feedback(r abi.ChatFeedbackRequest) error {
	*b.got = append(*b.got, r)
	return nil
}

func TestServeAnswersFeedbackOnlyForABotThatGivesIt(t *testing.T) {
	h := plugintest.New(plugintest.Host{})
	Serve(serveBot{})
	err := h.Call(abi.OpChatFeedback, abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 1}, nil)
	if e, ok := err.(*abi.Error); !ok || e.Class != abi.ClassUnsupported {
		t.Fatalf("a bot without feedback answers unsupported: %v", err)
	}
	var got []abi.ChatFeedbackRequest
	Serve(feedingBot{got: &got})
	caps, _ := h.Capabilities()
	if !strings.Contains(strings.Join(caps.Ops, ","), abi.OpChatFeedback) {
		t.Fatalf("%+v", caps.Ops)
	}
	want := abi.ChatFeedbackRequest{State: abi.FeedbackWorking, ChatID: 4, MessageID: 5, Buttons: [][]abi.ChatButton{{{Label: "x", Data: "d"}}}}
	if err := h.Call(abi.OpChatFeedback, want, nil); err != nil || len(got) != 1 || got[0].MessageID != 5 || got[0].Buttons[0][0].Data != "d" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestHTMLLinksOnlyToSafeAddresses(t *testing.T) {
	m := msg([]abi.ChatSpan{{Text: "Dune"}, {Text: " · "}, {Text: "IMDb <1>", Style: abi.StyleLink, URL: "https://www.imdb.com/title/tt1/?a=1&b=\"x\""}},
		[]abi.ChatSpan{{Text: "bad", Style: abi.StyleLink, URL: "javascript:alert(1)"}, {Text: "none", Style: abi.StyleLink}})
	got, _ := HTML(m, 4096)
	want := "Dune · <a href=\"https://www.imdb.com/title/tt1/?a=1&amp;b=&quot;x&quot;\">IMDb &lt;1&gt;</a>\nbadnone"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestSafeURL(t *testing.T) {
	for u, want := range map[string]bool{
		"https://musicbrainz.org/artist/x": true, "http://example.org/": false, "javascript:alert(1)": false, "https:///x": false,
		"https://ex ample.org/": false, "https://example.org/\n": false, "": false, "https://example.org/" + strings.Repeat("x", 2048): false,
		"tg://user?id=1": false, "https://user@example.org/": false, "https://example.org/a b": false, "https://example.org/a\x7f": false,
		"https://example.org/" + strings.Repeat("x", maxURL-20): true, "https://example.org/" + strings.Repeat("x", maxURL-19): false,
	} {
		if got := SafeURL(u); got != want {
			t.Errorf("%q: %v, want %v", u, got, want)
		}
	}
}
