// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
)

// slowTools hold the search and the details read until the test lets
// them go, and note what the chat already showed when they started.
type slowTools struct {
	fake    *fakebot.Server
	release map[string]chan struct{}

	mu      sync.Mutex
	entered map[string]seen
}

// seen is what the chat showed when a tool started.
type seen struct{ answers, actions int }

func newSlowTools() *slowTools {
	return &slowTools{entered: map[string]seen{},
		release: map[string]chan struct{}{"find_media": make(chan struct{}), "get_media_details": make(chan struct{})}}
}

func (s *slowTools) Call(ctx context.Context, client, tool string, args, out any) error {
	if gate, ok := s.release[tool]; ok {
		s.mu.Lock()
		s.entered[tool] = seen{answers: len(s.fake.Answers()), actions: len(s.fake.Actions())}
		s.mu.Unlock()
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return queueTools{}.Call(ctx, client, tool, args, out)
}

func (s *slowTools) seenAtStart(tool string) (seen, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.entered[tool]
	return n, ok
}

func (s *slowTools) watch(fake *fakebot.Server) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fake = fake
}

func TestASlowCommandAndASlowPressShowTheyAreBeingWorkedOn(t *testing.T) {
	tools := newSlowTools()
	w, count := talking(t, nil, tools)
	tools.watch(w.fake)

	// A command: typing before the search starts, a placeholder while it
	// runs, and the result in the placeholder's place.
	w.fake.Message(5, "/movie dune")
	waitFor(t, "no placeholder", count(1))
	holder := w.fake.Sent()[0]
	if holder.Text != "⏳" || holder.Edited {
		t.Fatalf("%+v", holder)
	}
	if n, ok := tools.seenAtStart("find_media"); !ok || n.actions < 1 {
		t.Fatalf("the search started before the receipt: %+v %v", n, ok)
	}
	waitFor(t, "no typing again after the placeholder", func() bool { return len(w.fake.Actions()) >= 2 })
	if a := w.fake.Actions(); a[0].Action != "typing" || a[0].ChatID != 5 {
		t.Fatalf("%+v", a)
	}
	close(tools.release["find_media"])
	waitFor(t, "the placeholder was not replaced", func() bool {
		m, ok := w.fake.Live(5, holder.MessageID)
		return ok && strings.Contains(m.Text, "Dune (2021)")
	})

	// A press: answered before the details are read, its keyboard busy
	// while they are, then the movie's page in its place.
	msg, data := buttonOf(t, w.fake, "Dune (2021)")
	w.fake.Button(5, msg, data)
	waitFor(t, "the keyboard did not turn busy", func() bool {
		m, ok := w.fake.Live(5, msg)
		return ok && len(m.Buttons) == 1 && len(m.Buttons[0]) == 1 && m.Buttons[0][0].Text == "⏳"
	})
	if a := w.fake.Answers(); len(a) != 1 || a[0].Text != "" {
		t.Fatalf("%+v", a)
	}
	if n, ok := tools.seenAtStart("get_media_details"); !ok || n.answers != 1 {
		t.Fatalf("the press was answered after the work started: %+v %v", n, ok)
	}
	if m, _ := w.fake.Live(5, msg); !strings.Contains(m.Text, "Dune (2021)") {
		t.Fatalf("the busy message keeps its text: %+v", m)
	}
	close(tools.release["get_media_details"])
	waitFor(t, "no movie page", func() bool {
		s := w.fake.Sent()
		return s[len(s)-1].HasPhoto && strings.HasPrefix(s[len(s)-1].Text, "<b>🎬 Dune (2021)</b>")
	})
}
