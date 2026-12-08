// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestReadTarget(t *testing.T) {
	cases := map[string]target{
		"":            {},
		"   ":         {},
		"k7m2":        {Handle: "k7m2", Text: "k7m2"},
		"#K7M2":       {Handle: "k7m2"},
		" k7m2 ":      {Handle: "k7m2", Text: "k7m2"},
		"dune":        {Handle: "dune", Text: "dune"},
		"Dune":        {Handle: "dune", Text: "Dune"},
		"the expanse": {Text: "the expanse"},
		"#zz9":        {Handle: "zz9", Malformed: true},
		"#":           {Handle: "", Malformed: true},
		"dun":         {Text: "dun"},
		"du1e":        {Text: "du1e"}, // 1 is not a handle symbol
	}
	for in, want := range cases {
		if got := readTarget(in); got != want {
			t.Errorf("%q: %+v, want %+v", in, got, want)
		}
	}
}

// grabbed is lootarr's download as list_client_torrents lists it.
func grabbed(id int64, h, name, state string, paused bool) torrent {
	return torrent{Name: name, Kind: "movie", State: state, Progress: 0.5, DownloadID: id, Handle: h, Paused: paused}
}

// listing is fake tools whose list_client_torrents filters a fixed list
// by handle, ids and text as the tool does.
type listing struct {
	*fakeTools
	all []torrent
}

func (l listing) Call(ctx context.Context, client, tool string, args, out any) error {
	var a map[string]any
	_ = decode(args, &a)
	paused, write := map[string]bool{"pause_download": true, "resume_download": false}[tool]
	for i := range l.all { // the client takes the pause or resume at once
		if write && l.all[i].DownloadID != 0 && a["id"] == float64(l.all[i].DownloadID) && l.errs[tool] == nil {
			l.all[i].Paused = paused
		}
	}
	if tool == "list_client_torrents" {
		var a map[string]any
		_ = decode(args, &a)
		var items []torrent
		for _, t := range l.all {
			if keepFor(a, t) {
				items = append(items, t)
			}
		}
		l.results[tool] = torrentStatus{Items: items, Total: len(l.all)}
	}
	return l.fakeTools.Call(ctx, client, tool, args, out)
}

func keepFor(args map[string]any, t torrent) bool {
	if h, ok := args["handle"].(string); ok && t.Handle != h {
		return false
	}
	if ids, ok := args["downloadIds"].([]any); ok && (len(ids) != 1 || ids[0] != float64(t.DownloadID)) {
		return false
	}
	q, _ := args["query"].(string)
	return strings.Contains(strings.ToLower(t.Name), strings.ToLower(q))
}

func newDownloadConv(t *testing.T, f marks.Family, all ...torrent) (*conv, *fakeTools) {
	t.Helper()
	tools := &fakeTools{results: map[string]any{"pause_download": map[string]any{}, "resume_download": map[string]any{}}}
	c, _, _ := newConv(t, tools, 1)
	c.tools, c.family = listing{tools, slices.Clone(all)}, f
	return c, tools
}

var shelfOfDownloads = []torrent{
	grabbed(1, "k7m2", "Dune.Part.Two.2024.2160p.WEB-DL-GRP", "downloading", false),
	grabbed(2, "p4xw", "Dune.1984.1080p.BluRay-GRP", "downloading", true),
	{Name: "dune-soundtrack.zip", State: "seeding", Progress: 1},
	{Name: "debian-12.5.0-amd64-netinst.iso", State: "downloading", Progress: 0.2},
	grabbed(3, "h8rt", "Arrival.2016.1080p.BluRay-GRP", "completed", false),
}

func TestPauseAndResumeByHandle(t *testing.T) {
	c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
	m := said(t, c, "/pause k7m2")
	if a := tools.args["list_client_torrents"][0]; a["handle"] != "k7m2" {
		t.Fatalf("looked up by handle: %v", a)
	}
	if a := tools.args["pause_download"]; len(a) != 1 || a[0]["id"] != float64(1) {
		t.Fatalf("paused once: %v", a)
	}
	got := texts(m)
	if len(got) != 2 || got[0] != "⏸️ Paused" || got[1] != "🎬 ⏸️ 🟩🟩🟨⬜⬜ k7m2 · Dune Part Two (2024)" {
		t.Fatalf("%q", got)
	}
	if h := m.Lines[1][1]; h.Style != abi.StyleCode || h.Text != "k7m2" {
		t.Fatalf("the handle is a code span: %+v", h)
	}
	if a := tools.args["list_client_torrents"][1]; fmt.Sprint(a["downloadIds"]) != "[1]" {
		t.Fatalf("the line is read again after: %v", a)
	}
	m = said(t, c, "/resume #P4XW")
	if a := tools.args["resume_download"]; len(a) != 1 || a[0]["id"] != float64(2) || texts(m)[0] != "✅ Resumed" {
		t.Fatalf("%v %q", a, texts(m))
	}
	if n := len(tools.args["list_client_torrents"]); n != 4 {
		t.Fatalf("one look-up and one re-read each: %d reads", n)
	}
	tools.errs = map[string]error{"pause_download": errors.New("the client refused")}
	if got := texts(said(t, c, "/pause k7m2")); got[0] != "🚫 the client refused." {
		t.Fatalf("%q", got)
	}
}

func TestAnUnknownHandleChangesNothing(t *testing.T) {
	c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
	for _, cmd := range []string{"/pause zzzz", "/resume #zzzz", "/pause #zz9", "/prioritise #zzzz"} {
		m := said(t, c, cmd)
		got := strings.Join(texts(m), "\n")
		if !strings.HasPrefix(got, "⚠️ I don't know the handle ") || !strings.HasSuffix(got, ". Send /status to see the handles.") {
			t.Errorf("%s: %q", cmd, got)
		}
		if m.Lines[0][1].Style != abi.StyleCode {
			t.Errorf("%s: the handle is a code span: %+v", cmd, m.Lines[0])
		}
	}
	for _, write := range []string{"pause_download", "resume_download", "prioritize_download"} {
		if len(tools.args[write]) != 0 {
			t.Fatalf("%s called", write)
		}
	}
	if a := tools.args["list_client_torrents"]; len(a) != 4 {
		t.Fatalf("a bare handle is looked up, then as text; a malformed one not at all: %v", a)
	}
}

func TestTextNamesDownloadsToPickFrom(t *testing.T) {
	c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
	if got := texts(said(t, c, "/pause debian")); got[0] != "🚫 lootarr can pause only the downloads it grabbed." {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/resume soundtrack")); got[0] != "🚫 lootarr can resume only the downloads it grabbed." {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/pause nothing like it")); got[0] != "⚠️ No download matches “nothing like it”. Send /status to see the handles." {
		t.Fatalf("%q", got)
	}
	m := said(t, c, "/pause dune")
	if got := texts(m); got[0] != "Pause which download?" || len(got) != 2 || !strings.Contains(got[1], "Dune Part Two") {
		t.Fatalf("lootarr's matching downloads still running: %q", got)
	}
	if len(tools.args["pause_download"]) != 0 {
		t.Fatal("text alone pauses nothing")
	}
	if l := labels(m); len(l) != 1 || l[0] != "🟢 Dune Part Two (2024) · k7m2" {
		t.Fatalf("%q", l)
	}
	done := tap(t, c, m, "🟢 Dune Part Two (2024) · k7m2")
	if a := tools.args["pause_download"]; len(a) != 1 || a[0]["id"] != float64(1) || texts(done)[0] != "⏸️ Paused" {
		t.Fatalf("%v %q", a, texts(done))
	}
	m = said(t, c, "/resume dune")
	if l := labels(m); len(l) != 2 || l[0] != "⏸️ Dune Part Two (2024) · k7m2" || l[1] != "⏸️ Dune (1984) · p4xw" {
		t.Fatalf("lootarr's paused downloads, the one just paused too: %q", l)
	}
	if got := texts(said(t, c, "/resume arrival")); got[0] != "Nothing to resume." {
		t.Fatalf("%q", got)
	}
}

func TestPickersPageFiveAtATime(t *testing.T) {
	var all []torrent
	for i := range 12 {
		all = append(all, grabbed(int64(i+1), fmt.Sprintf("a%03d", i), fmt.Sprintf("Film.%d.%d.1080p-GRP", i, 2000+i), "downloading", false))
	}
	all = append(all, grabbed(99, "zzzz", "Done.2001.1080p-GRP", "completed", false), grabbed(98, "yyyy", "Held.2002.1080p-GRP", "queued", true))
	c, _ := newDownloadConv(t, marks.Emoji, all...)
	m := said(t, c, "/pause")
	if got := texts(m); got[0] != "Pause which download?" || len(got) != 6 {
		t.Fatalf("%q", got)
	}
	if l := labels(m); len(l) != 6 || l[5] != "Next »" {
		t.Fatalf("%q", l)
	}
	m = tap(t, c, m, "Next »")
	m = tap(t, c, m, "Next »")
	if l := labels(m); len(l) != 3 || l[2] != "« Previous" || !strings.Contains(l[1], "Film 11 (2011)") {
		t.Fatalf("the last page: %q", l)
	}
	if l := labels(said(t, c, "/resume")); len(l) != 1 || !strings.HasPrefix(l[0], "⏸️ Held (2002)") {
		t.Fatalf("%q", l)
	}
	c, _ = newDownloadConv(t, marks.Emoji)
	if got := texts(said(t, c, "/pause")); got[0] != "Nothing to pause." {
		t.Fatalf("%q", got)
	}
	c, tools := newDownloadConv(t, marks.Emoji)
	tools.errs = map[string]error{"list_client_torrents": errors.New("down")}
	if got := texts(said(t, c, "/pause")); got[0] != "⚠️ Cannot read the download clients right now: down." {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/pause k7m2")); got[0] != "⚠️ Cannot read the download clients right now: down." {
		t.Fatalf("%q", got)
	}
}

func TestPickerLabelsFitFortyCharacters(t *testing.T) {
	l := dlLine{Name: strings.Repeat("Long Title ", 8), Status: marks.StatusPaused, Handle: "k7m2"}
	for _, f := range []marks.Family{marks.Emoji, marks.Text} {
		got := pickLabel(l, f)
		if utf8.RuneCountInString(got) != pickLabelMax || !strings.HasSuffix(got, "… · k7m2") || !strings.HasPrefix(got, marks.Of(f, marks.StatusPaused)+" Long") {
			t.Errorf("%q (%d)", got, utf8.RuneCountInString(got))
		}
	}
	if got := pickLabel(dlLine{Name: "Dune (2021)", Status: marks.StatusQueued, Handle: "k7m2"}, marks.Emoji); got != "⚪ Dune (2021) · k7m2" {
		t.Fatalf("%q", got)
	}
}

func TestAPageGoneStaysOnTheLastAndAGoneLineLeavesTheAnswer(t *testing.T) {
	var all []torrent
	for i := range 12 {
		all = append(all, grabbed(int64(i+1), fmt.Sprintf("a%03d", i), fmt.Sprintf("Film.%d.1080p-GRP", 2000+i), "downloading", false))
	}
	c, _ := newDownloadConv(t, marks.Emoji, all...)
	m, err := c.pickView(t.Context(), msgFrom(1, ""), action{Kind: actPick, Purpose: "pause", Page: 10})
	if l := labels(m); err != nil || len(l) != 3 || l[2] != "« Previous" || !strings.Contains(l[1], "a011") {
		t.Fatalf("a page past the end shows the last: %q %v", l, err)
	}
	m, err = c.dlAct(t.Context(), purposes["pause"], 999)
	if got := texts(m); err != nil || len(got) != 1 || got[0] != "⏸️ Paused" {
		t.Fatalf("no line to read again: %q %v", got, err)
	}
	if got := pickLabel(dlLine{Name: "Two\nLines", Status: marks.StatusQueued, Handle: "k7m2"}, marks.Emoji); got != "⚪ Two Lines · k7m2" {
		t.Fatalf("a label is one line: %q", got)
	}
}

func TestPrioritiseByHandle(t *testing.T) {
	for _, cmd := range []string{"/prioritise k7m2", "/priority k7m2", "/prio #K7M2"} {
		c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
		card := rescuer.View{ID: 12, DownloadID: 1, Title: "Dune.Part.Two.2024.2160p.WEB-DL-GRP", Step: "pinned"}
		tools.results["prioritize_download"] = map[string]any{"priority": map[string]any{"id": 12, "downloadId": 1}}
		tools.results["list_priorities"] = rescuer.Listing{Max: 3, Download: &card, Eligible: &rescuer.Eligibility{OK: true}}
		m := said(t, c, cmd)
		if a := tools.args["prioritize_download"]; len(a) != 1 || a[0]["id"] != float64(1) {
			t.Fatalf("%s: %v", cmd, a)
		}
		has(t, m, "Dune Part Two (2024)", "📌 Priority")
		if f, ok, _ := c.repo.Follower(t.Context(), 12); !ok || f.ChatID != 1 {
			t.Fatalf("%s: the chat follows the priority", cmd)
		}
	}
	c, tools := newDownloadConv(t, marks.Emoji, shelfOfDownloads...)
	tools.results["list_priorities"] = rescuer.Listing{Max: 3}
	said(t, c, "/prioritise dune")
	if a := tools.args["list_priorities"]; len(a) != 1 || a[0]["query"] != "dune" || len(tools.args["prioritize_download"]) != 0 {
		t.Fatalf("text lists like /priority: %v", a)
	}
	said(t, c, "/prioritise")
	if a := tools.args["list_priorities"]; len(a) != 2 || a[1]["query"] != "" {
		t.Fatalf("no argument lists: %v", a)
	}
}

func TestConfirmationsInCharacterArt(t *testing.T) {
	c, _ := newDownloadConv(t, marks.Text, shelfOfDownloads...)
	if got := texts(said(t, c, "/pause k7m2")); got[0] != "‖ Paused" {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/resume p4xw")); got[0] != "✓ Resumed" {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/pause zzzz")); !strings.HasPrefix(got[0], "△ I don't know the handle zzzz") {
		t.Fatalf("%q", got)
	}
	if got := texts(said(t, c, "/pause debian")); got[0] != "⊘ lootarr can pause only the downloads it grabbed." {
		t.Fatalf("%q", got)
	}
}

// downloadSample renders what a command answers over the sample downloads.
func downloadSample(typ, name, title, cmd string) sample {
	return sample{typ: typ, name: name, title: title, render: func(t *testing.T, f marks.Family) abi.ChatMessage {
		c, _ := newDownloadConv(t, f, shelfOfDownloads...)
		return said(t, c, cmd)
	}}
}

func downloadSamples() []sample {
	return []sample{
		downloadSample("pick", "pause", "Pause · which download", "/pause"),
		downloadSample("pick", "resume", "Resume · which download", "/resume"),
		downloadSample("confirm", "paused", "Pause · done", "/pause k7m2"),
		downloadSample("confirm", "resumed", "Resume · done", "/resume p4xw"),
		downloadSample("error", "unknown-handle", "A handle lootarr does not know", "/pause zzzz"),
		downloadSample("error", "not-lootarr", "A torrent lootarr did not grab", "/pause debian"),
	}
}

func init() { sampleSets = append(sampleSets, downloadSamples) }
