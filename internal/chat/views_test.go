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

func TestStatusMessageSummarisesTheClientsTorrents(t *testing.T) {
	st := torrentStatus{
		Items: []torrent{
			{Name: "Dune\u202e (2021)", State: "downloading", Progress: 0.456, Speed: 2_100_000, ETA: 3720, Kind: "movie"},
			{Name: "debian.iso", State: "seeding", Progress: 1, UpSpeed: 40_000},
			{Name: "Show S01", State: "stalled", Progress: 0.2, Kind: "tv"},
			{Name: "Odd", State: "checking"},
		},
		Total: 14, Counts: map[string]int{"downloading": 4, "seeding": 2, "stalled": 1, "queued": 3, "checking": 1, "completed": 3},
		DownSpeed: 3_200_000, UpSpeed: 40_000, Unreachable: []string{"box"},
	}
	got := texts(statusMessage(st))
	want := []string{
		"4 downloading · 2 seeding · 1 stalled · 3 queued · 3 completed · 1 other · ↓ 3.2 MB/s · ↑ 40 kB/s",
		"🎬 Dune  (2021) · 46% · 2.1 MB/s · 1h 2m · downloading",
		"debian.iso · 100% · ↑ 40 kB/s · seeding",
		"📺 Show S01 · 20% · stalled",
		"Odd · 0% · checking",
		"+10 more",
		"⚠️ Last known state: cannot reach box",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if m := statusMessage(torrentStatus{}); len(m.Lines) != 1 || texts(m)[0] != "No torrents in the download clients" {
		t.Fatal(texts(m))
	}
	m := statusMessage(torrentStatus{Items: st.Items[:1], Total: 1, Counts: map[string]int{"downloading": 1}})
	if m.Lines[0][0].Style != abi.StyleBold || m.Lines[1][1].Style != abi.StyleBold || len(m.Lines) != 2 {
		t.Fatalf("summary and titles are bold, nothing more: %v", texts(m))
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
	if h := texts(helloMessage()); h[0] != "Hello from lootarr 👍" || h[2] != "/search TEXT find movies, series and music to add" {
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
