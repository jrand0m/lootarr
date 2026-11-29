package chat

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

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

func TestStatusMessageSummarisesAndListsDownloads(t *testing.T) {
	items := []download{
		{Title: "Dune‮ (2021)", State: "downloading", Progress: 0.456, Speed: 2_100_000, ETA: 3720},
		{Title: "Song", State: "downloading", Progress: 0.1, Speed: 900, ETA: 59},
		{Title: "Show S01", State: "queued"},
		{Title: "Odd", State: "seeding"},
	}
	got := texts(statusMessage(items, true, []string{"box"}))
	want := []string{
		"2 downloading · 1 queued · 1 other · ⬇️ 2.1 MB/s",
		"Dune  (2021) · 46% · 2.1 MB/s · 1h 2m · downloading",
		"Song · 10% · 900 B/s · 59s · downloading",
		"Show S01 · 0% · queued",
		"Odd · 0% · seeding",
		"… more in lootarr",
		"⚠️ Last known state: cannot reach box",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if m := statusMessage(nil, false, nil); len(m.Lines) != 1 || texts(m)[0] != "Nothing in the queue" {
		t.Fatal(texts(m))
	}
	if m := statusMessage(items[:1], false, nil); m.Lines[0][0].Style != abi.StyleBold || m.Lines[1][0].Style != abi.StyleBold {
		t.Fatal("titles and summary are bold")
	}
}

func TestUnits(t *testing.T) {
	for in, want := range map[int64]string{5: "5 B/s", 1500: "2 kB/s", 3_200_000: "3.2 MB/s", 2_500_000_000: "2.5 GB/s"} {
		if got := rate(in); got != want {
			t.Errorf("rate(%d) = %s", in, got)
		}
	}
	for in, want := range map[int64]string{30: "30s", 600: "10m", 7380: "2h 3m", 90000: "1d 1h"} {
		if got := eta(in); got != want {
			t.Errorf("eta(%d) = %s", in, got)
		}
	}
}

func TestFixedMessages(t *testing.T) {
	if h := texts(helloMessage()); h[0] != "Hello from lootarr 👍" || h[2] != "/status what is downloading" {
		t.Fatal(h)
	}
	if h := texts(helpMessage()); h[0] != "lootarr" || len(h) != 2+len(commandHelp) {
		t.Fatal(h)
	}
	if p := texts(privateMessage()); !strings.Contains(p[0], "private") || p[1] != "/pair CODE" {
		t.Fatal(p)
	}
	long := strings.Repeat("x", 500)
	if n := len([]rune(plain(long).Text)); n != maxSpan+1 {
		t.Fatalf("span not bounded: %d", n)
	}
}
