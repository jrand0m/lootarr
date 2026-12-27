// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"github.com/jrand0m/lootarr/internal/chat/marks"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestHealthListsWhatNeedsALook(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"get_health": map[string]any{
		"integrations": []map[string]any{
			{"ref": map[string]string{"type": "indexer", "key": "x"}, "status": "failing", "lastErrorMessage": "timeout"},
			{"ref": map[string]string{"type": "downloader", "key": "qb"}, "status": "degraded"},
			{"ref": map[string]string{"type": "chatbot", "key": "phone"}, "status": "ok"},
			{"ref": map[string]string{"type": "metadata", "key": "m"}, "status": "disabled"},
		},
		"rootFolders": []map[string]any{{"path": "/media/tv", "accessible": false}, {"path": "/media/m", "accessible": true, "problem": "disk_full"},
			{"path": "/ok", "accessible": true}},
		"modes": map[string]string{"tv": "active", "movie": "shadow", "book": "disabled"},
	}}}
	c, _, _ := newConv(t, tools, 1)
	got := one(c.handle(context.Background(), msgFrom(1, "/health")))
	want := "5 things need a look\n1. 💔 indexer x: failing · timeout\n2. 💛 downloader qb: degraded\n3. 💔 /media/tv: not accessible\n4. 💔 /media/m: disk_full\n5. ℹ️ movies runs in shadow mode"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	tools.results["get_health"] = map[string]any{"integrations": []map[string]any{{"ref": map[string]string{"type": "indexer", "key": "x"}, "status": "ok"}}}
	if got := one(c.handle(context.Background(), msgFrom(1, "/health"))); got != "💚 All good" {
		t.Fatal(got)
	}
	tools.errs = map[string]error{"get_health": errors.New("busy")}
	if got := one(c.handle(context.Background(), msgFrom(1, "/health"))); got != "⚠️ Cannot read lootarr's health right now: busy." {
		t.Fatal(got)
	}
}

func TestHealthListsRateLimitsAsWaitsApart(t *testing.T) {
	until := t0.Add(25 * time.Minute)
	wait := map[string]any{"ref": map[string]string{"type": "indexer", "key": "slow"}, "status": "backed_off",
		"lastErrorMessage": "rate limited", "nextRetryAt": until.Format(time.RFC3339)}
	tools := &fakeTools{results: map[string]any{"get_health": map[string]any{"integrations": []map[string]any{wait}}}}
	c, _, now := newConv(t, tools, 1)
	hhmm := until.Local().Format("15:04")
	got := one(c.handle(context.Background(), msgFrom(1, "/health")))
	if want := "💚 Nothing needs a look\n⏳ indexer slow: waiting until " + hhmm + " (rate limit)"; got != want {
		t.Fatalf("got\n%s", got)
	}
	tools.results["get_health"] = map[string]any{"integrations": []map[string]any{wait,
		{"ref": map[string]string{"type": "indexer", "key": "x"}, "status": "failing", "lastErrorMessage": "timeout"}}}
	got = one(c.handle(context.Background(), msgFrom(1, "/health")))
	if want := "1 thing needs a look\n1. 💔 indexer x: failing · timeout\n⏳ indexer slow: waiting until " + hhmm + " (rate limit)"; got != want {
		t.Fatalf("got\n%s", got)
	}
	*now = until.Add(time.Minute)
	got = one(c.handle(context.Background(), msgFrom(1, "/health")))
	if !strings.HasPrefix(got, "2 things need a look\n") || !strings.Contains(got, ". 💔 indexer slow: backed_off · rate limited") {
		t.Fatalf("a wait that passed needs a look:\n%s", got)
	}
}

func TestLimiterAllowsABurstWarnsOnceAndRefills(t *testing.T) {
	l, now := newLimiter(6), t0 // one a 10 s, a burst of 6
	for i := 0; i < 6; i++ {
		if ok, _ := l.allow(1, now); !ok {
			t.Fatalf("burst %d refused", i)
		}
	}
	if ok, warn := l.allow(1, now); ok || !warn {
		t.Fatal("first refusal warns")
	}
	if ok, warn := l.allow(1, now.Add(time.Second)); ok || warn {
		t.Fatal("later refusals are silent")
	}
	if ok, _ := l.allow(2, now); !ok {
		t.Fatal("users are limited apart")
	}
	if ok, _ := l.allow(1, now.Add(11*time.Second)); !ok {
		t.Fatal("not refilled after 10 s")
	}
	if ok, warn := l.allow(1, now.Add(11*time.Second)); ok || !warn {
		t.Fatal("warns again after an accepted command")
	}
	if one := newLimiter(0); one.burst != 1 || one.perMinute != 1 {
		t.Fatalf("%+v", one)
	}
	if many := newLimiter(60); many.burst != maxBurst {
		t.Fatalf("%+v", many)
	}
}

func TestRateLimitedCommandsAndPresses(t *testing.T) {
	ctx := context.Background()
	c, _, _ := newConv(t, &fakeTools{}, 1)
	c.limit = newLimiter(1)
	if got := one(c.handle(ctx, msgFrom(1, "/help"))); !strings.HasPrefix(got, "lootarr") {
		t.Fatal(got)
	}
	if got := one(c.handle(ctx, msgFrom(1, "/help"))); !strings.HasPrefix(got, "⚠️ Slow down") {
		t.Fatal(got)
	}
	if o, _ := c.handle(ctx, msgFrom(1, "/help")); len(o.replies) != 0 {
		t.Fatal("a second refusal answered")
	}
	o, _ := c.handle(ctx, abi.ChatUpdate{Type: abi.UpdateButton, ChatID: 1, UserID: 1, ButtonID: "b", Data: "t:x"})
	if len(o.replies) != 0 || o.ack == nil || o.ack.Text != "" {
		t.Fatalf("a silent refusal still acknowledges: %+v", o)
	}
	c.limit = newLimiter(1)
	_, _ = c.handle(ctx, msgFrom(1, "/help"))
	o, _ = c.handle(ctx, abi.ChatUpdate{Type: abi.UpdateButton, ChatID: 1, UserID: 1, ButtonID: "b", Data: "t:x"})
	if o.ack.Text != "Slow down a little: too many presses." {
		t.Fatalf("%+v", o.ack)
	}
}

func TestNotificationsFollowTheToggles(t *testing.T) {
	grab := domain.Event{Type: domain.EvGrabSent, Items: []domain.EventItem{{Title: "Dune"}},
		Data: domain.GrabEventData{Downloader: "qb"}}
	if _, _, ok := notification(grab, []string{abi.NotifyImport}, marks.Emoji); ok {
		t.Fatal("grab sent while off")
	}
	m, key, ok := notification(grab, []string{abi.NotifyGrab}, marks.Emoji)
	if !ok || key != "" || texts(m)[0] != "⬇️ Grabbed: Dune" || m.Lines[0][1].Style != abi.StyleBold {
		t.Fatal(texts(m), key, ok)
	}
	bad := domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer", Key: "x"},
		"from": domain.HealthDegraded, "to": domain.HealthFailing, "message": "timeout"}}
	m, key, ok = notification(bad, []string{abi.NotifyHealth}, marks.Emoji)
	if !ok || key != "health:indexer/x" || strings.Join(texts(m), "\n") != "💔 indexer x stopped working (failing)\ntimeout" {
		t.Fatal(texts(m), key, ok)
	}
	for name, ev := range map[string]domain.Event{
		"recovered":       {Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer"}, "from": "failing", "to": "ok"}},
		"still bad":       {Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer"}, "from": "failing", "to": "action_needed"}},
		"the bot itself":  {Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "chatbot"}, "from": "ok", "to": "failing"}},
		"unreadable data": {Type: domain.EvHealthChanged, Data: make(chan int)},
		"not a group":     {Type: domain.EvFileRenamed},
		"a rate limit":    {Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer"}, "from": "ok", "to": "backed_off"}},
	} {
		if _, _, ok := notification(ev, []string{abi.NotifyHealth, abi.NotifyGrab, abi.NotifyImport}, marks.Emoji); ok {
			t.Errorf("%s notified", name)
		}
	}
	waited := domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer", Key: "x"},
		"from": domain.HealthBackedOff, "to": domain.HealthFailing, "message": "timeout"}}
	if _, _, ok := notification(waited, []string{abi.NotifyHealth}, marks.Emoji); !ok {
		t.Fatal("failing after a rate limit is news")
	}
	if _, _, ok := notification(bad, []string{abi.NotifyGrab}, marks.Emoji); ok {
		t.Fatal("health sent while off")
	}
	if !NotifyTypes(domain.EvHealthChanged) || !NotifyTypes(domain.EvImportCompleted) || NotifyTypes(domain.EvItemUpdated) {
		t.Fatal("NotifyTypes")
	}
}

func TestRunnerQueuesNotificationsForEveryUserAndCoalescesHealth(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t, 1)
	f.r.conv.setup.Notify = []string{abi.NotifyHealth}
	_ = f.repo.AddUser(ctx, "phone", 2, t0)
	_ = f.repo.AddUser(ctx, "phone", 1, t0)
	bad := func(msg string) domain.Event {
		return domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer", Key: "x"},
			"from": "ok", "to": "failing", "message": msg}}
	}
	_ = f.r.notify(ctx, bad("one"))
	_ = f.r.notify(ctx, bad("two"))
	_ = f.r.notify(ctx, domain.Event{Type: domain.EvGrabSent})
	p, _ := f.repo.Pending(ctx, "phone")
	if len(p) != 2 || p[0].ChatID != 1 || p[1].ChatID != 2 || texts(p[0].Message)[1] != "two" || !p[0].ExpiresAt.Equal(t0.Add(notifyTTL)) {
		t.Fatalf("%+v", p)
	}
	select {
	case <-f.r.wake:
	default:
		t.Fatal("sender not woken")
	}
	f.r.conv.setup.AllowedUsers = nil
	_ = f.repo.ClearUsers(ctx, "phone")
	if err := f.r.notify(ctx, bad("three")); err != nil {
		t.Fatal("nobody to tell is not an error")
	}
}

func TestServiceFansEventsOutToRunningBots(t *testing.T) {
	st := openRepo(t)
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}})
	ctx := context.Background()
	f := newRunner(t, 7)
	f.r.repo, f.r.conv.repo = st.Chat(), st.Chat()
	f.r.conv.setup.Notify = []string{abi.NotifyGrab}
	l := &live{cancel: func() {}}
	s.running["phone"] = l
	s.OnEvent(ctx, domain.Event{Type: domain.EvGrabSent}) // no runner yet: nothing
	l.runner.Store(f.r)
	s.OnEvent(ctx, domain.Event{Type: domain.EvGrabSent, Items: []domain.EventItem{{Title: "Dune"}}})
	if p, _ := st.Chat().Pending(ctx, "phone"); len(p) != 1 || p[0].ChatID != 7 {
		t.Fatalf("%+v", p)
	}
}

func TestWaitNamesTheDayWhenItIsNotToday(t *testing.T) {
	evening := time.Date(2026, 11, 30, 22, 0, 0, 0, time.Local)
	at := func(y int, m time.Month, d, h, mi int) *time.Time {
		v := time.Date(y, m, d, h, mi, 0, 0, time.Local)
		return &v
	}
	for want, until := range map[string]*time.Time{
		"waiting until 23:30 (rate limit)":            at(2026, 11, 30, 23, 30),
		"waiting until tomorrow 15:06 (rate limit)":   at(2026, 12, 1, 15, 6),
		"waiting until 3 Dec 09:30 (rate limit)":      at(2026, 12, 3, 9, 30),
		"waiting until 29 Nov 09:30 (rate limit)":     at(2026, 11, 29, 9, 30),
		"waiting until 1 Jan 2027 00:05 (rate limit)": at(2027, 1, 1, 0, 5),
		"waiting (rate limit)":                        nil,
	} {
		if got := waitText(until, evening); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestStorageIsToldWithItsOwnEvents(t *testing.T) {
	away := domain.Event{Type: domain.EvStorageAway, Data: domain.StorageEventData{Folders: []domain.AwayFolder{{Path: "/movies", Reason: "is missing"}}}}
	for _, g := range []string{abi.NotifyHealth, "manualAction"} {
		m, _, ok := notification(away, []string{g}, marks.Emoji)
		if !ok || len(m.Lines) != 3 || !strings.Contains(m.Lines[0][1].Text, "/movies") || m.Lines[1][0].Text != "/movies is missing." {
			t.Errorf("%s: %+v %v", g, m, ok)
		}
	}
	back := domain.Event{Type: domain.EvStorageBack, Data: domain.StorageEventData{}}
	if m, _, ok := notification(back, []string{abi.NotifyHealth}, marks.Emoji); !ok || len(m.Lines) == 0 {
		t.Errorf("back: %+v %v", m, ok)
	}
	if _, _, ok := notification(away, []string{abi.NotifyGrab}, marks.Emoji); ok {
		t.Error("not asked for")
	}
	change := domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: domain.StorageHealthType, Key: "folders"},
		"from": "ok", "to": "failing"}}
	if _, _, ok := notification(change, []string{abi.NotifyHealth}, marks.Emoji); ok {
		t.Error("told twice")
	}
}
