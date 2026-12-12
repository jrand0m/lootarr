// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func helpSamples() []sample {
	said := func(cmd string) func(t *testing.T, f marks.Family) abi.ChatMessage {
		return func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _, _ := newConv(t, &fakeTools{}, 1)
			c.family = f
			o, err := c.handle(t.Context(), msgFrom(1, cmd))
			if err != nil || len(o.replies) != 1 {
				t.Fatalf("%s: %v", cmd, err)
			}
			return o.replies[0].msg
		}
	}
	return []sample{
		{typ: "help", name: "typical", title: "Help · the commands and the marks", render: said("/help")},
		{typ: "help", name: "start", title: "Start · hello and the commands", render: said("/start")},
	}
}

func init() { sampleSets = append(sampleSets, helpSamples) }

func texts(m abi.ChatMessage) []string {
	var out []string
	for _, l := range m.Lines {
		var b strings.Builder
		for _, s := range l {
			b.WriteString(s.Text)
		}
		out = append(out, b.String())
	}
	return out
}

func TestUnits(t *testing.T) {
	for in, want := range map[int64]string{5: "5 B/s", 1500: "2 kB/s", 3_200_000: "3.2 MB/s", 2_500_000_000: "2.5 GB/s"} {
		if got := rate(in); got != want {
			t.Errorf("rate(%d) = %s", in, got)
		}
	}
	const m, h, d, w = 60, 3600, 86400, 604800
	for in, want := range map[int64]string{
		2*w + 1*m: "2w 01m", 9*h + 5*m: "09h 05m", 3*d + 4*h + 20*m: "3d 04h", 15*h + 10*m: "15h 10m", 1*h + 2*m: "01h 02m",
		45 * m: "45m", 7 * m: "07m", 59: "<1m", 0: "<1m", 60: "01m", 119: "01m", d: "1d", w + 6*d + 23*h + 59*m: "1w 6d",
		10*h + 59: "10h", 2*w + 3*d + 4*h: "2w 3d", d + 30*m + 59: "1d 30m", 12 * w: "12w",
	} {
		if got := eta(in); got != want {
			t.Errorf("eta(%d) = %s", in, got)
		}
	}
}

func TestFixedMessages(t *testing.T) {
	want := []string{"lootarr", ""}
	for _, c := range [][2]string{
		{"/search TEXT", "find movies, series and music to add"},
		{"/movie TEXT", "find a movie"},
		{"/tv TEXT", "find a series"},
		{"/music TEXT", "find an artist or album"},
		{"/status", "what the download clients are doing"},
		{"/info HANDLE", "one download's card: its facts and what you can do with it"},
		{"/pause HANDLE", "pause one of lootarr's downloads"},
		{"/resume HANDLE", "resume a paused download"},
		{"/prioritise HANDLE", "put a download first and rescue it when it starves (also /priority, /prio; text works too)"},
		{"/remove TEXT", "remove something from lootarr"},
		{"/cleanup", "clear finished and given-up torrents out of the download client, group by group"},
		{"/health", "what needs a look"},
		{"/pair CODE", "pair this account with a code from lootarr"},
		{"/unpair", "stop using the bot from this account"},
		{"/help", "this list"},
	} {
		want = append(want, c[0], c[1], "")
	}
	want = append(want, "Marks:", "🟢 downloading · 🌱 seeding · 🟠 stalled · ⚪ queued · ⏸️ paused · 🏁 completed · ❌ failed · 🧹 removed · 🧲 magnet link")
	help := helpMessage(marks.Emoji)
	if h := texts(help); strings.Join(h, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(h, "\n"))
	}
	if help.Lines[1] == nil || len(help.Lines[1]) != 0 || help.Lines[4] == nil || len(help.Lines[4]) != 0 {
		t.Fatalf("a paragraph between commands is an empty line: %+v", help.Lines[4])
	}
	h := texts(helloMessage())
	if h[0] != "Hello from lootarr" || h[len(h)-1] != "Send /help to see what the marks mean." || h[len(h)-3] != "this list" || h[len(h)-2] != "" {
		t.Fatal(h)
	}
	if m := help.Lines[26]; len(m) != 1 || m[0].Style != abi.StyleCode || m[0].Text != "/prioritise HANDLE" {
		t.Fatalf("a command is a code line of its own: %+v", m)
	}
	if m := help.Lines[27]; len(m) != 1 || m[0].Style != "" {
		t.Fatalf("its explanation is plain, on the next line: %+v", m)
	}
	if n := linesLen(help.Lines); n > platform.Text {
		t.Fatalf("help is %d characters", n)
	}
	if p := texts(privateMessage()); !strings.Contains(p[0], "private") || p[1] != "/pair CODE" {
		t.Fatal(p)
	}
	long := strings.Repeat("x", 500)
	if n := len([]rune(plain(long).Text)); n != maxSpan+1 {
		t.Fatalf("span not bounded: %d", n)
	}
}

func TestAReleaseAgeIsInDays(t *testing.T) {
	for in, want := range map[int]string{-1: "today", 0: "today", 1: "1d", 14: "2w", 15: "2w 1d"} {
		if got := ageText(in); got != want {
			t.Errorf("ageText(%d) = %s", in, got)
		}
	}
}

func TestUnitBoundaries(t *testing.T) {
	for in, want := range map[int64]string{999: "999 B/s", 1000: "1 kB/s", 1_000_000: "1.0 MB/s", 1_000_000_000: "1.0 GB/s",
		1_000_000_000_000: "1.0 TB/s", 999_999_999_999: "1000.0 GB/s"} {
		if got := rate(in); got != want {
			t.Errorf("rate(%d) = %s", in, got)
		}
	}
	for in, want := range map[int64]string{59: "<1m", 60: "01m", 3600: "01h", 86400: "1d", 604800: "1w"} {
		if got := eta(in); got != want {
			t.Errorf("eta(%d) = %s", in, got)
		}
	}
}

func TestSpansKeepToOneLine(t *testing.T) {
	for _, s := range []abi.ChatSpan{plain("a\nb"), bold("a\nb"), code("a\nb")} {
		if s.Text != "a b" {
			t.Errorf("%q", s.Text)
		}
	}
}
