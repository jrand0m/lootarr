// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/jrand0m/lootarr/internal/chat"
	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// cardTools answer one download of lootarr's with a picture, its stored
// record and no priority, and record the pauses.
type cardTools struct {
	mu     sync.Mutex
	paused bool
}

func (c *cardTools) Call(ctx context.Context, client, tool string, args, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := "downloading"
	if c.paused {
		state = "paused"
	}
	switch tool {
	case "pause_download":
		c.paused = true
		return jsonInto(`{}`, out)
	case "get_download":
		return jsonInto(`{"id":1,"title":"Dune.2021.1080p-GRP","kind":"movie","handle":"k7m2","downloader":"qbit","state":"`+state+
			`","progress":0.5,"size":4000000000}`, out)
	case "list_priorities":
		return jsonInto(`{"max":3,"eligible":{"ok":true}}`, out)
	case "list_client_torrents":
		return jsonInto(`{"items":[{"name":"Dune.2021.1080p-GRP","state":"`+state+`","progress":0.5,"speed":2000000,"eta":90,"kind":"movie",`+
			`"downloadId":1,"handle":"k7m2","paused":`+map[bool]string{true: "true", false: "false"}[c.paused]+
			`,"picture":"https://img.example/dune.jpg","display":{"title":"Dune","year":2021}},`+
			`{"name":"debian.iso","state":"seeding","progress":1,"upSpeed":30000}],"total":2,"counts":{"downloading":1,"seeding":1},`+
			`"downSpeed":2000000,"upSpeed":30000}`, out)
	}
	return queueTools{}.Call(ctx, client, tool, args, out)
}

// talking starts the service over tools for user 5 in a world with extra
// settings; count waits for that many sent messages.
func talking(t *testing.T, extra map[string]any, tools chat.Tools) (world, func(n int) func() bool) {
	t.Helper()
	fake := fakebot.New(token)
	fake.MaxWait = 6 * time.Second
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	w := buildWorld(t, fake, srv.URL, nil, extra)
	ctx, cancel := context.WithCancel(context.Background())
	_ = w.st.Chat().AddUser(ctx, "phone", 5, time.Now())
	s := w.serviceOf(tools, 0)
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)
	t.Cleanup(func() { cancel(); s.Wait() })
	return w, func(n int) func() bool { return func() bool { return len(w.fake.Sent()) >= n } }
}

// /status shows handles as code and an info button per download of
// lootarr's; the button opens the card with the download's picture, Back
// returns to the list, and /pause with the handle pauses it.
func TestStatusInfoCardBackAndPauseByHandle(t *testing.T) {
	tools := &cardTools{}
	w, count := talking(t, nil, tools)

	w.fake.Message(5, "/status")
	waitFor(t, "no status", count(1))
	if status := w.fake.Sent()[0].Text; !strings.Contains(status, "<code>k7m2</code>") || !strings.Contains(status, "<code>····</code>") {
		t.Fatalf("%q", status)
	}
	msg, data := buttonOf(t, w.fake, "ℹ️ k7m2")
	w.fake.Button(5, msg, data)
	waitFor(t, "no card", count(2))
	card := w.fake.Sent()[1]
	if !card.HasPhoto || !strings.Contains(card.Text, "<code>k7m2</code>") || !strings.Contains(card.Text, "Dune.2021.1080p-GRP") {
		t.Fatalf("%+v", card)
	}
	msg, data = buttonOf(t, w.fake, "‹ Back")
	w.fake.Button(5, msg, data)
	waitFor(t, "not back", count(3))
	if back := w.fake.Sent()[2]; back.HasPhoto || !strings.HasPrefix(back.Text, "<b>🌱 1 · 🟢 1") {
		t.Fatalf("%+v", back)
	}

	w.fake.Message(5, "/pause k7m2")
	waitFor(t, "not paused", count(4))
	if got := w.fake.Sent()[3].Text; !strings.HasPrefix(got, "⏸️ Paused\n🎬 ⏸️ 🟩🟩🟨⬜⬜ <code>k7m2</code>") {
		t.Fatalf("%q", got)
	}
	tools.mu.Lock()
	defer tools.mu.Unlock()
	if !tools.paused {
		t.Fatal("the download was not paused")
	}
}

// With character-art marks the status carries no emoji at all.
func TestCharacterArtStatusHasNoEmoji(t *testing.T) {
	w, count := talking(t, map[string]any{"marks": abi.MarksText}, queueTools{})
	w.fake.Message(5, "/status")
	waitFor(t, "no status", count(1))
	sent := w.fake.Sent()[0]
	all := sent.Text
	for _, row := range sent.Buttons {
		for _, b := range row {
			all += "\n" + b.Text
		}
	}
	for _, r := range all {
		if r == '️' || unicode.Is(unicode.So, r) && r >= 0x1F000 {
			t.Fatalf("an emoji %q in %q", r, all)
		}
	}
	if !strings.Contains(all, "<code>k7m2</code>") || !strings.Contains(all, "▼") {
		t.Fatalf("%q", all)
	}
}
