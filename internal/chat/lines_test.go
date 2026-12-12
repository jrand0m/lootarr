// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func spansText(spans []abi.ChatSpan) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func TestStatusOfEveryDownloadState(t *testing.T) {
	for _, c := range []struct {
		state  string
		paused bool
		up     int64
		want   string
	}{
		{"downloading", false, 0, marks.StatusDownloading},
		{"stalled", false, 0, marks.StatusStalled},
		{"queued", false, 0, marks.StatusQueued},
		{"downloading", true, 0, marks.StatusPaused},
		{"stalled", true, 0, marks.StatusPaused},
		{"completed", false, 0, marks.StatusCompleted},
		{"completed", true, 0, marks.StatusCompleted},
		{"completed", false, 10, marks.StatusSeeding},
		{"seeding", false, 10, marks.StatusSeeding},
		{"seeding", false, 0, marks.StatusCompleted},
		{"import-pending", false, 0, marks.StatusCompleted},
		{"importing", false, 5, marks.StatusSeeding},
		{"import-blocked", false, 0, marks.StatusCompleted},
		{"imported", false, 0, marks.StatusCompleted},
		{"failed", true, 10, marks.StatusFailed},
		{"checking", false, 0, marks.StatusQueued},
		{"", false, 0, marks.StatusQueued},
	} {
		if got := statusOf(c.state, c.paused, c.up); got != c.want {
			t.Errorf("%s paused=%v up=%d → %s, want %s", c.state, c.paused, c.up, got, c.want)
		}
	}
}

func TestLineOfAClientTorrent(t *testing.T) {
	ep := display.FromRelease("Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", "tv")
	l := lineOf(torrent{Name: "Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", State: "downloading", Progress: 0.04, Speed: 6000, UpSpeed: 3,
		ETA: 54600, Kind: "tv", Handle: "k7m2", Display: &ep, Paused: false})
	want := dlLine{Kind: "tv", Name: "Family Guy S18E02", Progress: 0.04, ETA: 54600, Speed: 6000, UpSpeed: 3, Status: marks.StatusDownloading, Handle: "k7m2"}
	if fmt.Sprint(l) != fmt.Sprint(want) {
		t.Fatalf("%+v", l)
	}
	if got := lineOf(torrent{Name: "Some.Show.S02E07.720p.WEB.h264-GRP", State: "queued", Paused: true}); got.Name != "Some Show S02E07" || got.Status != marks.StatusPaused {
		t.Fatalf("a torrent without a display name is read from its release: %+v", got)
	}
}

func TestRenderLineInOrderWithOnlyTheParts(t *testing.T) {
	base := dlLine{Kind: "tv", Name: "Family Guy S18E02", Progress: 0.04, ETA: 54600, Speed: 6000, UpSpeed: 9000, Handle: "k7m2"}
	for _, c := range []struct {
		status      string
		emoji, text string
	}{
		{marks.StatusDownloading, "📺 🟢 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02 · 15h 10m · 6 kB/s", "▤ ▼ ◧□□□□ k7m2 · Family Guy S18E02 · 15h 10m · 6 kB/s"},
		{marks.StatusSeeding, "📺 🌱 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ▲ ◧□□□□ k7m2 · Family Guy S18E02"},
		{marks.StatusStalled, "📺 🟠 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ∅ ◧□□□□ k7m2 · Family Guy S18E02"},
		{marks.StatusQueued, "📺 ⚪ 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ○ ◧□□□□ k7m2 · Family Guy S18E02"},
		{marks.StatusPaused, "📺 ⏸️ 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ‖ ◧□□□□ k7m2 · Family Guy S18E02"},
		{marks.StatusCompleted, "📺 🏁 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ● ◧□□□□ k7m2 · Family Guy S18E02"},
		{marks.StatusFailed, "📺 ❌ 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02", "▤ ✗ ◧□□□□ k7m2 · Family Guy S18E02"},
	} {
		l := base
		l.Status = c.status
		for f, want := range map[marks.Family]string{marks.Emoji: c.emoji, marks.Text: c.text} {
			spans := renderLine(l, f)
			if got := spansText(spans); got != want {
				t.Errorf("%s %s: %q", c.status, f, got)
			}
			if spans[3].Style != abi.StyleBold || spans[3].Text != "Family Guy S18E02" || spans[1].Style != abi.StyleCode ||
				spans[1].Text != "k7m2" {
				t.Errorf("name bold, handle code: %+v", spans)
			}
			for _, w := range []string{"downloading", "seeding", "stalled", "queued", "paused", "completed", "failed"} {
				if strings.Contains(spansText(spans), w) {
					t.Errorf("a status word: %q", spansText(spans))
				}
			}
		}
	}
	other := dlLine{Name: "Some Show S02E07", Progress: 0.7, ETA: 0, Speed: 0, Status: marks.StatusDownloading}
	spans := renderLine(other, marks.Emoji)
	if got := spansText(spans); got != "📦 🟢 🟩🟩🟩🟨⬜ ···· · Some Show S02E07" {
		t.Fatalf("no handle, no unknown ETA or speed: %q", got)
	}
	if spans[1].Style != abi.StyleCode || spans[1].Text != "····" {
		t.Fatalf("no handle keeps its column: %+v", spans[1])
	}
	if got := spansText(renderLine(other, marks.Text)); got != "◇ ▼ ■■■◧□ ···· · Some Show S02E07" {
		t.Fatalf("the same placeholder in character art: %q", got)
	}
	for kind, mark := range map[string]string{"movie": "🎬 ", "music": "🎵 ", "book": "📚 ", "": "📦 ", "weird": "📦 "} {
		if got := spansText(renderLine(dlLine{Kind: kind, Name: "X", Status: marks.StatusQueued}, marks.Emoji)); !strings.HasPrefix(got, mark+"⚪ ") || !strings.HasSuffix(got, " · X") {
			t.Errorf("%s: %q", kind, got)
		}
	}
}

func TestTheSummaryIsMarksAndCounts(t *testing.T) {
	st := torrentStatus{Total: 704, Counts: map[string]int{"downloading": 31, "seeding": 2, "stalled": 12, "queued": 45, "completed": 599,
		"failed": 1, "paused": 4, "import-pending": 10}, DownSpeed: 6000, UpSpeed: 1_000_000}
	want := "🌱 2 · 🟢 31 · 🟠 12 · ⚪ 45 · ⏸️ 4 · 🏁 599 · ❌ 1 · 10 other · ↓ 6 kB/s · ↑ 1.0 MB/s"
	got := summaryLine(st, marks.Emoji)
	if len(got) != 1 || got[0].Style != abi.StyleBold || got[0].Text != want {
		t.Fatalf("%+v", got)
	}
	text := spansText(summaryLine(torrentStatus{Total: 3, Counts: map[string]int{"downloading": 1, "completed": 2}}, marks.Text))
	if text != "▼ 1 · ● 2" {
		t.Fatalf("counts above zero only: %q", text)
	}
	if got := spansText(summaryLine(torrentStatus{}, marks.Emoji)); got != "No torrents listed" {
		t.Fatal(got)
	}
}

func TestFitLinesStopsBeforeTheLimitAndCountsTheRest(t *testing.T) {
	head := [][]abi.ChatSpan{line(bold("summary"))}
	tail := [][]abi.ChatSpan{line(plain("⚠️ Last known state: cannot reach qbittorrent"))}
	var lines [][]abi.ChatSpan
	for i := range 700 {
		lines = append(lines, line(plain(fmt.Sprintf("🟩 line %03d ", i)), bold(strings.Repeat("x", 40))))
	}
	got := fitLines(head, lines, tail, 700, 4096)
	if n := linesLen(got); n > 4096 {
		t.Fatalf("%d units", n)
	}
	shown := len(got) - len(head) - len(tail) - 1
	more := spansText(got[len(got)-2])
	if more != fmt.Sprintf("+%d more", 700-shown) || spansText(got[len(got)-1]) != spansText(tail[0]) || shown < 60 {
		t.Fatalf("%d shown, %q", shown, more)
	}
	abc := [][]abi.ChatSpan{line(plain("abc")), line(plain("abc")), line(plain("abc"))}
	if exact := fitLines(head, abc, nil, 3, 19); len(exact) != 4 || spansText(exact[3]) != "abc" {
		t.Fatalf("a message exactly at the limit fits: %d", len(exact))
	}
	if none := fitLines(head, abc, nil, 3, 1); len(none) != 2 || spansText(none[1]) != "+3 more" {
		t.Fatalf("a limit below the head keeps no line: %v", none)
	}
	if over := fitLines(head, abc, nil, 3, 18); len(over) != 2 || spansText(over[1]) != "+3 more" {
		t.Fatalf("one unit over drops lines: %v", over)
	}
	few := fitLines(head, lines[:3], nil, 3, 4096)
	if len(few) != 4 || spansText(few[3]) != spansText(lines[2]) {
		t.Fatalf("everything fits, no +N more: %d", len(few))
	}
	cut := fitLines(head, lines[:3], nil, 10, 4096)
	if spansText(cut[len(cut)-1]) != "+7 more" {
		t.Fatalf("the rest of the total: %q", spansText(cut[len(cut)-1]))
	}
}

func TestTheSmallestAmountsStillShow(t *testing.T) {
	if got := statusOf("completed", false, 1); got != marks.StatusSeeding {
		t.Fatalf("one byte a second up is seeding: %s", got)
	}
	l := dlLine{Name: "x", Progress: 0.5, ETA: 1, Speed: 1, Status: marks.StatusDownloading}
	if got := spansText(renderLine(l, marks.Emoji)); got != "📦 🟢 🟩🟩🟨⬜⬜ ···· · x · <1m · 1 B/s" {
		t.Fatalf("%q", got)
	}
	st := torrentStatus{Total: 2, Counts: map[string]int{"queued": 1}, DownSpeed: 1, UpSpeed: 1}
	if got := spansText(summaryLine(st, marks.Emoji)); got != "⚪ 1 · 1 other · ↓ 1 B/s · ↑ 1 B/s" {
		t.Fatalf("%q", got)
	}
}

func TestTheLegendNamesEveryStatusMark(t *testing.T) {
	want := "Marks: 🟢 downloading · 🌱 seeding · 🟠 stalled · ⚪ queued · ⏸️ paused · 🏁 completed · ❌ failed · 🧹 removed · 🧲 magnet link"
	if got := spansText(legendLine(marks.Emoji)); got != want {
		t.Fatal(got)
	}
	if got := spansText(legendLine(marks.Text)); got != "Marks: ▼ downloading · ▲ seeding · ∅ stalled · ○ queued · ‖ paused · ● completed · ✗ failed · ⊟ removed · ∩ magnet link" {
		t.Fatal(got)
	}
}

func TestWarningsAndRefusalsCarryTheirMark(t *testing.T) {
	if got := texts(warnSay(marks.Emoji, "Cannot read it.")); len(got) != 1 || got[0] != "⚠️ Cannot read it." {
		t.Fatal(got)
	}
	if got := texts(refusedSay(marks.Text, "Refused.")); len(got) != 1 || got[0] != "⊘ Refused." {
		t.Fatal(got)
	}
}
