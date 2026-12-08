// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat"
	"github.com/jrand0m/lootarr/internal/domain"
)

// priorityTools answers the rescue tools for one torrent, Dune, which is
// prioritised once the bot asks.
type priorityTools struct {
	mu       sync.Mutex
	pinned   bool
	answered []string
}

func (p *priorityTools) Call(_ context.Context, _, tool string, args, out any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	dune := `{"downloadId":9,"title":"Dune.2160p","kind":"movie","progress":0.2,"speed":0,"seeders":{"connected":0}}`
	if p.pinned {
		dune = `{"id":4,"downloadId":9,"title":"Dune.2160p","kind":"movie","step":"pinned","progress":0.2,"speed":0,"seeders":{"connected":0}}`
	}
	var data string
	switch tool {
	case "get_download":
		data = `{"id":9,"title":"Dune.2160p","kind":"movie","downloader":"qbit","state":"downloading","progress":0.2}`
	case "list_priorities":
		data = `{"priorities":[],"max":3,"downloads":[` + dune + `],"total":1,"download":` + dune + `,"eligible":{"ok":true}}`
	case "prioritize_download":
		p.pinned = true
		data = `{"priority":{"id":4,"downloadId":9,"title":"Dune.2160p"}}`
	case "answer_priority":
		a, _ := args.(map[string]any)
		p.answered = append(p.answered, a["answer"].(string)+":"+a["level"].(string))
		data = `{"priority":{"id":4,"downloadId":10,"title":"Dune.1080p","step":"asked"},` +
			`"switched":{"from":{"downloadId":9,"title":"Dune.2160p","level":"2160p","seeders":0},` +
			`"to":{"downloadId":10,"title":"Dune.1080p","level":"1080p","seeders":90},"downgrade":{"from":"2160p","to":"1080p","by":"chatbot:phone"}}}`
	default:
		data = `{}`
	}
	return jsonInto(data, out)
}

func (p *priorityTools) answers() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.answered...)
}

// Prioritise a torrent from /priority, then answer the rescue's question
// with a lower quality, through the built module and the fake Bot API; the
// question's other buttons are used up by the one press.
func TestPrioritiseAndAnswerTheRescueWithButtons(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = w.st.Chat().AddUser(ctx, "phone", 5, time.Now())
	tools := &priorityTools{}
	s := w.serviceOf(tools, 0)
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)
	count := func(n int) func() bool { return func() bool { return len(w.fake.Sent()) >= n } }

	w.fake.Message(5, "/priority")
	waitFor(t, "no list", count(1))
	if txt := w.fake.Sent()[0].Text; !strings.Contains(txt, "Prioritised (0 of 3)") || !strings.Contains(txt, "Dune 2160p") {
		t.Fatalf("list %q", txt)
	}
	msg, data := buttonOf(t, w.fake, "Open Dune 2160p")
	w.fake.Button(5, msg, data)
	waitFor(t, "no card", count(2))
	_, data = buttonOf(t, w.fake, "📌 Prioritise")
	w.fake.Button(5, msg, data)
	waitFor(t, "not prioritised", count(3))
	if card := w.fake.Sent()[2]; !card.Edited || !strings.Contains(card.Text, "<b>📌 Priority</b>") {
		t.Fatalf("card %+v", card)
	}

	s.OnEvent(ctx, domain.Event{Type: domain.EvPriorityAsked, Data: domain.PriorityEventData{PriorityID: 4, DownloadID: 9,
		Title: "Dune.2160p", Step: "asked", From: &domain.PrioritySide{Level: "2160p"},
		Levels: []domain.PriorityRung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}}})
	waitFor(t, "no question", count(4))
	question := w.fake.Sent()[3]
	if question.Edited || !strings.Contains(question.Text, "Take a lower quality?") {
		t.Fatalf("question %+v", question)
	}
	msg, data = buttonOf(t, w.fake, "1080p · 90 seeders")
	_, stop := buttonOf(t, w.fake, "📌 Stop priority")
	w.fake.Button(5, msg, data)
	waitFor(t, "not answered", count(5))
	if got := w.fake.Sent()[4].Text; !strings.Contains(got, "Switched to") || !strings.Contains(got, "Took 1080p as you chose.") {
		t.Fatalf("answer %q", got)
	}
	w.fake.Button(5, msg, stop)
	waitFor(t, "second press not acknowledged", func() bool { return len(w.fake.Answers()) >= 4 })
	if a := w.fake.Answers(); a[len(a)-1].Text != "Already done." {
		t.Fatalf("%+v", a)
	}
	if got := tools.answers(); len(got) != 1 || got[0] != "level:1080p" {
		t.Fatalf("answers %v", got)
	}
	cancel()
	s.Wait()
}
