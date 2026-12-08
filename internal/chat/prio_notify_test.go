// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/store"
)

func prioEvent(t domain.EventType, d domain.PriorityEventData) domain.Event {
	d.PriorityID, d.DownloadID, d.Title = 4, 9, "Dune.2160p"
	return domain.Event{Type: t, Data: d}
}

func pending(t *testing.T, f fixture) []store.ChatOutbox {
	t.Helper()
	p, err := f.repo.Pending(context.Background(), "phone")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPriorityRungsGoToEveryAllowedUserWhenNobodyFollows(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1, 2)
	if err := f.r.notify(ctx, prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{Downloader: "qbit", QueuePos: 1})); err != nil {
		t.Fatal(err)
	}
	p := pending(t, f)
	if len(p) != 2 || p[0].Coalesce != "prio:4" || !p[0].ExpiresAt.Equal(t0.Add(notifyTTL)) {
		t.Fatalf("%+v", p)
	}
	has(t, p[0].Message, "📌 Dune 2160p is at the top of qbit (position 1).")
	if got := strings.Join(labels(p[1].Message), "|"); got != "Open|📌 Stop priority" {
		t.Fatalf("buttons %s", got)
	}
	if !NotifyTypes(domain.EvPriorityStarted) || !NotifyTypes(domain.EvPriorityEnded) {
		t.Fatal("priority events are not sent")
	}
}

func TestPriorityRungsGoToTheFollower(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1, 2)
	_ = f.repo.Follow(ctx, store.ChatFollow{Priority: 4, Instance: "phone", ChatID: 2, UserID: 2})
	if err := f.r.notify(ctx, prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{Downloader: "sab", NoQueue: true})); err != nil {
		t.Fatal(err)
	}
	p := pending(t, f)
	if len(p) != 1 || p[0].ChatID != 2 {
		t.Fatalf("%+v", p)
	}
	has(t, p[0].Message, "sab has no queue: it runs it as it can; lootarr keeps watching.")

	_ = f.repo.Follow(ctx, store.ChatFollow{Priority: 4, Instance: "laptop", ChatID: 2, UserID: 2})
	_ = f.r.notify(ctx, prioEvent(domain.EvPriorityNoted, domain.PriorityEventData{Note: rescuer.NoteNotStarted}))
	if p := pending(t, f); len(p) != 1 {
		t.Fatalf("followed elsewhere, sent here: %d", len(p))
	}

	_ = f.repo.Follow(ctx, store.ChatFollow{Priority: 4, Instance: "phone", ChatID: 1, UserID: 1})
	_ = f.r.notify(ctx, prioEvent(domain.EvPriorityEnded, domain.PriorityEventData{Why: rescuer.WhyImported}))
	p = pending(t, f)
	last := p[len(p)-1]
	if last.ChatID != 1 || len(last.Message.Buttons) != 0 {
		t.Fatalf("%+v", last)
	}
	has(t, last.Message, "✅ Done: Dune 2160p imported.")
	if _, ok, _ := f.repo.Follower(ctx, 4); ok {
		t.Fatal("the ended priority is still followed")
	}
}

func TestPriorityQuestionMessageIsOneShot(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1)
	f.r.conv.tools = &fakeTools{results: map[string]any{"answer_priority": rescuer.Answered{}}}
	ev := prioEvent(domain.EvPriorityAsked, domain.PriorityEventData{Step: "asked", From: &domain.PrioritySide{Level: "2160p"},
		Levels: []domain.PriorityRung{{Level: "1080p", Seeders: 90}}})
	if err := f.r.notify(ctx, ev); err != nil {
		t.Fatal(err)
	}
	m := pending(t, f)[0].Message
	has(t, m, "Dune 2160p still gets no seeders at 2160p. Take a lower quality?")
	if got := strings.Join(labels(m), "|"); got != "1080p · 90 seeders|Keep waiting|Other releases|📌 Stop priority" {
		t.Fatalf("buttons %s", got)
	}
	tap(t, f.r.conv, m, "Keep waiting")
	if o, _ := f.r.conv.handle(ctx, press(t, m, "📌 Stop priority", 1)); o.ack == nil || o.ack.Text != "Already done." {
		t.Fatalf("the question's other buttons still work: %+v", o.ack)
	}
}

func TestPriorityRungMessages(t *testing.T) {
	retry := t0.Add(30 * time.Minute)
	for _, c := range []struct {
		ev      domain.Event
		want    []string
		buttons string
	}{
		{prioEvent(domain.EvPrioritySwitched, domain.PriorityEventData{From: &domain.PrioritySide{DownloadID: 9, Title: "Dune.2160p"},
			To: &domain.PrioritySide{DownloadID: 10, Title: "Dune.B", Level: "2160p", Seeders: 140}}),
			[]string{"No seeders for Dune 2160p.", "Switched to Dune B (2160p, 140 seeders).", "the first one imported stays"},
			"Open|Other releases|📌 Stop priority"},
		{prioEvent(domain.EvPrioritySwitched, domain.PriorityEventData{Note: "downgrade", From: &domain.PrioritySide{Title: "Dune.2160p"},
			To: &domain.PrioritySide{Title: "Dune.1080p", Level: "1080p", Seeders: 90}}), []string{"Took 1080p as you chose."}, "Open|Other releases|📌 Stop priority"},
		{prioEvent(domain.EvPrioritySwitched, domain.PriorityEventData{}), []string{"Dune 2160p: switched to another release."}, "Open|📌 Stop priority"},
		{prioEvent(domain.EvPriorityNoted, domain.PriorityEventData{Note: rescuer.NoteQueued, RetryAt: &retry}),
			[]string{"⏳ Dune 2160p: the search is queued; next try in 30m."}, "Open|📌 Stop priority"},
		{prioEvent(domain.EvPriorityNoted, domain.PriorityEventData{Note: rescuer.NoteRefused}), []string{"refused a release; trying the next."}, "Open|📌 Stop priority"},
		{prioEvent(domain.EvPriorityNoted, domain.PriorityEventData{Note: "odd"}), []string{"Dune 2160p: odd."}, "Open|📌 Stop priority"},
		{prioEvent(domain.EvPriorityEnded, domain.PriorityEventData{Why: rescuer.WhyStopped}), []string{"Stopped prioritising Dune 2160p."}, ""},
		{prioEvent(domain.EvPriorityListed, domain.PriorityEventData{Count: 0}), []string{"Other releases for Dune 2160p (0)", "None found."},
			"Search again|📌 Stop priority"},
	} {
		f := newRunner(t, 1)
		f.r.conv.tools = &fakeTools{results: map[string]any{"list_priority_releases": rescuer.ReleasePage{Page: 1, Pages: 1},
			"answer_priority": rescuer.Answered{}}}
		if err := f.r.notify(context.Background(), c.ev); err != nil {
			t.Fatal(err)
		}
		p := pending(t, f)
		if len(p) != 1 {
			t.Fatalf("%s: %d messages", c.ev.Type, len(p))
		}
		has(t, p[0].Message, c.want...)
		if got := strings.Join(labels(p[0].Message), "|"); got != c.buttons {
			t.Errorf("%s buttons %s", c.ev.Type, got)
		}
	}
}

func TestPriorityNotifySkipsOddEvents(t *testing.T) {
	f := newRunner(t, 1)
	for _, ev := range []domain.Event{{Type: domain.EvPriorityStarted, Data: "not data"}, {Type: "priority.unknown", Data: domain.PriorityEventData{}}} {
		if err := f.r.notify(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	if p := pending(t, f); len(p) != 0 {
		t.Fatalf("%+v", p)
	}
}
