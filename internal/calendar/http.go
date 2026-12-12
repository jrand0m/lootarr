// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"errors"
	"net/http"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
)

// The feed covers the past week and the next four.
const (
	feedBack  = 7 * 24 * time.Hour
	feedAhead = 28 * 24 * time.Hour
)

// Mount registers the calendar read.
func (d Deps) Mount(m api.Mounter) { m.Handle("GET /api/v1/calendar", d.read) }

// MountFeed registers the iCalendar feed calendar apps subscribe to.
func (d Deps) MountFeed(m api.FeedMounter) { m.HandleFeed("GET /feed/calendar.ics", d.feed, denyFeed) }

type answer struct {
	From  time.Time `json:"from"`
	To    time.Time `json:"to"`
	Items []Entry   `json:"items"`
}

func (d Deps) read(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to, err := ParseWindow(q.Get("from"), q.Get("to"), d.Now())
	var fe FieldError
	if errors.As(err, &fe) {
		api.WriteError(w, http.StatusBadRequest, "invalid", fe.Error(), fe.Field)
		return
	}
	items, err := d.Entries(r.Context(), from, to)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WriteJSON(w, http.StatusOK, answer{From: from, To: to, Items: items})
}

func (d Deps) feed(w http.ResponseWriter, r *http.Request) {
	now := d.Now()
	items, err := d.Entries(r.Context(), now.Add(-feedBack), now.Add(feedAhead))
	if err != nil {
		http.Error(w, "the calendar could not be read", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_ = RenderICS(w, items, now)
}

// denyFeed refuses a feed request without a valid key in plain text, as
// calendar apps show it.
func denyFeed(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "a valid API key is required", http.StatusUnauthorized)
}
