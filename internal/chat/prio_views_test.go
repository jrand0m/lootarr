// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func lacks(t *testing.T, m abi.ChatMessage, not ...string) {
	t.Helper()
	all := strings.Join(texts(m), "\n")
	for _, n := range not {
		if strings.Contains(all, n) {
			t.Errorf("unexpected %q in:\n%s", n, all)
		}
	}
}

func TestSeedersTextNeedsBothScrapeFacts(t *testing.T) {
	n, at := 7, t0.Add(-time.Hour)
	if got := seedersText(rescuer.Seeders{Connected: 2, Scraped: &n}, t0); got != "2 seeders" {
		t.Fatal(got)
	}
	if got := seedersText(rescuer.Seeders{Connected: 2, ScrapedAt: &at}, t0); got != "2 seeders" {
		t.Fatal(got)
	}
	if got := seedersText(rescuer.Seeders{Connected: 2, Scraped: &n, ScrapedAt: &at}, t0); !strings.Contains(got, "7 on the trackers") {
		t.Fatal(got)
	}
}

func TestCardLinesShowOnlyTheFactsThatAreThere(t *testing.T) {
	still := cardLines(rescuer.View{Title: "X", Progress: 0.5}, nil, t0)
	if got := texts(still)[1]; got != "50%" {
		t.Fatalf("facts %q", got)
	}
	lacks(t, still, "Position", "cannot be prioritised")
	moving := cardLines(rescuer.View{Title: "X", Progress: 0.5, Speed: 1, QueuePosition: 1}, &rescuer.Eligibility{OK: true}, t0)
	if got := texts(moving)[1]; got != "50% · "+rate(1) {
		t.Fatalf("facts %q", got)
	}
	has(t, moving, "Position 1 in the client's queue")
	lacks(t, moving, "cannot be prioritised")
	has(t, cardLines(rescuer.View{Title: "X"}, &rescuer.Eligibility{Reason: "odd"}, t0), "This download cannot be prioritised (odd).")
}

func TestReleaseLineCountsTheOtherReasons(t *testing.T) {
	one := releaseLine(1, rescue.Line{Reason: "Too large"})
	if got := one[2][0].Text; got != "Too large" {
		t.Fatal(got)
	}
	more := releaseLine(1, rescue.Line{Reason: "Too large", MoreReasons: 1})
	if got := more[2][0].Text; got != "Too large (+1 more reasons)" {
		t.Fatal(got)
	}
}

func TestReleasesHeadNumbersThePageAndNamesItOnlyWhenThereAreMore(t *testing.T) {
	m := releasesHead("Dune", rescuer.ReleasePage{Page: 1, Pages: 1, Total: 1, Lines: []rescue.Line{{Title: "A", Accepted: true}}})
	if got := texts(m)[0]; got != "Other releases for Dune (1)" {
		t.Fatal(got)
	}
	m = releasesHead("Dune", releasePage(2))
	has(t, m, "page 2 of 2")
	if got := texts(m); got[1] != "6. Dune.A" || got[7] != "8. Dune.C" {
		t.Fatalf("numbers %q", got)
	}
}

func TestOnePageHasNoNavigationRow(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priorities": rescuer.Listing{Max: 3, Downloads: []rescuer.View{otherView}, Total: rescue.PageSize},
		"list_priority_releases": rescuer.ReleasePage{Page: 1, Pages: 1, Total: 1, Lines: []rescue.Line{{ReleaseID: "a", Title: "A"}}}}}
	c, _, _ := newConv(t, tools, 1)
	m := said(t, c, "/prio")
	if got := strings.Join(labels(m), "|"); got != "Open Other.1080p" || len(m.Buttons) != 1 {
		t.Fatalf("buttons %s (%d rows)", got, len(m.Buttons))
	}
	r, err := c.prioReleases(context.Background(), msgFrom(1, ""), action{Priority: 4, Search: rescuer.SearchAgain})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range r.Buttons {
		if len(row) == 0 {
			t.Fatalf("empty row in %+v", r.Buttons)
		}
	}
}

func TestReleasesPageTwoGrabsByTheirNumbers(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priority_releases": releasePage(2), "grab_priority_release": rescuer.Picked{}}}
	c, _, _ := newConv(t, tools, 1)
	m, err := c.prioReleases(context.Background(), msgFrom(1, ""), action{Priority: 4, Page: 1, Search: ""})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(labels(m), "|"); !strings.HasPrefix(got, "Grab 6|Grab 7|") {
		t.Fatalf("buttons %s", got)
	}
	tap(t, c, m, "Grab 6")
	if a := tools.args["grab_priority_release"]; len(a) != 1 || a[0]["confirm"] != false {
		t.Fatalf("a plain grab asked to confirm: %v", a)
	}
}

func TestLevelGoneListsTheFirstPageWithoutAnswering(t *testing.T) {
	tools := &fakeTools{results: map[string]any{"list_priority_releases": rescuer.ReleasePage{Page: 1, Pages: 1}, "answer_priority": rescuer.Answered{}}}
	c, _, _ := newConv(t, tools, 1)
	if _, err := c.levelGone(context.Background(), msgFrom(1, ""), []int64{4}); err != nil {
		t.Fatal(err)
	}
	if a := tools.args["list_priority_releases"]; len(a) != 1 || a[0]["page"] != float64(1) || len(tools.args["answer_priority"]) != 0 {
		t.Fatalf("list %v, answers %v", a, tools.args["answer_priority"])
	}
}

func TestListedRungShowsTheFirstPage(t *testing.T) {
	f := newRunner(t, 1)
	tools := &fakeTools{results: map[string]any{"list_priority_releases": rescuer.ReleasePage{Page: 1, Pages: 1}, "answer_priority": rescuer.Answered{}}}
	f.r.conv.tools = tools
	if err := f.r.notify(context.Background(), prioEvent(domain.EvPriorityListed, domain.PriorityEventData{})); err != nil {
		t.Fatal(err)
	}
	if a := tools.args["list_priority_releases"]; len(a) != 1 || a[0]["page"] != float64(1) {
		t.Fatalf("list %v", a)
	}
}

func TestRungTextsForOddData(t *testing.T) {
	has(t, startedText(domain.PriorityEventData{Title: "X", Downloader: "qbit"}), "X is at the top of qbit (position 1).")
	retry := t0.Add(time.Hour)
	if got := texts(notedText(domain.PriorityEventData{Title: "X", Note: rescuer.NoteRefused, RetryAt: &retry}, t0)); !strings.Contains(got[0], "refused a release") {
		t.Fatal(got)
	}
	if got := texts(notedText(domain.PriorityEventData{Title: "X", Note: rescuer.NoteQueued}, t0)); got[0] != "X: search queued." {
		t.Fatal(got)
	}
	c, _, _ := newConv(t, &fakeTools{}, 1)
	m, err := c.switchedNotice(context.Background(), msgFrom(1, ""), domain.PriorityEventData{Title: "X", From: &domain.PrioritySide{Title: "X"}})
	if err != nil {
		t.Fatal(err)
	}
	has(t, m, "X: switched to another release.")
}

func TestPriorityNotifyWithNobodyToTellDoesNotWake(t *testing.T) {
	f := newRunner(t)
	if err := f.r.notify(context.Background(), prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{})); err != nil {
		t.Fatal(err)
	}
	if len(pending(t, f)) != 0 || len(f.r.wake) != 0 {
		t.Fatal("woke the sender for nothing")
	}
}

func TestPriorityNotifyFailsWhenTheFollowerCannotBeRead(t *testing.T) {
	f := newRunner(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.r.priorityNotify(ctx, prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{})); err == nil {
		t.Fatal("no error")
	}
}
