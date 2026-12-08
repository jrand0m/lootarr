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
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// labelled is a display name as the library names a download.
func labelled(name, kind string, l display.Labels) *display.Display {
	d := display.Merge(display.FromRelease(name, domain.MediaKind(kind)), l)
	return &d
}

// mixedStatus is a busy client: every status, kind and naming case.
func mixedStatus() torrentStatus {
	return torrentStatus{
		Items: []torrent{
			{Name: "Family.Guy.S18E02.1080p.WEB.h264-GRP", Kind: "tv", State: "downloading", Progress: 0.04, ETA: 54600, Speed: 6000, DownloadID: 1, Handle: "k7m2"},
			{Name: "The.Expanse.S03.1080p.BluRay.x264-GRP", Kind: "tv", State: "downloading", Progress: 0.37, ETA: 3720, Speed: 2_100_000, DownloadID: 2, Handle: "p4xw"},
			{Name: "Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1-GRP", Kind: "movie", State: "stalled", Progress: 0.62, DownloadID: 3, Handle: "h8rt",
				Display: labelled("Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1-GRP", "movie", display.Labels{Title: "Dune: Part Two", Year: 2024})},
			{Name: "Radiohead-OK_Computer-24BIT-WEB-FLAC-2017-GRP", Kind: "music", State: "queued", DownloadID: 4, Handle: "a2bc",
				Display: labelled("Radiohead-OK_Computer-24BIT-WEB-FLAC-2017-GRP", "music", display.Labels{Artist: "Radiohead", Album: "OK Computer"})},
			{Name: "Example.2021.1080p.WEB-DL-GRP", Kind: "movie", State: "downloading", Progress: 0.5, Paused: true, DownloadID: 5, Handle: "m9n3"},
			{Name: "ubuntu-24.04-desktop-amd64.iso", State: "seeding", Progress: 1, UpSpeed: 1_000_000},
			{Name: "[GRP] some random pack {v2}", State: "completed", Progress: 1},
			{Name: "Some.Show.S02E07.720p.WEB.h264-GRP", Kind: "tv", State: "failed", Progress: 0.81, DownloadID: 6, Handle: "q5rs"},
			{Name: "Another.Film.1999.1080p.BluRay-GRP", Kind: "movie", State: "imported", Progress: 1, DownloadID: 7, Handle: "t6uv"},
			{Name: "Family.Guy.S18E03E04.1080p.WEB.h264-GRP", Kind: "tv", State: "downloading", Progress: 0.21, ETA: 600, Speed: 300_000, DownloadID: 8, Handle: "w7xy"},
		},
		Total: 693, Counts: map[string]int{"downloading": 31, "seeding": 2, "stalled": 12, "queued": 45, "completed": 599, "failed": 1, "checking": 3},
		DownSpeed: 6000, UpSpeed: 1_000_000,
	}
}

// renderStatus is /status as the bot answers it for st.
func renderStatus(t *testing.T, f marks.Family, st torrentStatus, setup abi.ChatSetup) abi.ChatMessage {
	t.Helper()
	tools := &fakeTools{results: map[string]any{"list_client_torrents": st}}
	c, _, _ := newConv(t, tools, 1)
	c.family, c.setup.MaxText = f, setup.MaxText
	m, err := c.statusView(t.Context(), msgFrom(1, "/status"))
	if err != nil {
		t.Fatal(err)
	}
	if a := tools.args["list_client_torrents"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[limit:10]" {
		t.Fatalf("one read of ten lines: %v", a)
	}
	return m
}

func one10(name string, state string, progress float64, eta, speed int64) torrent {
	return torrent{Name: name, Kind: "movie", State: state, Progress: progress, ETA: eta, Speed: speed, DownloadID: 1, Handle: "k7m2"}
}

func statusSamples() []sample {
	st := func(items ...torrent) torrentStatus {
		out := torrentStatus{Items: items, Total: len(items), Counts: map[string]int{}}
		for _, t := range items {
			out.Counts[t.State]++
			out.DownSpeed += t.Speed
		}
		return out
	}
	many := mixedStatus()
	many.Total, many.Counts = 700, map[string]int{"downloading": 40, "queued": 660}
	unreachable := st(one10("Example.2021.1080p.WEB-DL-GRP", "downloading", 0.5, 0, 0))
	unreachable.Items[0].Stale, unreachable.Unreachable = true, []string{"box"}
	long := "A.Very.Long.Title.That.Goes.On.And.On.Well.Past.What.A.Phone.Shows.On.One.Line.2019.1080p.WEB-DL-GRP"
	cases := []struct {
		name, title string
		st          torrentStatus
	}{
		{"mixed", "Status · every status and kind", mixedStatus()},
		{"empty", "Status · nothing in the clients", torrentStatus{Counts: map[string]int{}}},
		{"unreachable", "Status · a client cannot be reached", unreachable},
		{"edge-long-title", "Status · a very long title", st(one10(long, "downloading", 0.3, 600, 1_000_000))},
		{"edge-0", "Status · nothing received yet", st(one10("Example.2021.1080p.WEB-DL-GRP", "downloading", 0, 0, 0))},
		{"edge-100", "Status · all received", st(one10("Example.2021.1080p.WEB-DL-GRP", "completed", 1, 0, 0))},
		{"edge-steps", "Status · the bar's steps", st(
			one10("First.2001.1080p-GRP", "downloading", 0.19, 60, 1000),
			one10("Second.2002.1080p-GRP", "downloading", 0.20, 60, 1000),
			one10("Third.2003.1080p-GRP", "downloading", 0.21, 60, 1000),
			one10("Fourth.2004.1080p-GRP", "downloading", 0.99, 60, 1000))},
		{"edge-no-eta", "Status · receiving with no time left known", st(one10("Example.2021.1080p.WEB-DL-GRP", "downloading", 0.4, 0, 500_000))},
		{"many", "Status · 700 torrents", many},
	}
	out := make([]sample, 0, len(cases))
	for _, c := range cases {
		out = append(out, sample{typ: "status", name: c.name, title: c.title,
			render: func(t *testing.T, f marks.Family) abi.ChatMessage { return renderStatus(t, f, c.st, abi.ChatSetup{}) }})
	}
	return out
}

func init() { sampleSets = append(sampleSets, statusSamples) }

func TestTheStatusLineOfAnEpisode(t *testing.T) {
	m := renderStatus(t, marks.Emoji, mixedStatus(), abi.ChatSetup{})
	got := texts(m)
	if got[1] != "📺 🟢 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02 · 15h 10m · 6 kB/s" {
		t.Fatalf("%q", got[1])
	}
	if h := m.Lines[1][1]; h.Style != abi.StyleCode || h.Text != "k7m2" {
		t.Fatalf("the handle is a code span: %+v", h)
	}
	want := "🌱 2 · 🟢 31 · 🟠 12 · ⚪ 45 · 🏁 599 · ❌ 1 · 3 other · ↓ 6 kB/s · ↑ 1.0 MB/s"
	if got[0] != want || m.Lines[0][0].Style != abi.StyleBold {
		t.Fatalf("the summary is marks and counts in order:\n%s", got[0])
	}
	for _, l := range got[1:] {
		for _, w := range []string{"downloading", "seeding", "stalled", "queued", "completed", "failed"} {
			if strings.Contains(l, w) {
				t.Errorf("a line shows its status by mark only: %q", l)
			}
		}
	}
	if l := strings.Join(labels(m), "|"); got[len(got)-1] != "+683 more" ||
		l != "ℹ️ k7m2|ℹ️ p4xw|ℹ️ h8rt|ℹ️ a2bc|ℹ️ m9n3|ℹ️ q5rs|ℹ️ t6uv|ℹ️ w7xy|🔄 Refresh" || len(m.Buttons) != 3 || len(m.Buttons[0]) != 4 {
		t.Fatalf("%q %q", got[len(got)-1], l)
	}
}

func TestTheCharacterArtStatusHasNoEmoji(t *testing.T) {
	emoji, text := marks.Glyphs(marks.Emoji), marks.Glyphs(marks.Text)
	for _, st := range []torrentStatus{mixedStatus(), {Unreachable: []string{"box"}}} {
		m := renderStatus(t, marks.Text, st, abi.ChatSetup{})
		all := strings.Join(messageTexts(m), "\n")
		for g := range emoji {
			if _, shared := text[g]; !shared && strings.Contains(all, g) {
				t.Errorf("emoji %q in the character-art status:\n%s", g, all)
			}
		}
	}
}

func TestStatusStaysWithinTheTextLimit(t *testing.T) {
	long := strings.Repeat("Ünïcødé.Title.😀.", 12) + "2020.1080p-GRP"
	for _, n := range []int{0, 1, 9, 10, 11, 100, 1000} {
		st := torrentStatus{Total: n, Counts: map[string]int{"downloading": n}, Unreachable: []string{"box", "nas"}}
		for i := range min(n, statusLimit) {
			st.Items = append(st.Items, torrent{Name: long, Kind: "movie", State: "downloading", Progress: 0.5, ETA: 99999, Speed: 9_999_999,
				DownloadID: int64(i + 1), Handle: "k7m2"})
		}
		for _, limit := range []int{0, 600} {
			m := renderStatus(t, marks.Emoji, st, abi.ChatSetup{MaxText: limit})
			if got, max := linesLen(m.Lines), cmpOr(limit, platform.Text); got > max {
				t.Errorf("%d torrents, limit %d: %d units", n, limit, got)
			}
			shown := 0
			for _, l := range texts(m) {
				if strings.Contains(l, "k7m2") {
					shown++
				}
			}
			if more := n - shown; more > 0 && !strings.Contains(strings.Join(texts(m), "\n"), fmt.Sprintf("+%d more", more)) {
				t.Errorf("%d torrents, %d shown, limit %d: no +%d more", n, shown, limit, more)
			}
		}
	}
}

func cmpOr(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

func TestStatusNotesAndEmptiness(t *testing.T) {
	if got := texts(renderStatus(t, marks.Emoji, torrentStatus{}, abi.ChatSetup{})); strings.Join(got, "\n") != "No torrents in the download clients" {
		t.Fatalf("%q", got)
	}
	got := texts(renderStatus(t, marks.Text, torrentStatus{Unreachable: []string{"box", "nas"}}, abi.ChatSetup{}))
	if strings.Join(got, "\n") != "No torrents listed\n△ Last known state: cannot reach box, nas" {
		t.Fatalf("%q", got)
	}
}
