// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/mcp"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

const onlyCopy = "only copy: the library does not hold these files"

// members are n episodes, largest first; kept marks the ones that stay.
func members(n int, kept map[int]cleanupMember) []cleanupMember {
	out := make([]cleanupMember, 0, n)
	for i := range n {
		m := cleanupMember{Name: fmt.Sprintf("Show.S01E%02d.1080p.WEB-GRP", i+1), Size: int64(12-i%12) * 1e9, Verdict: "in-library", Removable: true}
		if k, ok := kept[i]; ok {
			m.Verdict, m.Removable, m.Why = k.Verdict, false, k.Why
		}
		out = append(out, m)
	}
	return out
}

// backlog is the cleanup of a client with a big backlog.
func backlog() cleanupView {
	v := cleanupView{Client: "qbittorrent", Checking: 3, Groups: []cleanupGroup{
		{Key: "imported-stopped", Count: 540, Size: 1.7e12, Removable: 538, Kept: 2, More: 530,
			Members: members(10, map[int]cleanupMember{3: {Verdict: "only-copy", Why: onlyCopy}, 7: {Verdict: "only-copy", Why: onlyCopy}})},
		{Key: "given-up", Count: 12, Size: 40e9, Removable: 9, Kept: 3, More: 2,
			Members: members(10, map[int]cleanupMember{0: {Verdict: "checking", Why: "checking files"}, 1: {}, 2: {Verdict: ""}})},
		{Key: "stuck-untracked"},
		{Key: "finished-untracked", Count: 62, Size: 310e9, Removable: 41, Kept: 21, More: 52,
			Members: members(10, map[int]cleanupMember{9: {Verdict: "unknown", Why: "files missing or not visible"}})},
	}}
	v.Groups[0].Members[1].Waiting = true
	v.Excluded.KeepSeeding, v.Excluded.Held = 4, 1
	return v
}

func cleanupTalk(t *testing.T, f marks.Family, v cleanupView) (*conv, *fakeTools) {
	t.Helper()
	tools := &fakeTools{results: map[string]any{"torrent_cleanup": v, "confirm_torrent_cleanup": cleanupResult{Removed: 536, Kept: 2,
		Results: []cleanupOutcome{{Name: "Show.S01E04.1080p.WEB-GRP", Outcome: "kept", Why: onlyCopy},
			{Name: "Show.S01E01.1080p.WEB-GRP", Outcome: "removed"}, {Name: "Show.S01E02.1080p.WEB-GRP", Outcome: "removed-kept-files"},
			{Name: "Show.S01E08.1080p.WEB-GRP", Outcome: "failed"}}}}}
	return talk(t, f, pagedCleanup{tools}), tools
}

// pagedCleanup answers torrent_cleanup for a group as lootarr does: that
// group only, its members ten a page with how many follow (on top of the
// ones the sample leaves out).
type pagedCleanup struct{ *fakeTools }

func (p pagedCleanup) Call(ctx context.Context, client, tool string, args, out any) error {
	var v cleanupView
	if tool != "torrent_cleanup" {
		return p.fakeTools.Call(ctx, client, tool, args, out)
	}
	if err := p.fakeTools.Call(ctx, client, tool, args, &v); err != nil {
		return err
	}
	a, _ := args.(map[string]any)
	key, _ := a["group"].(string)
	if key == "" {
		return decode(v, out)
	}
	g := v.group(key)
	from := min((a["page"].(int)-1)*cleanupPage, len(g.Members))
	to := min(from+cleanupPage, len(g.Members))
	g.Members, g.More = g.Members[from:to], g.More+len(g.Members)-to
	return decode(cleanupView{Client: v.Client, Groups: []cleanupGroup{g}}, out)
}

var summaryWant = []string{
	"Cleanup · qbittorrent",
	"Imported and stopped · 540 · 1.7 TB · 538 can go · 2 only copy",
	"Given up · 12 · 40.0 GB · 9 can go · 3 checking",
	"Stuck, not grabbed · none",
	"Finished, not grabbed · 62 · 310.0 GB · 41 can go · 21 kept",
	"Left alone: 4 kept seeding · 1 on hold",
	"⏳ 3 being checked: send /cleanup again in a while.",
}

func TestCleanupSummarisesEachGroup(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Emoji, backlog())
	m := said(t, c, "/cleanup")
	if got := strings.Join(texts(m), "\n"); got != strings.Join(summaryWant, "\n") {
		t.Fatalf("got\n%s", got)
	}
	want := "🗑️ Remove Imported and stopped|🗑️ Remove Given up|🗑️ Remove Finished, not grabbed|" +
		"ℹ️ Details: Imported and stopped|ℹ️ Details: Given up|ℹ️ Details: Finished, not grabbed"
	if got := strings.Join(labels(m), "|"); got != want || len(m.Buttons) != 6 {
		t.Fatalf("got %s", got)
	}
	dataFits(t, m)
	said(t, c, "/cleanup qb")
	if a := tools.args["torrent_cleanup"]; len(a) != 2 || fmt.Sprint(a[0]) != "map[]" || fmt.Sprint(a[1]) != "map[client:qb]" {
		t.Fatalf("%v", a)
	}
}

func TestACleanSummary(t *testing.T) {
	v := cleanupView{Client: "qb", Groups: []cleanupGroup{{Key: "imported-stopped"}, {Key: "odd", Count: 1, Kept: 1}}}
	c, _ := cleanupTalk(t, marks.Text, v)
	m := said(t, c, "/cleanup")
	if got := strings.Join(texts(m), "\n"); got != "Cleanup · qb\nImported and stopped · none\nodd · 1 · 0 can go · 1 kept" {
		t.Fatalf("an unknown group keeps its key: %s", got)
	}
	if got := strings.Join(labels(m), "|"); got != "ⓘ Details: odd" {
		t.Fatalf("a group of one has details: %s", got)
	}
	v.Groups = v.Groups[:1]
	c, _ = cleanupTalk(t, marks.Text, v)
	m = said(t, c, "/cleanup")
	if got := strings.Join(texts(m), "\n"); got != "Cleanup · qb\nNothing to clean up in qb." || len(m.Buttons) != 0 {
		t.Fatalf("%s %v", got, labels(m))
	}
	v.Excluded.Held = 1
	c, _ = cleanupTalk(t, marks.Text, v)
	has(t, said(t, c, "/cleanup"), "Nothing to clean up in qb.\nLeft alone: 1 on hold")
	v.Excluded.KeepSeeding, v.Checking = 1, 1
	c, _ = cleanupTalk(t, marks.Text, v)
	has(t, said(t, c, "/cleanup"), "Left alone: 1 kept seeding · 1 on hold\n◷ 1 being checked: send /cleanup again in a while.")
	c, tools := cleanupTalk(t, marks.Text, v)
	tools.errs = map[string]error{"torrent_cleanup": errors.New("unavailable: qb cannot be reached")}
	if got := texts(said(t, c, "/cleanup")); got[0] != "△ Cannot read the cleanup right now: unavailable: qb cannot be reached." {
		t.Fatalf("%q", got)
	}
}

func TestTheKeptCountsByReason(t *testing.T) {
	g := cleanupGroup{Key: "given-up", Count: 3, Kept: 3, Members: []cleanupMember{{Verdict: "only-copy"}, {Verdict: "unknown"}, {Verdict: "in-library"}}}
	if got := g.line(); got != "Given up · 3 · 0 can go · 1 only copy · 1 files missing · 1 kept" {
		t.Fatal(got)
	}
	g.Kept = 4
	if got := g.line(); got != "Given up · 3 · 0 can go · 4 kept" {
		t.Fatalf("members that do not cover the kept ones only count: %s", got)
	}
	g.Kept, g.Removable = 0, 3
	if got := g.line(); got != "Given up · 3 · 3 can go" {
		t.Fatal(got)
	}
}

func TestConfirmingAGroupCarriesItsCount(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Emoji, backlog())
	ask := tap(t, c, said(t, c, "/cleanup"), "🗑️ Remove Imported and stopped")
	want := "Remove 538 torrents of 'Imported and stopped' from qbittorrent?\nLibrary files stay; duplicates are deleted; magnets are kept."
	if got := strings.Join(texts(ask), "\n"); got != want {
		t.Fatalf("got\n%s", got)
	}
	if got := strings.Join(labels(ask), "|"); got != "🗑️ Remove 538|Cancel" || len(ask.Buttons) != 1 {
		t.Fatal(got)
	}
	dataFits(t, ask)
	if got := texts(tap(t, c, ask, "Cancel")); got[0] != "Cancelled. Nothing was removed." || len(tools.args["confirm_torrent_cleanup"]) != 0 {
		t.Fatalf("%q", got)
	}
	if o, _ := c.handle(t.Context(), press(t, ask, "🗑️ Remove 538", 1)); o.ack == nil || o.ack.Text != "Already done." {
		t.Fatalf("one press uses the confirmation up: %+v", o.ack)
	}
	ask = tap(t, c, said(t, c, "/cleanup"), "🗑️ Remove Imported and stopped")
	done := tap(t, c, ask, "🗑️ Remove 538")
	if a := tools.args["confirm_torrent_cleanup"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[client:qbittorrent expect:538 group:imported-stopped]" {
		t.Fatalf("%v", a)
	}
	want = "✅ Removed 536 · kept 2 · failed 0\nShow.S01E04.1080p.WEB-GRP: kept, " + onlyCopy + "\nShow.S01E08.1080p.WEB-GRP: failed"
	if got := strings.Join(texts(done), "\n"); got != want {
		t.Fatalf("got\n%s", got)
	}
	if got := strings.Join(labels(done), "|"); got != "ℹ️ Details" {
		t.Fatal(got)
	}
	if got := texts(tap(t, c, done, "ℹ️ Details")); got[0] != "Imported and stopped · 540 · 1.7 TB · 538 can go · 2 only copy" {
		t.Fatalf("details of the group after the removal: %q", got[0])
	}
}

func TestTheConfirmationSaysWhatEachGroupDeletes(t *testing.T) {
	v := backlog()
	v.Groups[1].Removable = 1
	c, _ := cleanupTalk(t, marks.Text, v)
	if l := strings.Join(labels(tap(t, c, said(t, c, "/cleanup"), "ⓘ Details: Given up")), "|"); l != "Next »|⊖ Remove Given up|‹ Back" {
		t.Fatalf("details of a group with one to remove: %s", l)
	}
	ask := tap(t, c, said(t, c, "/cleanup"), "⊖ Remove Given up")
	if got := strings.Join(texts(ask), "\n"); got != "Remove 1 torrent of 'Given up' from qbittorrent?\nLibrary files stay; unfinished files are deleted; magnets are kept." {
		t.Fatal(got)
	}
	if got := strings.Join(labels(ask), "|"); got != "⊖ Remove 1|Cancel" {
		t.Fatal(got)
	}
}

func TestAChangedListAnswersWithTheNewSummaryAndAFreshConfirm(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Emoji, backlog())
	ask := tap(t, c, said(t, c, "/cleanup"), "🗑️ Remove Imported and stopped")
	changed := backlog()
	changed.Groups[0].Removable, changed.Groups[0].Kept = 537, 3
	tools.results["torrent_cleanup"] = changed
	tools.errs = map[string]error{"confirm_torrent_cleanup": errors.New("cleanup_changed: the group changed: 537 torrents are removable now")}
	m := tap(t, c, ask, "🗑️ Remove 538")
	got := texts(m)
	if got[0] != "⚠️ The list changed: 537 can go now." || got[2] != "Imported and stopped · 540 · 1.7 TB · 537 can go · 3 kept" ||
		got[len(got)-2] != "Remove 537 torrents of 'Imported and stopped' from qbittorrent?" {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if l := strings.Join(labels(m), "|"); l != "🗑️ Remove 537|Cancel" {
		t.Fatal(l)
	}
	tools.errs = nil
	tap(t, c, m, "🗑️ Remove 537")
	if a := tools.args["confirm_torrent_cleanup"]; len(a) != 2 || a[1]["expect"] != float64(537) {
		t.Fatalf("the fresh confirm carries the new count: %v", a)
	}
	ask = tap(t, c, said(t, c, "/cleanup"), "🗑️ Remove Imported and stopped")
	changed.Groups[0].Removable = 1
	tools.errs = map[string]error{"confirm_torrent_cleanup": errors.New("cleanup_changed: 1")}
	if got := texts(tap(t, c, ask, "🗑️ Remove 537")); got[0] != "⚠️ The list changed: 1 can go now." {
		t.Fatalf("one left to remove: %q", got[0])
	}
}

func TestAListThatEmptiedOrFailsToConfirm(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Text, backlog())
	ask := tap(t, c, said(t, c, "/cleanup"), "⊖ Remove Imported and stopped")
	empty := backlog()
	empty.Groups[0].Removable = 0
	tools.results["torrent_cleanup"] = empty
	tools.errs = map[string]error{"confirm_torrent_cleanup": errors.New("conflict: the group changed: 0 torrents are removable now")}
	m := tap(t, c, ask, "⊖ Remove 538")
	if got := texts(m); got[0] != "△ The list changed: none of 'Imported and stopped' can go now." || got[1] != "Cleanup · qbittorrent" {
		t.Fatalf("%q", got)
	}
	if l := labels(m); l[0] != "⊖ Remove Given up" {
		t.Fatalf("the summary's buttons: %q", l)
	}
	for _, c2 := range []struct {
		errs map[string]error
		want string
	}{
		{map[string]error{"confirm_torrent_cleanup": errors.New("the download client cannot do this")}, "⊘ the download client cannot do this."},
		{map[string]error{"confirm_torrent_cleanup": errors.New("cleanup_changed: 3"), "torrent_cleanup": errors.New("down")},
			"△ Cannot read the cleanup right now: down."},
	} {
		ask := tap(t, c, said(t, c, "/cleanup"), "⊖ Remove Given up")
		tools.errs = c2.errs
		if got := texts(tap(t, c, ask, "⊖ Remove 9")); got[0] != c2.want {
			t.Errorf("%q", got)
		}
		tools.errs = nil
	}
}

func TestDetailsListAGroupsMembersTenAPage(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Emoji, backlog())
	m := tap(t, c, said(t, c, "/cleanup"), "ℹ️ Details: Imported and stopped")
	if a := tools.args["torrent_cleanup"]; fmt.Sprint(a[1]) != "map[client:qbittorrent group:imported-stopped page:1]" {
		t.Fatalf("one group, its first page: %v", a)
	}
	got := texts(m)
	if len(got) != 12 || got[1] != "1. Show.S01E01.1080p.WEB-GRP · 12.0 GB · can go" ||
		got[2] != "2. Show.S01E02.1080p.WEB-GRP · 11.0 GB · can go (waited for a seeding slot past the limit)" ||
		got[4] != "4. Show.S01E04.1080p.WEB-GRP · 9.0 GB · kept: "+onlyCopy || got[11] != "Page 1 of 54" {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if l := strings.Join(labels(m), "|"); l != "Next »|🗑️ Remove Imported and stopped|‹ Back" {
		t.Fatal(l)
	}
	if got := strings.Join(texts(tap(t, c, m, "‹ Back")), "\n"); got != strings.Join(summaryWant, "\n") {
		t.Fatalf("back on the summary:\n%s", got)
	}
	m = tap(t, c, said(t, c, "/cleanup"), "ℹ️ Details: Finished, not grabbed")
	if l := strings.Join(labels(m), "|"); l != "Next »|🗑️ Remove Finished, not grabbed|‹ Back" {
		t.Fatal(l)
	}
	has(t, m, "10. Show.S01E10.1080p.WEB-GRP · 3.0 GB · kept: files missing or not visible")
}

func TestDetailsPages(t *testing.T) {
	v := cleanupView{Client: "qb", Groups: []cleanupGroup{{Key: "given-up", Count: 23, Removable: 0, Kept: 23,
		Members: members(23, map[int]cleanupMember{0: {Verdict: "checking"}})}}}
	for i := range v.Groups[0].Members[1:] {
		v.Groups[0].Members[i+1].Removable = false
	}
	c, tools := cleanupTalk(t, marks.Text, v)
	first := tap(t, c, said(t, c, "/cleanup"), "ⓘ Details: Given up")
	if got := texts(first); len(got) != 12 || got[1] != "1. Show.S01E01.1080p.WEB-GRP · 12.0 GB · kept: checking files" || got[11] != "Page 1 of 3" {
		t.Fatalf("%q", got)
	}
	if l := strings.Join(labels(first), "|"); l != "Next »|‹ Back" {
		t.Fatal(l)
	}
	second := tap(t, c, first, "Next »")
	if got := texts(second); got[1][:4] != "11. " || len(got) != 12 || got[11] != "Page 2 of 3" {
		t.Fatalf("%q", got)
	}
	if l := strings.Join(labels(second), "|"); l != "« Previous|Next »|‹ Back" {
		t.Fatal(l)
	}
	last := tap(t, c, second, "Next »")
	if got := texts(last); len(got) != 5 || got[3][:4] != "23. " || got[4] != "Page 3 of 3" {
		t.Fatalf("%q", got)
	}
	if l := strings.Join(labels(last), "|"); l != "« Previous|‹ Back" {
		t.Fatal(l)
	}
	if got := texts(tap(t, c, last, "« Previous")); got[1][:4] != "11. " {
		t.Fatalf("%q", got)
	}
	shrunk := v
	shrunk.Groups = []cleanupGroup{{Key: "given-up", Count: 5, Kept: 5, Members: v.Groups[0].Members[:5]}}
	tools.results["torrent_cleanup"] = shrunk
	got := texts(tap(t, c, last, "« Previous"))
	if len(got) != 6 || got[1][:3] != "1. " {
		t.Fatalf("a page past the end shows the last one: %q", got)
	}
	if a := tools.args["torrent_cleanup"]; fmt.Sprint(a[len(a)-2:]) != "[map[client:qb group:given-up page:2] map[client:qb group:given-up page:1]]" {
		t.Fatalf("%v", a[len(a)-2:])
	}
	for _, n := range []int{1, 10} { // the last page of a group that shrank to exactly one page
		shrunk.Groups = []cleanupGroup{{Key: "given-up", Count: n, Kept: n, Members: v.Groups[0].Members[:n]}}
		tools.results["torrent_cleanup"] = shrunk
		if got := texts(tap(t, c, last, "« Previous")); len(got) != n+1 || got[1][:3] != "1. " {
			t.Errorf("a group of %d: %q", n, got)
		}
	}
	tools.results["torrent_cleanup"] = cleanupView{Client: "qb", Groups: []cleanupGroup{{Key: "given-up"}}}
	calls := len(tools.args["torrent_cleanup"])
	if got := texts(tap(t, c, last, "« Previous")); got[0] != "△ This group is empty now; send /cleanup again." ||
		len(tools.args["torrent_cleanup"]) != calls+1 {
		t.Fatalf("an empty group is read once: %q", got)
	}
	tools.errs = map[string]error{"torrent_cleanup": errors.New("down")}
	if got := texts(tap(t, c, last, "« Previous")); got[0] != "△ Cannot read the cleanup right now: down." {
		t.Fatalf("%q", got)
	}
}

func TestTheCleanupReadsTheToolsShapes(t *testing.T) {
	out := mcp.CleanupOut{Client: "qb", CheckedAt: time.Now(), Checking: 2, Excluded: keeper.CleanupExcluded{KeepSeeding: 1, Held: 2},
		Groups: []mcp.CleanupGroupOut{{Key: lifecycle.GroupGivenUp, Count: 1, Size: 5, Removable: 1, Kept: 4, More: 9,
			Members: []mcp.CleanupMemberOut{{TorrentID: 3, Name: "A", Size: 5, Verdict: lifecycle.VerdictOnlyCopy, Removable: true, Why: "w",
				Waiting: true}}}}}
	var v cleanupView
	roundTrip(t, out, &v)
	g := v.Groups[0]
	m := g.Members[0]
	if v.Client != "qb" || v.Checking != 2 || v.Excluded.KeepSeeding != 1 || v.Excluded.Held != 2 || g.Key != "given-up" || g.Count != 1 ||
		g.Size != 5 || g.Removable != 1 || g.Kept != 4 || g.More != 9 || m.Name != "A" || m.Size != 5 || m.Verdict != "only-copy" ||
		!m.Removable || m.Why != "w" || !m.Waiting {
		t.Fatalf("%+v", v)
	}
	var r cleanupResult
	roundTrip(t, mcp.ConfirmCleanupOut{Results: []keeper.CleanupOutcome{{Name: "A", Outcome: "kept", Why: "w"}}, Removed: 1, Kept: 2, Failed: 3}, &r)
	if r.Removed != 1 || r.Kept != 2 || r.Failed != 3 || r.Results[0] != (cleanupOutcome{Name: "A", Outcome: "kept", Why: "w"}) {
		t.Fatalf("%+v", r)
	}
}

func roundTrip(t *testing.T, in, out any) {
	t.Helper()
	b, err := json.Marshal(in)
	if err == nil {
		err = json.Unmarshal(b, out)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// cleanupSamples are the cleanup's messages.
func cleanupSamples() []sample {
	summary := func(t *testing.T, f marks.Family) (*conv, *fakeTools, abi.ChatMessage) {
		c, tools := cleanupTalk(t, f, backlog())
		return c, tools, said(t, c, "/cleanup")
	}
	remove := func(f marks.Family) string { return marks.Of(f, marks.ActionRemove) + " Remove Imported and stopped" }
	confirm := func(f marks.Family) string { return marks.Of(f, marks.ActionRemove) + " Remove 538" }
	return []sample{
		{typ: "cleanup", name: "summary", title: "Cleanup · the groups", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			_, _, m := summary(t, f)
			return m
		}},
		{typ: "cleanup", name: "nothing", title: "Cleanup · nothing to clean up", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _ := cleanupTalk(t, f, cleanupView{Client: "qbittorrent", Groups: []cleanupGroup{{Key: "imported-stopped"}, {Key: "given-up"},
				{Key: "stuck-untracked"}, {Key: "finished-untracked"}}})
			return said(t, c, "/cleanup")
		}},
		{typ: "cleanup", name: "details", title: "Cleanup · a group's members", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _, m := summary(t, f)
			return tap(t, c, m, marks.Of(f, marks.NoteInfo)+" Details: Imported and stopped")
		}},
		{typ: "cleanup", name: "confirm", title: "Cleanup · confirm a group", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _, m := summary(t, f)
			return tap(t, c, m, remove(f))
		}},
		{typ: "cleanup", name: "result", title: "Cleanup · what the removal did", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _, m := summary(t, f)
			return tap(t, c, tap(t, c, m, remove(f)), confirm(f))
		}},
		{typ: "cleanup", name: "changed", title: "Cleanup · the list changed", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, tools, m := summary(t, f)
			ask := tap(t, c, m, remove(f))
			changed := backlog()
			changed.Groups[0].Removable, changed.Groups[0].Kept = 537, 3
			tools.results["torrent_cleanup"] = changed
			tools.errs = map[string]error{"confirm_torrent_cleanup": errors.New("cleanup_changed: the group changed: 537 torrents are removable now")}
			return tap(t, c, ask, confirm(f))
		}},
	}
}

func init() { sampleSets = append(sampleSets, cleanupSamples) }

// failingRand makes every new button token fail.
type failingRand struct{}

func (failingRand) Read([]byte) (int, error) { return 0, errors.New("no randomness") }

func withoutTokens(t *testing.T) {
	t.Helper()
	old := randReader
	randReader = failingRand{}
	t.Cleanup(func() { randReader = old })
}

func TestCleanupButtonsThatCannotBeStoredFail(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Emoji, backlog())
	ask := tap(t, c, said(t, c, "/cleanup"), "🗑️ Remove Imported and stopped")
	tools.errs = map[string]error{"confirm_torrent_cleanup": errors.New("cleanup_changed: 537")}
	withoutTokens(t)
	for _, run := range []func() (abi.ChatMessage, error){
		func() (abi.ChatMessage, error) {
			return c.confirmCleanup(t.Context(), msgFrom(1, ""), "qb", "given-up", 2)
		},
		func() (abi.ChatMessage, error) {
			return c.cleanupChanged(t.Context(), msgFrom(1, ""), action{Group: "imported-stopped"})
		},
	} {
		if _, err := run(); err == nil {
			t.Fatal("a button that cannot be stored is an error")
		}
	}
	if o, err := c.handle(t.Context(), press(t, ask, "🗑️ Remove 538", 1)); err == nil {
		t.Fatalf("%+v", o)
	}
}

func TestDetailsOfAGroupTheViewNoLongerHas(t *testing.T) {
	c, tools := cleanupTalk(t, marks.Text, backlog())
	m := tap(t, c, said(t, c, "/cleanup"), "ⓘ Details: Given up")
	tools.results["torrent_cleanup"] = cleanupView{Client: "qb"}
	if got := texts(tap(t, c, m, "‹ Back")); got[1] != "Nothing to clean up in qb." {
		t.Fatalf("%q", got)
	}
	if g := (cleanupView{}).group("given-up"); g.Key != "given-up" || g.Count != 0 {
		t.Fatalf("%+v", g)
	}
}
