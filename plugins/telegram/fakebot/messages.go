// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fakebot

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
)

// outgoing is a send, edit or delete request, from JSON or a multipart form.
type outgoing struct {
	ChatID    int64  `json:"chat_id"`
	MessageID int64  `json:"message_id"`
	Text      string `json:"text"`
	Caption   string `json:"caption"`
	ParseMode string `json:"parse_mode"`
	Markup    struct {
		Inline [][]Button `json:"inline_keyboard"`
	} `json:"reply_markup"`
	Preview struct {
		Disabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
	photo []byte
}

// media is editMessageMedia's media field.
type media struct {
	Type      string `json:"type"`
	Media     string `json:"media"`
	Caption   string `json:"caption"`
	ParseMode string `json:"parse_mode"`
}

func readOutgoing(r *http.Request) (outgoing, error) {
	var o outgoing
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return o, json.NewDecoder(r.Body).Decode(&o)
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return o, err
	}
	o.ChatID, _ = strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
	o.MessageID, _ = strconv.ParseInt(r.FormValue("message_id"), 10, 64)
	o.Caption, o.ParseMode = r.FormValue("caption"), r.FormValue("parse_mode")
	if v := r.FormValue("reply_markup"); v != "" {
		_ = json.Unmarshal([]byte(v), &o.Markup)
	}
	if v := r.FormValue("media"); v != "" {
		var m media
		_ = json.Unmarshal([]byte(v), &m)
		o.Caption, o.ParseMode = m.Caption, m.ParseMode
	}
	o.photo = readFile(r, "photo")
	return o, nil
}

func readFile(r *http.Request, name string) []byte {
	f, _, err := r.FormFile(name)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	b, _ := io.ReadAll(f)
	return b
}

// refusal is a Bot API refusal: a status and its description.
type refusal struct {
	status int
	desc   string
}

func badRequest(desc string) *refusal { return &refusal{http.StatusBadRequest, "Bad Request: " + desc} }

// methods run a message method on the server's state (under its lock).
var methods = map[string]func(s *Server, o outgoing) (Sent, *refusal){
	"sendMessage": func(s *Server, o outgoing) (Sent, *refusal) {
		if o.Text == "" {
			return Sent{}, badRequest("message text is empty")
		}
		if r := fresh(o); r != nil {
			return Sent{}, r
		}
		return s.create(o, o.Text, false), nil
	},
	"sendPhoto": func(s *Server, o outgoing) (Sent, *refusal) {
		if len(o.photo) == 0 {
			return Sent{}, badRequest("there is no photo in the request")
		}
		if r := fresh(o); r != nil {
			return Sent{}, r
		}
		return s.create(o, o.Caption, true), nil
	},
	"editMessageText": func(s *Server, o outgoing) (Sent, *refusal) {
		return s.edit(o, o.Text, false, "there is no text in the message to edit")
	},
	"editMessageCaption": func(s *Server, o outgoing) (Sent, *refusal) {
		return s.edit(o, o.Caption, true, "there is no caption in the message to edit")
	},
	"editMessageMedia": func(s *Server, o outgoing) (Sent, *refusal) {
		if len(o.photo) == 0 {
			return Sent{}, badRequest("there is no photo in the request")
		}
		return s.edit(o, o.Caption, true, "there is no media in the message to edit")
	},
	"editMessageReplyMarkup": func(s *Server, o outgoing) (Sent, *refusal) { return s.rekey(o) },
	"deleteMessage":          func(s *Server, o outgoing) (Sent, *refusal) { return Sent{}, s.remove(o) },
}

func (s *Server) message(w http.ResponseWriter, r *http.Request, method string) {
	o, err := readOutgoing(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Bad Request: unreadable request", 0)
		return
	}
	s.mu.Lock()
	sent, ref := methods[method](s, o)
	s.mu.Unlock()
	switch {
	case ref != nil:
		writeErr(w, ref.status, ref.desc, 0)
	case method == "deleteMessage":
		writeOK(w, true)
	default:
		writeOK(w, map[string]any{"message_id": sent.MessageID, "chat": map[string]any{"id": sent.ChatID}})
	}
}

func (s *Server) record(o outgoing, id int64, text string, photo bool) Sent {
	m := Sent{ChatID: o.ChatID, MessageID: id, Text: text, ParseMode: o.ParseMode, Buttons: o.Markup.Inline,
		NoPreview: o.Preview.Disabled, Photo: o.photo, HasPhoto: photo}
	s.live[[2]int64{o.ChatID, id}] = m
	return m
}

// fresh refuses a new message that names a message to change.
func fresh(o outgoing) *refusal {
	if o.MessageID != 0 {
		return badRequest("a new message has no message_id")
	}
	return nil
}

func (s *Server) create(o outgoing, text string, photo bool) Sent {
	s.nextMsg++
	m := s.record(o, s.nextMsg, text, photo)
	s.sent = append(s.sent, m)
	return m
}

// edit changes a live message of the same kind: a photo message only by
// caption or media, a text message only by text.
func (s *Server) edit(o outgoing, text string, photo bool, mismatch string) (Sent, *refusal) {
	cur, ok := s.live[[2]int64{o.ChatID, o.MessageID}]
	switch {
	case !ok:
		return Sent{}, badRequest("message to edit not found")
	case cur.HasPhoto != photo:
		return Sent{}, badRequest(mismatch)
	case cur.Text == text && o.photo == nil:
		return Sent{}, badRequest("message is not modified")
	}
	m := s.record(o, o.MessageID, text, photo)
	m.Edited = true
	s.sent = append(s.sent, m)
	return m, nil
}

// rekey changes only the keyboard of a live message, text or photo.
func (s *Server) rekey(o outgoing) (Sent, *refusal) {
	cur, ok := s.live[[2]int64{o.ChatID, o.MessageID}]
	switch {
	case !ok:
		return Sent{}, badRequest("message to edit not found")
	case reflect.DeepEqual(cur.Buttons, o.Markup.Inline):
		return Sent{}, badRequest("message is not modified")
	}
	cur.Buttons, cur.Edited = o.Markup.Inline, true
	s.live[[2]int64{o.ChatID, o.MessageID}] = cur
	s.sent = append(s.sent, cur)
	return cur, nil
}

func (s *Server) remove(o outgoing) *refusal {
	key := [2]int64{o.ChatID, o.MessageID}
	if _, ok := s.live[key]; !ok {
		return badRequest("message to delete not found")
	}
	delete(s.live, key)
	s.deleted = append(s.deleted, key)
	return nil
}

// Live is the message a chat shows now under id, if any.
func (s *Server) Live(chat, id int64) (Sent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.live[[2]int64{chat, id}]
	return m, ok
}

// Deleted lists the deleted messages as chat and id pairs, in order.
func (s *Server) Deleted() [][2]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][2]int64{}, s.deleted...)
}
