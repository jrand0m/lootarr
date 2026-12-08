// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// episode is lootarr's download of one episode as the clients list it.
func episode(state string, progress float64) torrent {
	return torrent{Name: "Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", Kind: "tv", State: state, Progress: progress, DownloadID: 1,
		Handle: "k7m2", Display: labelled("Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", "tv", display.Labels{Title: "Family Guy"})}
}

// storedEpisode is the same download as lootarr keeps it.
func storedEpisode(state string) stored {
	active := t0.Add(-3 * time.Minute)
	return stored{ID: 1, Downloader: "qbittorrent", Protocol: "torrent", Kind: "tv", Title: "Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]",
		Handle: "k7m2", State: state, Size: 1_200_000_000, Downloaded: 600_000_000, Ratio: 0.4, Peers: 40,
		AddedAt: t0.Add(-(2*24 + 3) * time.Hour), LastActivityAt: &active}
}

// rescueView is the rescue's view of the download, not prioritised.
func rescueView() *rescuer.View {
	scraped, at := 230, t0.Add(-5*time.Minute)
	return &rescuer.View{DownloadID: 1, Quality: "WEB 1080p", QueuePosition: 3,
		Seeders: rescuer.Seeders{Connected: 12, Scraped: &scraped, ScrapedAt: &at}}
}

// cardWorld is fake tools that answer the card's three reads.
func cardWorld(t *testing.T, f marks.Family, tr torrent, s stored, l rescuer.Listing) (*conv, *fakeTools) {
	t.Helper()
	c, tools := newDownloadConv(t, f, tr)
	tools.results["get_download"], tools.results["list_priorities"] = s, l
	tools.results["remove_download"] = map[string]any{}
	tools.results["prioritize_download"] = map[string]any{"priority": map[string]any{"id": 12, "downloadId": 1}}
	return c, tools
}

func cardOf(t *testing.T, c *conv, from *action) abi.ChatMessage {
	t.Helper()
	m, err := c.cardView(t.Context(), msgFrom(1, ""), action{Kind: actCard, Download: 1, From: from})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheCardOfADownloadingEpisode(t *testing.T) {
	tr := episode("downloading", 0.04)
	tr.Speed, tr.UpSpeed, tr.ETA = 6000, 1000, 54600
	c, tools := cardWorld(t, marks.Emoji, tr, storedEpisode("downloading"), rescuer.Listing{Download: rescueView(),
		Eligible: &rescuer.Eligibility{OK: true}})
	m := cardOf(t, c, &action{Kind: actRefresh})
	want := []string{
		"📺 🟢 🟨⬜⬜⬜⬜ k7m2 · Family Guy S18E02 · 15h 10m · 6 kB/s",
		"Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]",
		"WEB 1080p · 1.2 GB · 600.0 MB done",
		"qbittorrent · position 3 in the queue",
		"12 seeders · 40 peers · 230 on the trackers 05m ago",
		"↓ 6 kB/s · ↑ 1 kB/s · 15h 10m left",
		"Added 27 Nov 09:00 (2d 03h ago) · active 03m ago",
	}
	if got := strings.Join(texts(m), "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", got)
	}
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|📌 Prioritise|🗑️ Remove|‹ Back" {
		t.Fatal(got)
	}
	if m.Photo != nil {
		t.Fatal("no picture known, no photo")
	}
	for _, read := range []string{"get_download", "list_client_torrents", "list_priorities"} {
		if a := tools.args[read]; len(a) != 1 || fmt.Sprint(a[0]) != map[string]string{"get_download": "map[id:1]",
			"list_client_torrents": "map[downloadIds:[1]]", "list_priorities": "map[downloadId:1]"}[read] {
			t.Errorf("%s: %v", read, a)
		}
	}
}

func TestTheCardShowsOnlyWhatApplies(t *testing.T) {
	s := storedEpisode("seeding")
	s.LastActivityAt, s.Size, s.Downloaded, s.Protocol = nil, 0, 0, "usenet"
	tr := episode("seeding", 1)
	tr.UpSpeed = 2000
	k := card{t: tr, d: s, where: "box"}
	got := strings.Join(texts(message(cardLines(k, marks.Text, t0)...)), "\n")
	want := "▤ ▲ ■■■■■ k7m2 · Family Guy S18E02\nFamily.Guy.S18E02.1080p.WEB.x264-TBS[TGx]\nqbittorrent\n↑ 2 kB/s\nRatio 0.4\nAdded 27 Nov 09:00 (2d 03h ago)"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	k.d.AddedAt, k.d.Downloader, k.d.Title, k.t.UpSpeed = time.Time{}, "", "", 0
	k.t.State = "failed"
	if got := texts(message(cardLines(k, marks.Emoji, t0)...)); len(got) != 1 {
		t.Fatalf("nothing more known: %q", got)
	}
	k.t.State, k.v = "completed", &rescuer.View{NoQueue: true}
	has(t, message(cardLines(k, marks.Emoji, t0)...), "no queue", "Ratio 0.4")
	k.v = &rescuer.View{}
	lacks(t, message(cardLines(k, marks.Emoji, t0)...), "queue", "seeders")
}

func TestTheCardsNotes(t *testing.T) {
	k := card{t: episode("stalled", 0.5), d: storedEpisode("stalled"), where: "qbittorrent", el: &rescuer.Eligibility{Reason: "held"}}
	k.t.Stale, k.d.Held, k.d.StatusReason = true, true, "No connections"
	got := texts(message(cardLines(k, marks.Emoji, t0)...))
	tail := strings.Join(got[len(got)-4:], "\n")
	if tail != "This download is on hold.\n⚠️ Last known state: cannot reach qbittorrent\nℹ️ On hold\n⚠️ No connections" {
		t.Fatalf("got\n%s", tail)
	}
	k.d.Held, k.d.Category = false, "hold"
	has(t, message(cardLines(k, marks.Text, t0)...), "ⓘ On hold", "△ No connections")
	k.v = &rescuer.View{ID: 4, Step: "more_seeders"}
	m := message(cardLines(k, marks.Emoji, t0)...)
	has(t, m, "📌 Priority · more seeders")
	lacks(t, m, "on hold.")
	k.v.Step = "odd"
	has(t, message(cardLines(k, marks.Text, t0)...), "⇈ Priority")
}

func TestAPictureMakesTheCardACaptionThatFits(t *testing.T) {
	tr := episode("downloading", 0.5)
	tr.Picture = "https://image.example/poster.jpg"
	s := storedEpisode("downloading")
	s.Title = strings.Repeat("Very.Long.Release.Name.", 5)
	c, _ := cardWorld(t, marks.Emoji, tr, s, rescuer.Listing{})
	m := cardOf(t, c, nil)
	if m.Photo == nil || m.Photo.Source != tr.Picture || m.Photo.Keep {
		t.Fatalf("%+v", m.Photo)
	}
	lines := [][]abi.ChatSpan{line(plain("head")), line(plain(strings.Repeat("r", 60))), line(plain("tail"))}
	fit := fitCaption(lines, 40)
	if linesLen(fit) > 40 || !strings.HasSuffix(texts(message(fit...))[1], "…") || texts(message(fit...))[2] != "tail" {
		t.Fatalf("the release name is cut first: %q (%d)", texts(message(fit...)), linesLen(fit))
	}
	if fit := fitCaption(lines, linesLen(lines)); texts(message(fit...))[1] != strings.Repeat("r", 60) {
		t.Fatal("a text at the limit stays whole")
	}
	if one := fitCaption(lines[:1], 1); len(one) != 1 {
		t.Fatal("a single line is left as it is")
	}
	two := [][]abi.ChatSpan{line(plain("head")), line(abi.ChatSpan{Text: "abc\ndefghij"})} // a raw name: its newline goes too
	for _, c := range []struct {
		limit int
		want  string
	}{
		{linesLen(two) - 1, "abc defgh…"}, // one over: one rune and the cut mark make room
		{1, "…"},                          // far over: only the cut mark is left
	} {
		if got := texts(message(fitCaption(two, c.limit)...))[1]; got != c.want {
			t.Errorf("limit %d: %q, want %q", c.limit, got, c.want)
		}
	}
}

func TestTheCardsSmallestFacts(t *testing.T) {
	if sizeText(1) != "1 B" || doneText(1) != "1 B done" || sizeText(0) != "" || doneText(0) != "" {
		t.Error("one byte is a size; none is not shown")
	}
	k := card{d: stored{Protocol: "torrent", Peers: 2}, v: &rescuer.View{QueuePosition: 1, Seeders: rescuer.Seeders{Connected: 1}}}
	if got := k.queueText(); got != "position 1 in the queue" {
		t.Error(got)
	}
	scraped := 5
	k.v.Seeders.Scraped = &scraped
	if got := k.swarmText(t0); got != "1 seeders · 2 peers" {
		t.Errorf("a count without its time is left out: %q", got)
	}
	l := dlLine{Status: marks.StatusDownloading, Speed: 1, UpSpeed: 1, ETA: 1}
	if got := k.speedText(l, marks.Emoji); got != "↓ 1 B/s · ↑ 1 B/s · <1m left" {
		t.Error(got)
	}
}

func TestInfoButtonsOpenTheCardAndBackReturns(t *testing.T) {
	tr := episode("downloading", 0.5)
	c, tools := cardWorld(t, marks.Emoji, tr, storedEpisode("downloading"), rescuer.Listing{})
	tools.results["list_client_torrents"] = torrentStatus{Items: []torrent{tr, {Name: "debian.iso", State: "seeding", Progress: 1}}, Total: 2}
	c.tools = tools
	m := said(t, c, "/status")
	if got := strings.Join(labels(m), "|"); got != "ℹ️ k7m2|🔄 Refresh" || len(m.Buttons) != 2 {
		t.Fatalf("one info button for lootarr's download only: %s", got)
	}
	m = tap(t, c, m, "ℹ️ k7m2")
	has(t, m, "Family Guy S18E02", "qbittorrent")
	back := tap(t, c, m, "‹ Back")
	if got := strings.Join(labels(back), "|"); got != "ℹ️ k7m2|🔄 Refresh" {
		t.Fatalf("back on /status: %s", got)
	}
	for _, b := range m.Buttons {
		for _, k := range b {
			if len(k.Data) > platform.DataBytes {
				t.Fatalf("%q carries %d bytes", k.Label, len(k.Data))
			}
		}
	}
}

func TestInfoKeyboardRowsOfFour(t *testing.T) {
	c, _ := newDownloadConv(t, marks.Text)
	var shown []torrent
	for i := range 10 {
		shown = append(shown, grabbed(int64(i+1), fmt.Sprintf("a%03d", i), "x", "downloading", false))
	}
	shown[3].Handle = ""
	rows, err := c.infoKeyboard(t.Context(), msgFrom(1, ""), shown)
	if err != nil || len(rows) != 3 || len(rows[0]) != 4 || len(rows[1]) != 4 || len(rows[2]) != 1 || rows[0][3].Label != "ⓘ a004" {
		t.Fatalf("%v %v", rows, err)
	}
	if rows, _ := c.infoKeyboard(t.Context(), msgFrom(1, ""), shown[:4]); len(rows) != 1 {
		t.Fatalf("no empty row: %v", rows)
	}
}

func TestInfoByHandleAndPicker(t *testing.T) {
	c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
	tools.results["get_download"] = stored{ID: 1, Title: "Dune.Part.Two.2024.2160p.WEB-DL-GRP", Downloader: "box"}
	m := said(t, c, "/info k7m2")
	has(t, m, "k7m2 · Dune Part Two (2024)", "Dune.Part.Two.2024.2160p.WEB-DL-GRP")
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|🗑️ Remove" {
		t.Fatalf("no Back from a command: %s", got)
	}
	m = said(t, c, "/info")
	if got := texts(m); got[0] != "Which download?" || len(got) != 4 {
		t.Fatalf("every one of lootarr's downloads: %q", got)
	}
	card := tap(t, c, m, "🏁 Arrival (2016) · h8rt")
	if a := tools.args["get_download"]; fmt.Sprint(a[len(a)-1]) != "map[id:3]" {
		t.Fatalf("%v", a)
	}
	if l := labels(card); l[len(l)-1] != "‹ Back" {
		t.Fatalf("%q", l)
	}
	if got := texts(tap(t, c, card, "‹ Back")); got[0] != "Which download?" {
		t.Fatalf("back on the picker: %q", got)
	}
	if got := texts(said(t, c, "/info debian")); got[0] != "🚫 lootarr can open only the downloads it grabbed." {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/info zzzz")); !strings.HasPrefix(got[0], "⚠️ I don't know the handle") {
		t.Fatalf("%q", got)
	}
}

func TestPauseAndResumeOnTheCardShowTheCardAgain(t *testing.T) {
	c, tools := cardWorld(t, marks.Emoji, episode("downloading", 0.5), storedEpisode("downloading"), rescuer.Listing{})
	m := cardOf(t, c, &action{Kind: actRefresh})
	m = tap(t, c, m, "⏸️ Pause")
	if a := tools.args["pause_download"]; len(a) != 1 || a[0]["id"] != float64(1) {
		t.Fatalf("%v", a)
	}
	has(t, m, "📺 ⏸️ ")
	if got := strings.Join(labels(m), "|"); got != "▶️ Resume|🗑️ Remove|‹ Back" {
		t.Fatal(got)
	}
	m = tap(t, c, m, "▶️ Resume")
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|🗑️ Remove|‹ Back" {
		t.Fatal(got)
	}
	tools.errs = map[string]error{"pause_download": errors.New("the client refused")}
	if got := texts(tap(t, c, m, "⏸️ Pause")); got[0] != "🚫 the client refused." {
		t.Fatalf("%q", got)
	}
	tools.errs = map[string]error{"get_download": errors.New("box is down")}
	if got := texts(cardOf(t, c, nil)); got[0] != "⚠️ Cannot read the download right now: box is down." {
		t.Fatalf("%q", got)
	}
}

func TestRemoveFromTheCardAsksFirst(t *testing.T) {
	c, tools := cardWorld(t, marks.Emoji, episode("downloading", 0.5), storedEpisode("downloading"), rescuer.Listing{})
	ask := tap(t, c, cardOf(t, c, nil), "🗑️ Remove")
	if got := texts(ask); got[0] != "Remove Family Guy S18E02 from its download client?" {
		t.Fatalf("%q", got)
	}
	if got := strings.Join(labels(ask), "|"); got != "🗑️ Remove, keep the data|🗑️ Remove and delete the data|Cancel" {
		t.Fatal(got)
	}
	if got := texts(tap(t, c, ask, "Cancel")); got[0] != "Cancelled. Nothing was removed." || len(tools.args["remove_download"]) != 0 {
		t.Fatalf("%q", got)
	}
	if o, _ := c.handle(t.Context(), press(t, ask, "🗑️ Remove and delete the data", 1)); o.ack == nil || o.ack.Text != "Already done." {
		t.Fatalf("one press uses the group up: %+v", o.ack)
	}
	ask = tap(t, c, cardOf(t, c, nil), "🗑️ Remove")
	done := tap(t, c, ask, "🗑️ Remove and delete the data")
	if a := tools.args["remove_download"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[deleteFiles:true id:1]" {
		t.Fatalf("%v", a)
	}
	if got := strings.Join(texts(done), "\n"); got != "🗑️ Removed Family Guy S18E02\nThe data is deleted." {
		t.Fatal(got)
	}
	ask = tap(t, c, cardOf(t, c, nil), "🗑️ Remove")
	if got := texts(tap(t, c, ask, "🗑️ Remove, keep the data")); got[1] != "The data is kept." {
		t.Fatalf("%q", got)
	}
	tools.errs = map[string]error{"remove_download": errors.New("the client refused")}
	ask = tap(t, c, cardOf(t, c, nil), "🗑️ Remove")
	if got := texts(tap(t, c, ask, "🗑️ Remove, keep the data")); got[0] != "🚫 the client refused." {
		t.Fatalf("%q", got)
	}
}

func TestOldPriorityCardButtonsOpenTheCard(t *testing.T) {
	c, _ := cardWorld(t, marks.Emoji, episode("downloading", 0.5), storedEpisode("downloading"), rescuer.Listing{})
	tok, err := c.token(t.Context(), msgFrom(1, ""), action{Kind: actPrioCard, Download: 1}, browseTTL, "")
	if err != nil {
		t.Fatal(err)
	}
	m := tap(t, c, abi.ChatMessage{Buttons: [][]abi.ChatButton{{{Label: "Open", Data: tok}}}}, "Open")
	has(t, m, "k7m2 · Family Guy S18E02", "qbittorrent")
}

// cardSample renders the card of the episode in a state.
func cardSample(name, title string, tr torrent, s stored, l rescuer.Listing) sample {
	return sample{typ: "card", name: name, title: title, render: func(t *testing.T, f marks.Family) abi.ChatMessage {
		c, _ := cardWorld(t, f, tr, s, l)
		return cardOf(t, c, &action{Kind: actRefresh})
	}}
}

func cardSamples() []sample {
	ok := &rescuer.Eligibility{OK: true}
	at := func(state string, progress float64, edit func(*torrent, *stored)) (torrent, stored) {
		tr, s := episode(state, progress), storedEpisode(state)
		if edit != nil {
			edit(&tr, &s)
		}
		return tr, s
	}
	downloading, sDownloading := at("downloading", 0.04, func(t *torrent, _ *stored) { t.Speed, t.ETA = 6000, 54600 })
	stalled, sStalled := at("stalled", 0.37, nil)
	queued, sQueued := at("queued", 0, nil)
	paused, sPaused := at("downloading", 0.5, func(t *torrent, _ *stored) { t.Paused = true })
	seeding, sSeeding := at("seeding", 1, func(t *torrent, _ *stored) { t.UpSpeed = 1_000_000 })
	completed, sCompleted := at("imported", 1, nil)
	failed, sFailed := at("failed", 0.81, func(_ *torrent, s *stored) { s.StatusReason = "The client reported an error: no space left" })
	picture, sPicture := at("downloading", 0.5, func(t *torrent, _ *stored) { t.Picture = "https://image.tmdb.org/t/p/w342/familyguy.jpg" })
	stale, sStale := at("downloading", 0.5, func(t *torrent, _ *stored) { t.Stale = true })
	held, sHeld := at("queued", 0.2, func(_ *torrent, s *stored) { s.Held = true })
	asked := rescueView()
	asked.ID, asked.Step, asked.Levels = 4, "asked", []rescuer.Rung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}
	finished := &rescuer.Eligibility{Reason: rescue.NotUnfinished}
	return []sample{
		cardSample("downloading", "Card · downloading", downloading, sDownloading, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("stalled", "Card · stalled", stalled, sStalled, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("queued", "Card · queued", queued, sQueued, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("paused", "Card · paused", paused, sPaused, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("seeding", "Card · seeding", seeding, sSeeding, rescuer.Listing{Download: rescueView(), Eligible: finished}),
		cardSample("completed", "Card · completed", completed, sCompleted, rescuer.Listing{Download: rescueView(), Eligible: finished}),
		cardSample("failed", "Card · failed", failed, sFailed, rescuer.Listing{Download: rescueView(), Eligible: finished}),
		cardSample("prioritised-asked", "Card · prioritised, asking for a lower quality", stalled, sStalled,
			rescuer.Listing{Download: asked, Eligible: ok}),
		cardSample("with-picture", "Card · with the poster", picture, sPicture, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("no-picture", "Card · no picture known", stalled, sStalled, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("stale", "Card · its client cannot be reached", stale, sStale, rescuer.Listing{Download: rescueView(), Eligible: ok}),
		cardSample("held", "Card · on hold", held, sHeld, rescuer.Listing{Download: rescueView(), Eligible: &rescuer.Eligibility{Reason: "held"}}),
	}
}

// cardFlowSamples are the info keyboard and the card's remove flow.
func cardFlowSamples() []sample {
	world := func(t *testing.T, f marks.Family) *conv {
		c, _ := cardWorld(t, f, episode("downloading", 0.5), storedEpisode("downloading"), rescuer.Listing{})
		return c
	}
	return []sample{
		{typ: "status", name: "info-keyboard", title: "Status · info buttons four a row, then Refresh",
			render: func(t *testing.T, f marks.Family) abi.ChatMessage {
				return renderStatus(t, f, mixedStatus(), abi.ChatSetup{})
			}},
		{typ: "pick", name: "info", title: "Info · which download", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _ := newDownloadConv(t, f, shelfOfDownloads...)
			return said(t, c, "/info")
		}},
		{typ: "remove", name: "confirm-download", title: "Remove a download · confirm", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := world(t, f)
			return tap(t, c, cardOf(t, c, nil), marks.Of(f, marks.ActionRemove)+" Remove")
		}},
		{typ: "remove", name: "done-download", title: "Remove a download · done", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := world(t, f)
			ask := tap(t, c, cardOf(t, c, nil), marks.Of(f, marks.ActionRemove)+" Remove")
			return tap(t, c, ask, marks.Of(f, marks.ActionRemove)+" Remove, keep the data")
		}},
	}
}

func init() { sampleSets = append(sampleSets, cardSamples, cardFlowSamples) }
