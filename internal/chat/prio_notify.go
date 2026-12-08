// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// isPriority reports an event of the priority rescue.
func isPriority(t domain.EventType) bool { return strings.HasPrefix(string(t), "priority.") }

// chatUser is a chat and the user buttons are for (a private chat's id is
// its user's id).
type chatUser struct{ chat, user int64 }

// priorityNotify sends a rescue's rung to the chat that follows the
// priority, or to every allowed user when no chat does; a priority
// followed on another instance sends nothing here.
func (r *runner) priorityNotify(ctx context.Context, ev domain.Event) error {
	var d domain.PriorityEventData
	if decode(ev.Data, &d) != nil {
		return nil
	}
	to, err := r.prioRecipients(ctx, d.PriorityID)
	if err != nil {
		return err
	}
	now := r.clk.now()
	var entries []store.ChatOutbox
	for _, cu := range to {
		m, ok, err := r.conv.prioMessage(ctx, abi.ChatUpdate{ChatID: cu.chat, UserID: cu.user}, ev.Type, d)
		if err != nil {
			return err
		}
		if ok {
			entries = append(entries, store.ChatOutbox{Instance: r.conv.inst, ChatID: cu.chat, Coalesce: fmt.Sprintf("prio:%d", d.PriorityID),
				Message: m, NextAt: now, ExpiresAt: now.Add(notifyTTL), CreatedAt: now})
		}
	}
	if len(entries) > 0 {
		if err := r.repo.Enqueue(ctx, entries...); err != nil {
			return err
		}
		r.wake.Poke()
	}
	if ev.Type == domain.EvPriorityEnded {
		return r.repo.Unfollow(ctx, d.PriorityID)
	}
	return nil
}

func (r *runner) prioRecipients(ctx context.Context, priority int64) ([]chatUser, error) {
	f, ok, err := r.repo.Follower(ctx, priority)
	if err != nil {
		return nil, err
	}
	if ok {
		if f.Instance != r.conv.inst {
			return nil, nil
		}
		return []chatUser{{f.ChatID, f.UserID}}, nil
	}
	users, err := r.conv.recipients(ctx)
	out := make([]chatUser, 0, len(users))
	for _, u := range users {
		out = append(out, chatUser{u, u})
	}
	return out, err
}

// prioMessage is a rung's message with its buttons.
func (c *conv) prioMessage(ctx context.Context, u abi.ChatUpdate, t domain.EventType, d domain.PriorityEventData) (abi.ChatMessage, bool, error) {
	var m abi.ChatMessage
	var err error
	switch t {
	case domain.EvPriorityStarted:
		m, err = c.withOpenStop(ctx, u, d, startedText(d, c.family))
	case domain.EvPrioritySwitched:
		m, err = c.switchedNotice(ctx, u, d)
	case domain.EvPriorityAsked:
		m, err = c.askedNotice(ctx, u, d)
	case domain.EvPriorityListed:
		m, err = c.prioReleases(ctx, u, action{Priority: d.PriorityID, Page: 0, Title: d.Title})
	case domain.EvPriorityNoted:
		m, err = c.withOpenStop(ctx, u, d, notedText(d, c.now(), c.family))
	case domain.EvPriorityEnded:
		m = say(endText(nameOf(d.Title, ""), d.Why, c.family))
	default:
		return m, false, nil
	}
	return m, true, err
}

func startedText(d domain.PriorityEventData, f marks.Family) abi.ChatMessage {
	head := line(plain(marks.Of(f, marks.ActionPriority)+" "), bold(nameOf(d.Title, "")))
	if d.NoQueue {
		return message(head, line(plain(string(d.Downloader)+" has no queue: it runs it as it can; lootarr keeps watching.")))
	}
	return message(append(head, plain(fmt.Sprintf(" is at the top of %s (position %d).", d.Downloader, max(d.QueuePos, 1)))))
}

// notes say what happened to a rescue that is not a rung.
var notes = map[string]string{
	rescuer.NoteNotStarted: "%s: the client has not started it for an hour.",
	rescuer.NoteRefused:    "%s: the client refused a release; trying the next.",
}

func notedText(d domain.PriorityEventData, now time.Time, f marks.Family) abi.ChatMessage {
	name := nameOf(d.Title, "")
	if d.Note == rescuer.NoteQueued && d.RetryAt != nil {
		return say(fmt.Sprintf("%s %s: the search is queued; next try in %s.", marks.Of(f, marks.OutcomeWaiting), name,
			eta(max(int64(d.RetryAt.Sub(now).Seconds()), 60))))
	}
	if text, ok := notes[d.Note]; ok {
		return say(fmt.Sprintf(text, name))
	}
	return say(name + ": " + d.Note + ".")
}

// withOpenStop adds the Open and Stop buttons.
func (c *conv) withOpenStop(ctx context.Context, u abi.ChatUpdate, d domain.PriorityEventData, m abi.ChatMessage) (abi.ChatMessage, error) {
	var err error
	m.Buttons, err = c.buttons(ctx, u, notifyTTL, "", []labeled{{"Open", action{Kind: actCard, Download: d.DownloadID}},
		{marks.Of(c.family, marks.ActionPriority) + " Stop priority", action{Kind: actPrioStop, Priority: d.PriorityID}}})
	return m, err
}

func (c *conv) switchedNotice(ctx context.Context, u abi.ChatUpdate, d domain.PriorityEventData) (abi.ChatMessage, error) {
	if d.From == nil || d.To == nil {
		return c.withOpenStop(ctx, u, d, say(nameOf(d.Title, "")+": switched to another release."))
	}
	sw := &rescuer.Switch{To: rescuer.Side{Title: d.To.Title, Level: d.To.Level, Seeders: d.To.Seeders}}
	if d.Note == "downgrade" {
		sw.Downgrade = &domain.Downgrade{To: d.To.Level}
	}
	m := switchedText(sw)
	m.Lines = append([][]abi.ChatSpan{line(plain("No seeders for "), bold(nameOf(d.From.Title, "")), plain("."))}, m.Lines...)
	var err error
	m.Buttons, err = c.buttons(ctx, u, notifyTTL, "", []labeled{{"Open", action{Kind: actCard, Download: d.To.DownloadID}},
		{"Other releases", action{Kind: actPrioOthers, Priority: d.PriorityID, Title: d.To.Title}},
		{marks.Of(c.family, marks.ActionPriority) + " Stop priority", action{Kind: actPrioStop, Priority: d.PriorityID}}})
	return m, err
}

// askedNotice asks whether to take a lower quality; its buttons are one
// group that one press uses up.
func (c *conv) askedNotice(ctx context.Context, u abi.ChatUpdate, d domain.PriorityEventData) (abi.ChatMessage, error) {
	from := ""
	if d.From != nil {
		from = " at " + d.From.Level
	}
	m := message(line(bold(nameOf(d.Title, "")), plain(" still gets no seeders"+from+". Take a lower quality?")))
	v := rescuer.View{ID: d.PriorityID, Title: d.Title, Step: d.Step}
	for _, r := range d.Levels {
		v.Levels = append(v.Levels, rescuer.Rung{Level: r.Level, Seeders: r.Seeders})
	}
	var err error
	m.Buttons, err = c.prioButtons(ctx, u, v, fmt.Sprintf("prio-ask:%d:%d", d.PriorityID, c.now().UnixNano()))
	return m, err
}
