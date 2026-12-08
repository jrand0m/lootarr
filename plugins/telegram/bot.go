// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"cmp"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugin/chatbot"
)

// maxText is Telegram's limit of characters in one message.
const maxText = 4096

type bot struct{}

// apiResponse is the Bot API's answer envelope.
type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (bot) Setup() (abi.ChatSetup, error) {
	values, err := plugin.Settings()
	if err != nil {
		return abi.ChatSetup{}, err
	}
	return abi.ChatSetup{PollSeconds: positive(values[keyPollSeconds], 25), MaxText: maxText,
		CommandsPerMinute: positive(values[keyCommandsPerMinute], 20), AllowedUsers: userIDs(values[keyAllowedUsers]),
		Notify: notifyGroups(values)}, nil
}

// positive reads a whole-number setting, def when it is unset or not positive.
func positive(v any, def int) int {
	if n, ok := v.(float64); ok && n > 0 {
		return int(n)
	}
	return def
}

// userIDs reads the allowed user ids, skipping anything not a positive id.
func userIDs(v any) []int64 {
	var out []int64
	list, _ := v.([]any)
	for _, x := range list {
		if n := positive(x, 0); n > 0 {
			out = append(out, int64(n))
		}
	}
	return out
}

// notifyGroups are the notification groups switched on, in a fixed order.
func notifyGroups(values map[string]any) []string {
	var out []string
	for _, n := range notifyKeys {
		if on, _ := values[n.key].(bool); on {
			out = append(out, n.group)
		}
	}
	return out
}

func (bot) Test() error {
	var me struct {
		Username string `json:"username"`
	}
	return call("GET", "getMe", nil, nil, &me)
}

// Action answers the settings buttons; pairing is answered by lootarr for a
// saved instance, so here it only explains that.
func (bot) Action(id string, _ map[string]any) (string, string) {
	if id != "test" {
		return abi.OutcomeFail, "Save the instance first; pairing works with a running bot."
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := call("GET", "getMe", nil, nil, &me); err != nil {
		return abi.OutcomeFail, "Telegram did not accept the bot: " + err.Error()
	}
	return abi.OutcomeOK, "Connected as @" + me.Username + "."
}

// update is the part of a Bot API update lootarr reads.
type update struct {
	ID            int64       `json:"update_id"`
	Message       *tgMessage  `json:"message"`
	EditedMessage *tgMessage  `json:"edited_message"`
	CallbackQuery *tgCallback `json:"callback_query"`
}

type tgMessage struct {
	MessageID int64 `json:"message_id"`
	From      *struct {
		ID int64 `json:"id"`
	} `json:"from"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text string `json:"text"`
}

type tgCallback struct {
	ID   string `json:"id"`
	From struct {
		ID int64 `json:"id"`
	} `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

func (bot) Poll(r abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	q := url.Values{"offset": {strconv.FormatInt(r.Offset, 10)}, "timeout": {strconv.Itoa(r.WaitSeconds)},
		"allowed_updates": {`["message","edited_message","callback_query"]`}}
	if r.Limit > 0 {
		q.Set("limit", strconv.Itoa(r.Limit))
	}
	var raw []update
	if err := call("GET", "getUpdates", q, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]abi.ChatUpdate, 0, len(raw))
	for _, u := range raw {
		out = append(out, convert(u))
	}
	return out, nil
}

// convert maps one Bot API update onto the neutral model.
func convert(u update) abi.ChatUpdate {
	switch {
	case u.Message != nil:
		return fromMessage(u.ID, abi.UpdateMessage, u.Message)
	case u.EditedMessage != nil:
		return fromMessage(u.ID, abi.UpdateEdited, u.EditedMessage)
	case u.CallbackQuery != nil:
		c := u.CallbackQuery
		out := abi.ChatUpdate{ID: u.ID, Type: abi.UpdateButton, UserID: c.From.ID, ButtonID: c.ID, Data: c.Data}
		if c.Message != nil {
			out.ChatID, out.MessageID = c.Message.Chat.ID, c.Message.MessageID
		}
		return out
	}
	return abi.ChatUpdate{ID: u.ID, Type: abi.UpdateOther}
}

func fromMessage(id int64, typ string, m *tgMessage) abi.ChatUpdate {
	out := abi.ChatUpdate{ID: id, Type: typ, ChatID: m.Chat.ID, MessageID: m.MessageID, Text: m.Text}
	if m.From != nil {
		out.UserID = m.From.ID
	}
	return out
}

type sendBody struct {
	ChatID      int64  `json:"chat_id"`
	MessageID   int64  `json:"message_id,omitempty"`
	Text        string `json:"text"`
	ParseMode   string `json:"parse_mode"`
	LinkPreview struct {
		Disabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
	ReplyMarkup *keyboard `json:"reply_markup,omitempty"`
}

type keyboard struct {
	Inline [][]button `json:"inline_keyboard"`
}

type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

func (bot) Send(r abi.ChatSendRequest) (int64, error) {
	text, _ := chatbot.HTML(r.Message, maxText)
	body := sendBody{ChatID: r.ChatID, MessageID: r.EditMessageID, Text: text, ParseMode: "HTML", ReplyMarkup: buttons(r.Message.Buttons)}
	body.LinkPreview.Disabled = true
	method := "sendMessage"
	if r.EditMessageID != 0 {
		method = "editMessageText"
	}
	var sent struct {
		MessageID int64 `json:"message_id"`
	}
	err := call("POST", method, nil, body, &sent)
	if err != nil && r.EditMessageID != 0 && strings.Contains(err.Error(), "message is not modified") {
		return r.EditMessageID, nil // the message already reads like this
	}
	if sent.MessageID == 0 {
		sent.MessageID = r.EditMessageID
	}
	return sent.MessageID, err
}

func (bot) Answer(r abi.ChatAnswerRequest) error {
	body := map[string]any{"callback_query_id": r.ButtonID}
	if r.Text != "" {
		body["text"] = r.Text
	}
	return call("POST", "answerCallbackQuery", nil, body, nil)
}

// buttons maps rows of buttons; nil when there are none.
func buttons(rows [][]abi.ChatButton) *keyboard {
	if len(rows) == 0 {
		return nil
	}
	k := &keyboard{}
	for _, row := range rows {
		var r []button
		for _, b := range row {
			r = append(r, button{Text: b.Label, Data: b.Data})
		}
		k.Inline = append(k.Inline, r)
	}
	return k
}

// call runs one Bot API method and decodes its result into out. The token
// is only ever part of the request URL, never of an error.
func call(method, name string, query url.Values, body, out any) error {
	req, err := request(method, name, query, body)
	if err != nil {
		return err
	}
	resp, err := plugin.Do(req)
	if err != nil {
		return err
	}
	return decodeAnswer(name, resp, out)
}

// request builds a Bot API request for the instance's token and address.
func request(method, name string, query url.Values, body any) (plugin.Request, error) {
	token, err := plugin.Secret(keyToken)
	if err != nil {
		return plugin.Request{}, err
	}
	if token == "" {
		return plugin.Request{}, plugin.Errorf(abi.ClassConfig, "the bot token is not set")
	}
	base := cmp.Or(strings.TrimRight(plugin.SettingString(keyAPIURL), "/"), defaultAPI)
	req := plugin.Request{Method: method, URL: base + "/bot" + token + "/" + name, Headers: map[string][]string{"Accept": {"application/json"}}}
	if q := query.Encode(); q != "" {
		req.URL += "?" + q
	}
	if body != nil {
		req.Body, _ = json.Marshal(body)
		req.Headers["Content-Type"] = []string{"application/json"}
	}
	return req, nil
}

// decodeAnswer reads the Bot API's envelope into out or a classified error.
func decodeAnswer(name string, resp plugin.Response, out any) error {
	var env apiResponse
	if json.Unmarshal(resp.Body, &env) != nil {
		return unreadable(name, resp.Status)
	}
	if !env.OK {
		return apiError(cmp.Or(env.ErrorCode, resp.Status), env)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(env.Result, out); err != nil {
		return plugin.Errorf(abi.ClassParse, "%s: unexpected result: %v", name, err)
	}
	return nil
}

// unreadable classifies an answer whose body is not the API's envelope (a
// proxy's error page, say): overload and rate limits stay retryable.
func unreadable(name string, status int) error {
	if status >= 500 || status == 429 {
		return apiError(status, apiResponse{Description: "HTTP " + strconv.Itoa(status)})
	}
	return plugin.Errorf(abi.ClassParse, "%s: the Bot API answered HTTP %d with no readable body", name, status)
}

// apiError classifies a Bot API failure.
func apiError(code int, env apiResponse) error {
	desc := env.Description
	switch {
	case code == 401 || code == 404:
		return plugin.Errorf(abi.ClassAuth, "Telegram rejected the bot token (%d %s)", code, desc)
	case code == 409:
		return plugin.Errorf(abi.ClassConfig, "another program is reading this bot's updates, or a webhook is set (%s)", desc)
	case code == 429:
		secs := max(env.Parameters.RetryAfter, 1)
		return chatbot.RetryLater(int64(secs)*1000, "Telegram asks to wait %d s", secs)
	case code >= 500:
		return plugin.Errorf(abi.ClassServerError, "Telegram is having trouble (%d %s)", code, desc)
	case code == 400 && (strings.Contains(desc, "message to edit not found") || strings.Contains(desc, "message can't be edited")):
		return plugin.NotFound("the message to edit")
	}
	return plugin.Errorf(abi.ClassParse, "Telegram refused the request (%d %s)", code, desc)
}
