// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package fakebot is a fake Telegram Bot API server for tests: long polling
// with offsets, sent and edited messages, and scripted faults (dropped
// connections, 5xx, 429 with retry_after, slow answers, rejected tokens).
// It never talks to the real service.
package fakebot

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fault is one scripted failure, used by the next request it matches.
type Fault struct {
	Method     string // "" matches any method
	Status     int    // HTTP status with a Bot API error body; 0 with Drop or Delay
	RetryAfter int    // seconds, for 429
	Drop       bool   // close the connection without an answer
	Delay      time.Duration
}

// Sent is a message the bot sent or edited.
type Sent struct {
	ChatID    int64
	MessageID int64
	Text      string
	ParseMode string
	Edited    bool
	Buttons   [][]Button
	NoPreview bool
}

// Button is one inline button of a sent message.
type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

// Answer is an acknowledged button press.
type Answer struct {
	ID   string
	Text string
}

// Server is the fake. Token is the only token it accepts.
type Server struct {
	Token string
	// MaxWait caps a long poll's wait (tests keep it short).
	MaxWait time.Duration

	mu      sync.Mutex
	updates []json.RawMessage // pending, with their ids
	ids     []int64
	nextID  int64
	faults  []Fault
	sent    []Sent
	nextMsg int64
	polls   []int64 // offsets asked for
	params  []url.Values
	answers []Answer
	arrived chan struct{}
}

// New returns a fake accepting token.
func New(token string) *Server {
	return &Server{Token: token, MaxWait: 2 * time.Second, nextID: 100, arrived: make(chan struct{})}
}

// Fail queues faults, used in order.
func (s *Server) Fail(f ...Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, f...)
}

// Message queues a text message from user in their private chat and returns
// its update id.
func (s *Server) Message(user int64, text string) int64 {
	return s.push("message", map[string]any{"message_id": 1, "from": map[string]any{"id": user}, "chat": map[string]any{"id": user, "type": "private"}, "text": text})
}

// Edited queues an edited message.
func (s *Server) Edited(user int64, text string) int64 {
	return s.push("edited_message", map[string]any{"message_id": 1, "from": map[string]any{"id": user}, "chat": map[string]any{"id": user, "type": "private"}, "text": text})
}

// Button queues a button press on message in user's chat.
func (s *Server) Button(user, message int64, data string) int64 {
	return s.push("callback_query", map[string]any{"id": "cb" + strconv.FormatInt(s.peekID(), 10), "from": map[string]any{"id": user},
		"message": map[string]any{"message_id": message, "chat": map[string]any{"id": user}}, "data": data})
}

// Repeat queues an update with the id of an earlier one again (a duplicate).
func (s *Server) Repeat(id int64, user int64, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"update_id": id, "message": map[string]any{"message_id": 1, "from": map[string]any{"id": user},
		"chat": map[string]any{"id": user, "type": "private"}, "text": text}})
	s.updates, s.ids = append(s.updates, b), append(s.ids, id)
	s.signal()
}

func (s *Server) peekID() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextID
}

func (s *Server) push(kind string, body map[string]any) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	b, _ := json.Marshal(map[string]any{"update_id": id, kind: body})
	s.updates, s.ids = append(s.updates, b), append(s.ids, id)
	s.signal()
	return id
}

func (s *Server) signal() {
	close(s.arrived)
	s.arrived = make(chan struct{})
}

// Sent lists what the bot sent, in order.
func (s *Server) Sent() []Sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sent{}, s.sent...)
}

// Polls lists the offsets the bot asked for.
func (s *Server) Polls() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int64{}, s.polls...)
}

// PollParams lists the query of every getUpdates request.
func (s *Server) PollParams() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]url.Values{}, s.params...)
}

// Handler serves the Bot API under /bot<token>/<method>.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/bot")
		token, method, _ := strings.Cut(rest, "/")
		if !ok || token != s.Token {
			writeErr(w, http.StatusUnauthorized, "Unauthorized", 0)
			return
		}
		if s.fault(w, method) {
			return
		}
		switch method {
		case "getMe":
			writeOK(w, map[string]any{"id": 1, "is_bot": true, "username": "fake_bot", "first_name": "Fake"})
		case "getUpdates":
			s.getUpdates(w, r)
		case "answerCallbackQuery":
			s.answer(w, r)
		case "sendMessage", "editMessageText":
			s.send(w, r, method == "editMessageText")
		default:
			writeErr(w, http.StatusNotFound, "Not Found: method not found", 0)
		}
	})
}

func (s *Server) fault(w http.ResponseWriter, method string) bool {
	s.mu.Lock()
	var f *Fault
	for i := range s.faults {
		if s.faults[i].Method == "" || s.faults[i].Method == method {
			ff := s.faults[i]
			f = &ff
			s.faults = append(s.faults[:i], s.faults[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	if f == nil {
		return false
	}
	time.Sleep(f.Delay) // a slow answer; with no status it then answers normally
	switch {
	case f.Drop:
		if hj, ok := w.(http.Hijacker); ok {
			if c, _, err := hj.Hijack(); err == nil {
				_ = c.Close()
			}
		}
		return true
	case f.Status == 0:
		return false
	}
	writeErr(w, f.Status, http.StatusText(f.Status), f.RetryAfter)
	return true
}

func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.params = append(s.params, r.URL.Query())
	s.mu.Unlock()
	offset, _ := strconv.ParseInt(r.FormValue("offset"), 10, 64)
	wait, _ := strconv.Atoi(r.FormValue("timeout"))
	deadline := time.After(min(time.Duration(wait)*time.Second, s.MaxWait))
	for {
		s.mu.Lock()
		s.polls = append(s.polls, offset)
		var out []json.RawMessage
		var keepU []json.RawMessage
		var keepI []int64
		for i, id := range s.ids {
			if id < offset {
				continue // confirmed: forgotten
			}
			out = append(out, s.updates[i])
			keepU, keepI = append(keepU, s.updates[i]), append(keepI, id)
		}
		s.updates, s.ids = keepU, keepI
		arrived := s.arrived
		s.mu.Unlock()
		if len(out) > 0 {
			writeOK(w, out)
			return
		}
		select {
		case <-arrived:
		case <-deadline:
			writeOK(w, []json.RawMessage{})
			return
		case <-r.Context().Done():
			return
		}
	}
}

// Answers lists the acknowledged button presses.
func (s *Server) Answers() []Answer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Answer{}, s.answers...)
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"callback_query_id"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "Bad Request: query is too old or query ID is invalid", 0)
		return
	}
	s.mu.Lock()
	s.answers = append(s.answers, Answer{ID: req.ID, Text: req.Text})
	s.mu.Unlock()
	writeOK(w, true)
}

func (s *Server) send(w http.ResponseWriter, r *http.Request, edit bool) {
	var req struct {
		ChatID    int64  `json:"chat_id"`
		MessageID int64  `json:"message_id"`
		Text      string `json:"text"`
		ParseMode string `json:"parse_mode"`
		Markup    struct {
			Inline [][]Button `json:"inline_keyboard"`
		} `json:"reply_markup"`
		Preview struct {
			Disabled bool `json:"is_disabled"`
		} `json:"link_preview_options"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Text == "" {
		writeErr(w, http.StatusBadRequest, "Bad Request: message text is empty", 0)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if edit {
		for i := len(s.sent) - 1; i >= 0; i-- {
			if s.sent[i].MessageID == req.MessageID && s.sent[i].ChatID == req.ChatID {
				if s.sent[i].Text == req.Text {
					writeErr(w, http.StatusBadRequest, "Bad Request: message is not modified", 0)
					return
				}
				s.sent = append(s.sent, Sent{ChatID: req.ChatID, MessageID: req.MessageID, Text: req.Text, ParseMode: req.ParseMode, Edited: true,
					Buttons: req.Markup.Inline, NoPreview: req.Preview.Disabled})
				writeOK(w, map[string]any{"message_id": req.MessageID})
				return
			}
		}
		writeErr(w, http.StatusBadRequest, "Bad Request: message to edit not found", 0)
		return
	}
	s.nextMsg++
	s.sent = append(s.sent, Sent{ChatID: req.ChatID, MessageID: s.nextMsg, Text: req.Text, ParseMode: req.ParseMode, Buttons: req.Markup.Inline, NoPreview: req.Preview.Disabled})
	writeOK(w, map[string]any{"message_id": s.nextMsg, "chat": map[string]any{"id": req.ChatID}})
}

func writeOK(w http.ResponseWriter, result any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func writeErr(w http.ResponseWriter, status int, desc string, retryAfter int) {
	body := map[string]any{"ok": false, "error_code": status, "description": desc}
	if retryAfter > 0 {
		body["parameters"] = map[string]any{"retry_after": retryAfter}
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
