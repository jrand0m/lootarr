// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"github.com/jrand0m/lootarr/internal/chat/marks"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

var (
	duneView = rescuer.View{ID: 4, DownloadID: 9, Title: "Dune.2160p", Kind: domain.KindMovie, Step: "pinned", Progress: 0.25,
		Seeders: rescuer.Seeders{Connected: 0}}
	otherView = rescuer.View{DownloadID: 11, Title: "Other.1080p", Kind: domain.KindTV, Progress: 0.5, Seeders: rescuer.Seeders{Connected: 3}}
)

// tap presses a button of the reply and answers the one reply it edits.
func tap(t *testing.T, c *conv, m abi.ChatMessage, label string) abi.ChatMessage {
	t.Helper()
	o, err := c.handle(context.Background(), press(t, m, label, 1))
	if err != nil || len(o.replies) != 1 || o.replies[0].editID != 77 {
		t.Fatalf("%s: %d replies, %v", label, len(o.replies), err)
	}
	return o.replies[0].msg
}

func said(t *testing.T, c *conv, text string) abi.ChatMessage {
	t.Helper()
	o, err := c.handle(context.Background(), msgFrom(1, text))
	if err != nil || len(o.replies) != 1 {
		t.Fatalf("%s: %d replies, %v", text, len(o.replies), err)
	}
	return o.replies[0].msg
}

func has(t *testing.T, m abi.ChatMessage, want ...string) {
	t.Helper()
	all := strings.Join(texts(m), "\n")
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in:\n%s", w, all)
		}
	}
}

func TestPriorityListPagesAndFilters(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priorities": rescuer.Listing{Priorities: []rescuer.View{duneView}, Max: 3,
		Downloads: []rescuer.View{otherView}, Total: 7, Query: "o"}}}
	c, _, _ := newConv(t, tools, 1)
	m := said(t, c, "/prio o")
	has(t, m, "📌 Prioritised (1 of 3)", "⚪ 🎬 🟩🟨⬜⬜⬜ ···· · Dune 2160p · Priority", "Downloads matching “o”", "⚪ 📺 🟩🟩🟨⬜⬜ ···· · Other 1080p")
	if got := strings.Join(labels(m), "|"); got != "Open Dune 2160p|Open Other 1080p|Next »" {
		t.Fatalf("buttons %s", got)
	}
	if a := tools.args["list_priorities"][0]; a["query"] != "o" || a["page"] != float64(1) || a["downloads"] != true {
		t.Fatalf("args %v", a)
	}
	tap(t, c, m, "Next »")
	if a := tools.args["list_priorities"][1]; a["page"] != float64(2) || a["query"] != "o" {
		t.Fatalf("page 2 args %v", a)
	}
	tools.results["list_priorities"] = rescuer.Listing{Max: 3}
	has(t, said(t, c, "/priority"), "Prioritised (0 of 3)", "Nothing yet", "No unfinished torrents")
	tools.errs = map[string]error{"list_priorities": errors.New("down")}
	has(t, said(t, c, "/priority"), "Cannot read the downloads right now: down.")
}

func TestPriorityCardPrioritiseAndStop(t *testing.T) {
	ctx := context.Background()
	scraped, at := 5, t0.Add(-3*time.Minute)
	card := otherView
	card.QueuePosition, card.Speed = 4, 2000
	card.Seeders.Scraped, card.Seeders.ScrapedAt = &scraped, &at
	tools := &fakeTools{results: map[string]any{
		"list_priorities":     rescuer.Listing{Max: 3, Downloads: []rescuer.View{otherView}, Total: 1},
		"prioritize_download": map[string]any{"priority": map[string]any{"id": 12, "downloadId": 11}},
		"get_download": stored{ID: 11, Title: "Other.1080p", Kind: "tv", Protocol: "torrent", Downloader: "qbittorrent", State: "downloading",
			Progress: 0.5, Speed: 2000, Peers: 7},
	}}
	c, repo, _ := newConv(t, tools, 1)
	list := said(t, c, "/priority")
	tools.results["list_priorities"] = rescuer.Listing{Max: 3, Download: &card, Eligible: &rescuer.Eligibility{OK: true}}
	m := tap(t, c, list, "Open Other 1080p")
	has(t, m, "Other 1080p", "qbittorrent · position 4 in the queue", "3 seeders · 7 peers · 5 on the trackers 03m ago", "↓ 2 kB/s")
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|📌 Prioritise|🗑️ Remove|‹ Back" {
		t.Fatalf("buttons %s", got)
	}
	prioritised := card
	prioritised.ID, prioritised.Step = 12, "pinned"
	tools.results["list_priorities"] = rescuer.Listing{Max: 3, Download: &prioritised, Eligible: &rescuer.Eligibility{OK: true}}
	m = tap(t, c, m, "📌 Prioritise")
	has(t, m, "📌 Priority")
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|Other releases|📌 Stop priority|🗑️ Remove|‹ Back" {
		t.Fatalf("buttons %s", got)
	}
	tools.results["list_priorities"] = rescuer.Listing{Max: 3, Downloads: []rescuer.View{otherView}, Total: 1}
	has(t, tap(t, c, m, "‹ Back"), "Downloads")
	if f, ok, _ := repo.Follower(ctx, 12); !ok || f.ChatID != 1 || f.UserID != 1 || f.Instance != "phone" {
		t.Fatalf("follower %+v %v", f, ok)
	}
	tools.results["stop_priority"] = map[string]any{"ended": true}
	has(t, tap(t, c, m, "📌 Stop priority"), "Stopped. The download keeps going")
	tools.results["stop_priority"] = map[string]any{"ended": false}
	has(t, tap(t, c, m, "📌 Stop priority"), "not prioritised any more")
	tools.errs = map[string]error{"stop_priority": errors.New("disk full")}
	has(t, tap(t, c, m, "📌 Stop priority"), "Cannot do that right now: disk full.")
}

func TestPriorityCardOfADownloadThatCannotBePrioritised(t *testing.T) {
	usenet := otherView
	usenet.NoQueue = true
	tools := &fakeTools{results: map[string]any{"list_priorities": rescuer.Listing{Download: &usenet,
		Eligible: &rescuer.Eligibility{Reason: rescue.NotTorrent}}}}
	tools.results["get_download"] = stored{ID: 11, Title: "Other.1080p", Protocol: "usenet", Downloader: "sab", State: "downloading"}
	c, _, _ := newConv(t, tools, 1)
	m, err := c.cardView(context.Background(), msgFrom(1, ""), action{Download: 11})
	if got := strings.Join(labels(m), "|"); err != nil || got != "⏸️ Pause|🗑️ Remove" {
		t.Fatalf("%v %v", got, err)
	}
	has(t, m, "Only torrents can be prioritised.", "sab · no queue")
	lacks(t, m, "seeders")
	tools.results["list_priorities"] = rescuer.Listing{}
	m, _ = c.cardView(context.Background(), msgFrom(1, ""), action{Download: 11})
	lacks(t, m, "prioritised", "Priority")
	tools.errs = map[string]error{"get_download": errors.New("not_found: no such download")}
	m, _ = c.cardView(context.Background(), msgFrom(1, ""), action{Download: 11})
	has(t, m, "This download is gone.")
}

func TestPrioritiseRefusals(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priorities": rescuer.Listing{Max: 2, Priorities: []rescuer.View{duneView}}},
		errs: map[string]error{"prioritize_download": errors.New("limit: 2")}}
	c, _, _ := newConv(t, tools, 1)
	u := msgFrom(1, "")
	m, err := c.prioritise(context.Background(), u, action{Download: 11})
	if err != nil {
		t.Fatal(err)
	}
	has(t, m, "2 downloads are prioritised already, the most allowed. Stop one first:")
	if got := strings.Join(labels(m), "|"); got != "📌 Stop Dune 2160p" {
		t.Fatalf("buttons %s", got)
	}
	tools.errs["prioritize_download"] = errors.New("not_eligible: held")
	m, _ = c.prioritise(context.Background(), u, action{Download: 11})
	has(t, m, "This download is on hold.")
	tools.errs["prioritize_download"] = errors.New("not_eligible: foreign")
	m, _ = c.prioritise(context.Background(), u, action{Download: 11})
	has(t, m, "cannot be prioritised (foreign)")
}

func TestPriorityQuestionAndAnswers(t *testing.T) {
	asked := duneView
	asked.Step, asked.Levels = "asked", []rescuer.Rung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}
	tools := &fakeTools{results: map[string]any{
		"list_priorities": rescuer.Listing{Max: 3, Download: &asked, Eligible: &rescuer.Eligibility{OK: true}},
		"answer_priority": rescuer.Answered{Priority: asked, Switched: &rescuer.Switch{To: rescuer.Side{Title: "Dune.1080p", Level: "1080p", Seeders: 90},
			Downgrade: &domain.Downgrade{From: "2160p", To: "1080p"}}},
	}}
	c, _, _ := newConv(t, tools, 1)
	m, err := c.cardView(context.Background(), msgFrom(1, ""), action{Download: 9})
	if err != nil {
		t.Fatal(err)
	}
	has(t, m, "📌 Priority · waiting for your answer")
	if got := strings.Join(labels(m), "|"); got != "⏸️ Pause|1080p · 90 seeders|720p · 400 seeders|Keep waiting|Other releases|📌 Stop priority|🗑️ Remove" {
		t.Fatalf("buttons %s", got)
	}
	has(t, tap(t, c, m, "1080p · 90 seeders"), "Switched to Dune 1080p (1080p, 90 seeders).", "Took 1080p as you chose.")
	if a := tools.args["answer_priority"][0]; a["id"] != float64(4) || a["answer"] != "level" || a["level"] != "1080p" {
		t.Fatalf("args %v", a)
	}
	tools.results["answer_priority"] = rescuer.Answered{Priority: asked}
	has(t, tap(t, c, m, "Keep waiting"), "keeps waiting")
	tools.errs = map[string]error{"answer_priority": errors.New("no_question: this priority has no open question")}
	has(t, tap(t, c, m, "Keep waiting"), "answered already")
}

func releasePage(page int) rescuer.ReleasePage {
	return rescuer.ReleasePage{Page: page, Pages: 2, Total: 7, Wider: true, Lines: []rescue.Line{
		{ReleaseID: "a", Title: "Dune.A", Quality: "WEBDL-1080p", Size: 4e9, Seeders: 50, Indexer: "ixa", AgeDays: 2, Accepted: true, Grab: rescue.GrabAllowed},
		{ReleaseID: "b", Title: "Dune.B", Quality: "WEBDL-1080p", Size: 9e9, Seeders: 20, Indexer: "ixb", AgeDays: 1, Reason: "Too large", MoreReasons: 2, Grab: rescue.GrabConfirm},
		{ReleaseID: "c", Title: "Dune.C", Quality: "HDTV-720p", Size: 1e9, Seeders: 9, Indexer: "ixa", Reason: "Unsafe", Grab: rescue.GrabNever},
	}}
}

func TestPriorityReleasesConfirmAndGrab(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priority_releases": releasePage(1),
		"grab_priority_release": rescuer.Picked{Switched: &rescuer.Switch{To: rescuer.Side{Title: "Dune.A", Level: "1080p", Seeders: 50}}}},
		errs: map[string]error{"answer_priority": errors.New("no_question: none")}}
	c, _, _ := newConv(t, tools, 1)
	m, err := c.prioReleases(context.Background(), msgFrom(1, ""), action{Priority: 4, Title: "Dune.2160p"})
	if err != nil {
		t.Fatal(err)
	}
	has(t, m, "Other releases for Dune 2160p (7) · page 1 of 2", "1. Dune.A", "WEBDL-1080p · 4.0 GB · 50 seeders · ixa · 2d", "Accepted",
		"Too large (+2 more reasons)", "3. Dune.C")
	if got := strings.Join(labels(m), "|"); got != "Grab 1|Grab 2|Wider releases|Search again|📌 Stop priority|Next »" {
		t.Fatalf("buttons %s", got)
	}
	if len(tools.args["answer_priority"]) != 1 || tools.args["answer_priority"][0]["answer"] != "others" {
		t.Fatalf("the question was not answered: %v", tools.args["answer_priority"])
	}
	has(t, tap(t, c, m, "Grab 1"), "Switched to Dune A (1080p, 50 seeders).")
	tools.errs["grab_priority_release"] = errors.New("needs_confirm: Too large")
	ask := tap(t, c, m, "Grab 2")
	has(t, ask, "Grab this release anyway? Too large")
	delete(tools.errs, "grab_priority_release")
	tools.results["grab_priority_release"] = rescuer.Picked{Added: &rescuer.View{ID: 13, Title: "Dune.B"}}
	has(t, tap(t, c, ask, "Grab"), "📌 Grabbed and prioritised Dune B beside the old one.")
	if a := tools.args["grab_priority_release"]; a[len(a)-1]["confirm"] != true || a[len(a)-1]["releaseId"] != "b" {
		t.Fatalf("args %v", a)
	}
	if o, _ := c.handle(context.Background(), press(t, ask, "Cancel", 1)); o.ack == nil || o.ack.Text != "Already done." {
		t.Fatalf("the confirmation group was not used up: %+v", o.ack)
	}

	tools.results["list_priority_releases"] = releasePage(2)
	tap(t, c, m, "Next »")
	if a := tools.args["list_priority_releases"]; a[len(a)-1]["page"] != float64(2) || len(tools.args["answer_priority"]) != 1 {
		t.Fatalf("page 2 args %v", a)
	}
	tap(t, c, m, "Wider releases")
	if a := tools.args["list_priority_releases"]; a[len(a)-1]["search"] != "wider" {
		t.Fatalf("wider args %v", a)
	}
	tools.errs["list_priority_releases"] = errors.New("budget: " + t0.Add(20*time.Minute).Format(time.RFC3339))
	has(t, tap(t, c, m, "Search again"), "Searched recently; try again in 20m.")
	delete(tools.errs, "list_priority_releases")
	tools.errs["grab_priority_release"] = errors.New("refused: Unsafe")
	has(t, tap(t, c, m, "Grab 1"), "can never be grabbed: Unsafe.")
	tools.errs["grab_priority_release"] = errors.New("unknown_release: gone")
	has(t, tap(t, c, m, "Grab 1"), "not in the list any more")
}

func TestPriorityLevelGoneListsTheOthers(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priority_releases": rescuer.ReleasePage{Page: 1, Pages: 1}},
		errs: map[string]error{"answer_priority": errors.New("level_gone: no release is left")}}
	c, _, _ := newConv(t, tools, 1)
	m, _ := c.prioAnswer(context.Background(), msgFrom(1, ""), action{Priority: 4, Level: "720p"}, rescuer.AnswerLevel)
	has(t, m, "No release is left at that quality; here are the others.", "None found.")
	m, _ = c.refusal(context.Background(), msgFrom(1, ""), errors.New("level_gone: x"))
	has(t, m, "No release is left at that quality.")
}

func TestCodeOf(t *testing.T) {
	if code, msg := codeOf(errors.New("limit: 3")); code != "limit" || msg != "3" {
		t.Fatal(code, msg)
	}
	if code, msg := codeOf(errors.New("disk: full")); code != "" || msg != "disk: full" {
		t.Fatal(code, msg)
	}
	if code, msg := codeOf(nil); code != "" || msg != "" {
		t.Fatal(code, msg)
	}
	if retryText("soon", t0) != "Searched recently; try again later." {
		t.Fatal("unreadable retry")
	}
	if endText("X", rescuer.WhyFailed, marks.Emoji) != "X: priority ended (failed)." || endText("X", rescuer.WhyImported, marks.Text) != "✓ Done: X imported." ||
		endText("X", rescuer.WhyStopped, marks.Emoji) != "Stopped prioritising X." {
		t.Fatal("end texts")
	}
}

func TestHelpListsPriority(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{}, 1)
	has(t, said(t, c, "/help"), "/prioritise HANDLE\nput a download first", "also /priority, /prio")
	has(t, said(t, c, "/start"), "/prioritise HANDLE")
}

func TestThePriorityListReadsItsLinesFromTheClients(t *testing.T) {
	line := torrent{Name: "Dune.2160p", Kind: "movie", State: "downloading", Progress: 0.25, DownloadID: 9, Handle: "k7m2"}
	tools := &fakeTools{results: map[string]any{"list_priorities": rescuer.Listing{Priorities: []rescuer.View{duneView}, Max: 3},
		"list_client_torrents": torrentStatus{Items: []torrent{line}}}}
	c, _, _ := newConv(t, tools, 1)
	has(t, said(t, c, "/priority"), "k7m2 · Dune 2160p · Priority")
	if ids := fmt.Sprint(tools.args["list_client_torrents"][0]["downloadIds"]); ids != "[9]" {
		t.Fatalf("ids %s", ids)
	}
}
