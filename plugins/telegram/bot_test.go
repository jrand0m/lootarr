// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugintest"
)

const token = "123456:TEST-ONLY-NOT-A-REAL-TOKEN"

func start(t *testing.T, settings map[string]any) (*fakebot.Server, *plugintest.Harness) {
	t.Helper()
	fake := fakebot.New(token)
	fake.MaxWait = 200 * time.Millisecond
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	s := map[string]any{keyAPIURL: srv.URL}
	for k, v := range settings {
		s[k] = v
	}
	h := plugintest.New(plugintest.Host{Settings: s, Secrets: map[string]string{keyToken: token}, Hosts: []string{"127.0.0.1"}})
	return fake, h
}

func poll(t *testing.T, h *plugintest.Harness, offset int64) ([]abi.ChatUpdate, error) {
	t.Helper()
	var r abi.ChatPollResponse
	err := h.Call(abi.OpChatPoll, abi.ChatPollRequest{Offset: offset, WaitSeconds: 1, Limit: 10}, &r)
	return r.Updates, err
}

func TestManifestPassesHostRules(t *testing.T) {
	b, err := manifest.JSON()
	if err != nil {
		t.Fatal(err)
	}
	m, err := wasm.ParseManifest(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.Permissions.HTTP.Hosts[0] != "api.telegram.org" || m.Permissions.Secrets[0] != keyToken || len(m.Settings.Actions) != 3 {
		t.Fatalf("%+v", m.Permissions)
	}
	caps, _ := plugintest.New(plugintest.Host{}).Capabilities()
	if caps.Kind != abi.KindChatbot || len(caps.Ops) != len(abi.ChatbotRequired)+2 { // + action, feedback
		t.Fatalf("%+v", caps)
	}
}

func TestSetupReadsTheSettings(t *testing.T) {
	_, h := start(t, map[string]any{keyAllowedUsers: []any{42.0, 7.0}, keyPollSeconds: 10.0, keyCommandsPerMinute: 5.0,
		keyNotifyGrab: true, keyNotifyHealth: true, keyNotifyImport: false, keyMarks: abi.MarksText})
	var s abi.ChatSetup
	if err := h.Call(abi.OpChatSetup, struct{}{}, &s); err != nil || s.PollSeconds != 10 || len(s.AllowedUsers) != 2 || s.AllowedUsers[0] != 42 ||
		s.MaxText != maxText || s.CommandsPerMinute != 5 || strings.Join(s.Notify, ",") != "grab,health" || s.Marks != abi.MarksText {
		t.Fatalf("%+v %v", s, err)
	}
	_, h = start(t, nil)
	s = abi.ChatSetup{}
	if err := h.Call(abi.OpChatSetup, struct{}{}, &s); err != nil || s.PollSeconds != 25 || len(s.AllowedUsers) != 0 || s.CommandsPerMinute != 20 || len(s.Notify) != 0 ||
		s.Marks != abi.MarksEmoji {
		t.Fatalf("defaults: %+v", s)
	}
}

func TestPollMapsMessagesEditsAndButtons(t *testing.T) {
	fake, h := start(t, nil)
	m := fake.Message(5, "/start")
	fake.Edited(5, "/status")
	fake.Button(5, 77, "t:abc")
	ups, err := poll(t, h, 0)
	if err != nil || len(ups) != 3 {
		t.Fatal(ups, err)
	}
	if u := ups[0]; u.ID != m || u.Type != abi.UpdateMessage || u.UserID != 5 || u.ChatID != 5 || u.Text != "/start" {
		t.Fatalf("%+v", u)
	}
	if ups[1].Type != abi.UpdateEdited {
		t.Fatalf("%+v", ups[1])
	}
	if u := ups[2]; u.Type != abi.UpdateButton || u.Data != "t:abc" || u.MessageID != 77 || u.ChatID != 5 || u.ButtonID == "" {
		t.Fatalf("%+v", u)
	}
	ups, err = poll(t, h, m+3) // confirms everything: the long poll waits and returns nothing
	if err != nil || len(ups) != 0 {
		t.Fatal(ups, err)
	}
	if p := fake.Polls(); p[len(p)-1] != m+3 {
		t.Fatal(p)
	}
	if u := convert(update{ID: 9}); u.Type != abi.UpdateOther || u.ID != 9 {
		t.Fatalf("%+v", u)
	}
}

func TestSendEscapesTextAndEditsInPlace(t *testing.T) {
	fake, h := start(t, nil)
	msg := abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: "<b>Dune</b> & co", Style: abi.StyleBold}}},
		Buttons: [][]abi.ChatButton{{{Label: "Refresh", Data: "t:1"}}}}
	var r abi.ChatSendResponse
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, Message: msg}, &r); err != nil || r.MessageID == 0 {
		t.Fatal(r, err)
	}
	sent := fake.Sent()
	if sent[0].Text != "<b>&lt;b&gt;Dune&lt;/b&gt; &amp; co</b>" || sent[0].ParseMode != "HTML" {
		t.Fatalf("%+v", sent[0])
	}
	var e abi.ChatSendResponse
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, EditMessageID: r.MessageID, Message: msg}, &e); err != nil || e.MessageID != r.MessageID {
		t.Fatalf("an unchanged edit is delivered: %v %v", e, err)
	}
	msg.Lines[0][0].Text = "changed"
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, EditMessageID: r.MessageID, Message: msg}, &e); err != nil || !fake.Sent()[1].Edited {
		t.Fatal(err)
	}
	err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, EditMessageID: 999, Message: msg}, &e)
	if plugin.ClassOf(err) != abi.ClassNotFound {
		t.Fatalf("a gone message is not_found: %v", err)
	}
	if b := buttons(nil); b != nil {
		t.Fatal("no buttons, no keyboard")
	}
}

func TestFailuresAreClassifiedWithoutTheToken(t *testing.T) {
	cases := []struct {
		fault fakebot.Fault
		class string
	}{
		{fakebot.Fault{Status: 500}, abi.ClassServerError},
		{fakebot.Fault{Status: 409}, abi.ClassConfig},
		{fakebot.Fault{Status: 403}, abi.ClassParse},
		{fakebot.Fault{Status: 400}, abi.ClassParse},
	}
	for _, c := range cases {
		fake, h := start(t, nil)
		fake.Fail(c.fault)
		_, err := poll(t, h, 0)
		if plugin.ClassOf(err) != c.class || strings.Contains(err.Error(), token) {
			t.Errorf("%d: %v", c.fault.Status, err)
		}
	}
	fake, h := start(t, nil)
	fake.Fail(fakebot.Fault{Status: 429, RetryAfter: 3})
	_, err := poll(t, h, 0)
	var ae *abi.Error
	if !errors.As(err, &ae) || ae.Class != abi.ClassRateLimited || ae.RetryAfterMs != 3000 {
		t.Fatalf("%v", err)
	}
	_, h = start(t, nil)
	h2 := plugintest.New(plugintest.Host{Settings: map[string]any{keyAPIURL: "http://127.0.0.1:1"}, Secrets: map[string]string{keyToken: "nope"}, Hosts: []string{"127.0.0.1"}})
	if err := h2.Call(abi.OpTest, struct{}{}, nil); plugin.ClassOf(err) != abi.ClassUnreachable {
		t.Fatalf("unreachable: %v", err) // the host strips request URLs (tested end to end)
	}
	_ = h
}

func TestRejectedTokenAndMissingToken(t *testing.T) {
	fake, _ := start(t, nil)
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()
	h := plugintest.New(plugintest.Host{Settings: map[string]any{keyAPIURL: srv.URL}, Secrets: map[string]string{keyToken: "999:WRONG"}, Hosts: []string{"127.0.0.1"}})
	err := h.Call(abi.OpTest, struct{}{}, nil)
	if plugin.ClassOf(err) != abi.ClassAuth || strings.Contains(err.Error(), "WRONG") {
		t.Fatalf("%v", err)
	}
	var res abi.ActionResult
	_ = h.Call(abi.OpAction, abi.ActionRequest{ID: "test"}, &res)
	if res.Outcome != abi.OutcomeFail || strings.Contains(res.Text, "WRONG") {
		t.Fatalf("%+v", res)
	}
	h = plugintest.New(plugintest.Host{Settings: map[string]any{keyAPIURL: srv.URL}, Secrets: map[string]string{keyToken: ""}, Hosts: []string{"127.0.0.1"}})
	if err := h.Call(abi.OpTest, struct{}{}, nil); plugin.ClassOf(err) != abi.ClassConfig {
		t.Fatalf("%v", err)
	}
}

func TestActions(t *testing.T) {
	_, h := start(t, nil)
	var res abi.ActionResult
	if err := h.Call(abi.OpAction, abi.ActionRequest{ID: "test"}, &res); err != nil || res.Outcome != abi.OutcomeOK || res.Text != "Connected as @fake_bot." {
		t.Fatalf("%+v %v", res, err)
	}
	if err := h.Call(abi.OpAction, abi.ActionRequest{ID: "pair"}, &res); err != nil || res.Outcome != abi.OutcomeFail || !strings.Contains(res.Text, "Save the instance") {
		t.Fatalf("%+v", res)
	}
}

func TestDroppedConnectionsAndSlowAnswersAreTransportErrors(t *testing.T) {
	fake, h := start(t, nil)
	fake.Fail(fakebot.Fault{Drop: true, Method: "sendMessage"})
	err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 1, Message: abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: "x"}}}}}, nil)
	if c := plugin.ClassOf(err); c != abi.ClassUnreachable && c != abi.ClassServerError {
		t.Fatalf("%v", err)
	}
}

func TestAnswerAcknowledgesAButtonPress(t *testing.T) {
	fake, h := start(t, nil)
	if err := h.Call(abi.OpChatAnswer, abi.ChatAnswerRequest{ButtonID: "cb1", Text: "Expired"}, nil); err != nil {
		t.Fatal(err)
	}
	if a := fake.Answers(); len(a) != 1 || a[0].ID != "cb1" || a[0].Text != "Expired" {
		t.Fatalf("%+v", a)
	}
	if err := h.Call(abi.OpChatAnswer, abi.ChatAnswerRequest{}, nil); plugin.ClassOf(err) != abi.ClassParse {
		t.Fatalf("an answer without an id: %v", err)
	}
}

func TestSettingsEdges(t *testing.T) {
	for in, want := range map[any]int{0.0: 9, -1.0: 9, 1.0: 1, "5": 9, nil: 9} {
		if got := positive(in, 9); got != want {
			t.Errorf("positive(%v) = %d", in, got)
		}
	}
	if ids := userIDs([]any{1.0, 0.0, "x", 2.0}); len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatal(ids)
	}
	if ids := userIDs("not a list"); ids != nil {
		t.Fatal(ids)
	}
	fields := map[string]abi.Field{}
	for _, f := range manifest.Settings.Fields {
		fields[f.Key] = f
	}
	for _, k := range []string{keyPollSeconds, keyCommandsPerMinute} {
		if f := fields[k]; f.Min == nil || *f.Min != 1 {
			t.Errorf("%s: min %v", k, f.Min)
		}
	}
	for _, k := range []string{keyNotifyGrab, keyNotifyImport, keyNotifyFailed, keyNotifyHealth} {
		if fields[k].Default != false {
			t.Errorf("%s defaults to %v: notifications are opt-in", k, fields[k].Default)
		}
	}
}

func TestPollSendsALimitOnlyWhenAsked(t *testing.T) {
	fake, h := start(t, nil)
	for _, limit := range []int{0, 1} {
		var r abi.ChatPollResponse
		if err := h.Call(abi.OpChatPoll, abi.ChatPollRequest{Offset: 3, Limit: limit}, &r); err != nil {
			t.Fatal(err)
		}
	}
	p := fake.PollParams()
	if p[0].Has("limit") || p[1].Get("limit") != "1" || p[0].Get("offset") != "3" || p[0].Get("timeout") != "0" {
		t.Fatalf("%v", p)
	}
}

func TestTheFirstMessageAndItsUnchangedEdit(t *testing.T) {
	fake, h := start(t, nil)
	msg := abi.ChatMessage{Lines: [][]abi.ChatSpan{{{Text: "same"}}}}
	var r abi.ChatSendResponse
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, Message: msg}, &r); err != nil || r.MessageID != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if !fake.Sent()[0].NoPreview {
		t.Fatal("links would show previews")
	}
	if err := h.Call(abi.OpChatSend, abi.ChatSendRequest{ChatID: 5, EditMessageID: 1, Message: msg}, &r); err != nil || r.MessageID != 1 {
		t.Fatalf("unchanged edit of message 1: %+v %v", r, err)
	}
}

func TestAnswersThatAreNotTheAPIsEnvelope(t *testing.T) {
	cases := []struct {
		status int
		body   string
		class  string
	}{
		{502, "<html>bad gateway</html>", abi.ClassServerError},
		{500, "oops", abi.ClassServerError},
		{499, "odd", abi.ClassParse},
		{429, "slow down", abi.ClassRateLimited},
		{200, "{not json", abi.ClassParse},
		{200, `{"ok":true,"result":"not a list"}`, abi.ClassParse},
		{429, `{"ok":false,"error_code":429,"description":"Too Many Requests"}`, abi.ClassRateLimited},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		h := plugintest.New(plugintest.Host{Settings: map[string]any{keyAPIURL: srv.URL}, Secrets: map[string]string{keyToken: token}, Hosts: []string{"127.0.0.1"}})
		var r abi.ChatPollResponse
		err := h.Call(abi.OpChatPoll, abi.ChatPollRequest{}, &r)
		var ae *abi.Error
		if !errors.As(err, &ae) || ae.Class != tc.class {
			t.Errorf("%d %q → %v", tc.status, tc.body, err)
		}
		if tc.class == abi.ClassRateLimited && ae.RetryAfterMs != 1000 {
			t.Errorf("a 429 without retry_after waits a second: %d", ae.RetryAfterMs)
		}
		srv.Close()
	}
}
