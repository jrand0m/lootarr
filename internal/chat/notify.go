// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/notify"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// notifyTTL is how long a notification stays worth sending.
const notifyTTL = 6 * time.Hour

// healthChange is the data of health.changed.
type healthChange struct {
	Ref     domain.IntegrationRef `json:"ref"`
	From    string                `json:"from"`
	To      string                `json:"to"`
	Message string                `json:"message"`
}

// notification turns an event into a message for the groups the instance
// sends; key coalesces messages that replace each other while unsent.
// Health is reported when an integration other than a chat bot stops
// working; the other groups use lootarr's notification wording.
func notification(ev domain.Event, groups []string) (m abi.ChatMessage, key string, ok bool) {
	if ev.Type == domain.EvHealthChanged {
		return healthNotification(ev, slices.Contains(groups, abi.NotifyHealth))
	}
	for _, g := range notify.Groups(ev) {
		if g != abi.NotifyHealth && slices.Contains(groups, g) {
			title, body := notify.Render(ev)
			m = message(line(bold(title)))
			for _, l := range strings.Split(body, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					m.Lines = append(m.Lines, line(plain(l)))
				}
			}
			return m, "", true
		}
	}
	return m, "", false
}

// alarming is a status worth a message: not working and not a rate limit
// lootarr is waiting out.
func alarming(status string) bool {
	return badHealth(status) && status != string(domain.HealthBackedOff)
}

func healthNotification(ev domain.Event, wanted bool) (abi.ChatMessage, string, bool) {
	var h healthChange
	if !wanted || decode(ev.Data, &h) != nil || !alarming(h.To) || alarming(h.From) || h.Ref.Type == "chatbot" {
		return abi.ChatMessage{}, "", false
	}
	m := message(line(plain("🔴 "), bold(h.Ref.Type+" "+string(h.Ref.Key)), plain(" stopped working ("+h.To+")")))
	if h.Message != "" {
		m.Lines = append(m.Lines, line(plain(h.Message)))
	}
	return m, "health:" + h.Ref.Type + "/" + string(h.Ref.Key), true
}

// notify queues an event's message for every allowed user of the instance.
func (r *runner) notify(ctx context.Context, ev domain.Event) error {
	if isPriority(ev.Type) {
		return r.priorityNotify(ctx, ev)
	}
	m, key, ok := notification(ev, r.conv.setup.Notify)
	if !ok {
		return nil
	}
	users, err := r.conv.recipients(ctx)
	if err != nil {
		return err
	}
	now := r.clk.now()
	var entries []store.ChatOutbox
	for _, u := range users { // a private chat's id is its user's id
		entries = append(entries, store.ChatOutbox{Instance: r.conv.inst, ChatID: u, Coalesce: key, Message: m,
			NextAt: now, ExpiresAt: now.Add(notifyTTL), CreatedAt: now})
	}
	if len(entries) == 0 {
		return nil
	}
	if err := r.repo.Enqueue(ctx, entries...); err != nil {
		return err
	}
	r.wake.Poke()
	return nil
}

// NotifyTypes reports the events the chat bots may send (a bus filter).
func NotifyTypes(t domain.EventType) bool {
	return t == domain.EvHealthChanged || isPriority(t) || len(notify.Groups(domain.Event{Type: t})) > 0
}
