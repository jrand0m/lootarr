// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin/chatbot"
)

// maxCaption is Telegram's limit of characters in a photo's caption.
const maxCaption = 1024

type keyboard struct {
	Inline [][]button `json:"inline_keyboard"`
}

type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data,omitempty"`
	URL  string `json:"url,omitempty"`
}

// neutral maps a keyboard Telegram shows back onto rows of buttons; nil
// when there is none.
func (k *keyboard) neutral() [][]abi.ChatButton {
	if k == nil || len(k.Inline) == 0 {
		return nil
	}
	rows := make([][]abi.ChatButton, 0, len(k.Inline))
	for _, row := range k.Inline {
		r := make([]abi.ChatButton, 0, len(row))
		for _, b := range row {
			r = append(r, abi.ChatButton{Label: b.Text, Data: b.Data, URL: b.URL})
		}
		rows = append(rows, r)
	}
	return rows
}

// buttons maps rows of buttons; a button needs data or a safe page to open,
// others are left out. Nil when no button is left.
func buttons(rows [][]abi.ChatButton) *keyboard {
	k := &keyboard{}
	for _, row := range rows {
		var r []button
		for _, b := range row {
			if out, ok := buttonOf(b); ok {
				r = append(r, out)
			}
		}
		if len(r) > 0 {
			k.Inline = append(k.Inline, r)
		}
	}
	if len(k.Inline) == 0 {
		return nil
	}
	return k
}

// buttonOf is a press button when b has data, else a page button when its
// page is safe to open.
func buttonOf(b abi.ChatButton) (button, bool) {
	if b.Data != "" {
		return button{Text: b.Label, Data: b.Data}, true
	}
	return button{Text: b.Label, URL: b.URL}, chatbot.SafeURL(b.URL)
}

// outgoing is one message as Telegram takes it.
type outgoing struct {
	chat, edit int64
	html       string
	keys       *keyboard
	photo      []byte
}

// Send sends or edits one message. A message with a picture is a photo
// with the lines as its caption. An edit stays in place when the message
// on screen is of the same kind (text, or photo); a kept picture changes
// only the caption and buttons. Telegram cannot turn text into a photo or
// back, so then the old message is deleted and the new one sent.
func (bot) Send(r abi.ChatSendRequest) (int64, error) {
	o := outgoing{chat: r.ChatID, edit: r.EditMessageID, keys: buttons(r.Message.Buttons)}
	limit := maxText
	if r.Message.Photo != nil {
		limit, o.photo = maxCaption, r.Message.Photo.Data
	}
	o.html, _ = chatbot.HTML(r.Message, limit)
	switch {
	case o.edit == 0:
		return o.send()
	case r.Message.Photo != nil && r.Message.Photo.Keep:
		return o.editCaption()
	}
	return o.editInPlace()
}

func (o outgoing) send() (int64, error) {
	if o.photo != nil {
		return o.post("sendPhoto", o.form(nil))
	}
	return o.post("sendMessage", o.textBody())
}

// editInPlace edits text as text and a photo by its media, replacing the
// message when the one on screen is the other kind.
func (o outgoing) editInPlace() (int64, error) {
	id, err := o.edited(o.editMethod())
	if !kindMismatch(err) {
		return id, err
	}
	_ = call("POST", "deleteMessage", nil, map[string]int64{"chat_id": o.chat, "message_id": o.edit}, nil) // gone already is fine
	o.edit = 0
	return o.send()
}

func (o outgoing) editMethod() (string, any) {
	if o.photo == nil {
		return "editMessageText", o.textBody()
	}
	m, _ := json.Marshal(map[string]string{"type": "photo", "media": "attach://photo", "caption": o.html, "parse_mode": "HTML"})
	return "editMessageMedia", o.form(map[string]string{"media": string(m)})
}

// editCaption edits a photo's caption and buttons; a message that turned
// out to be text (its picture could not be sent) is edited as text.
func (o outgoing) editCaption() (int64, error) {
	body := map[string]any{"chat_id": o.chat, "message_id": o.edit, "caption": o.html, "parse_mode": "HTML"}
	if o.keys != nil {
		body["reply_markup"] = o.keys
	}
	id, err := o.edited("editMessageCaption", body)
	if kindMismatch(err) {
		return o.edited("editMessageText", o.textBody())
	}
	return id, err
}

// edited runs an edit; an unchanged message is delivered as it is.
func (o outgoing) edited(method string, body any) (int64, error) {
	id, err := o.post(method, body)
	if err != nil && strings.Contains(err.Error(), "message is not modified") {
		return o.edit, nil
	}
	return id, err
}

// post runs a send or edit and returns the message's id (the edited one
// when Telegram answers without one).
func (o outgoing) post(method string, body any) (int64, error) {
	var sent struct {
		MessageID int64 `json:"message_id"`
	}
	err := call("POST", method, nil, body, &sent)
	if sent.MessageID == 0 {
		sent.MessageID = o.edit
	}
	return sent.MessageID, err
}

// kindMismatch reports Telegram refusing an edit because the message is
// of the other kind ("there is no text in the message to edit").
func kindMismatch(err error) bool {
	return err != nil && strings.Contains(err.Error(), "there is no ") && strings.Contains(err.Error(), "in the message to edit")
}

type textBody struct {
	ChatID      int64  `json:"chat_id"`
	MessageID   int64  `json:"message_id,omitempty"`
	Text        string `json:"text"`
	ParseMode   string `json:"parse_mode"`
	LinkPreview struct {
		Disabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
	ReplyMarkup *keyboard `json:"reply_markup,omitempty"`
}

func (o outgoing) textBody() textBody {
	b := textBody{ChatID: o.chat, MessageID: o.edit, Text: o.html, ParseMode: "HTML", ReplyMarkup: o.keys}
	b.LinkPreview.Disabled = true
	return b
}

// form is a multipart body uploading the picture with the given fields.
type form struct {
	body        []byte
	contentType string
}

func (o outgoing) form(extra map[string]string) form {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fields := map[string]string{"chat_id": strconv.FormatInt(o.chat, 10), "caption": o.html, "parse_mode": "HTML"}
	if o.edit != 0 {
		fields["message_id"] = strconv.FormatInt(o.edit, 10)
	}
	if o.keys != nil {
		k, _ := json.Marshal(o.keys)
		fields["reply_markup"] = string(k)
	}
	for k, v := range extra {
		fields[k] = v
	}
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	part, _ := w.CreateFormFile("photo", "picture.jpg")
	_, _ = part.Write(o.photo)
	_ = w.Close()
	return form{body: buf.Bytes(), contentType: w.FormDataContentType()}
}
