// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func movies(n int) []map[string]any {
	var out []map[string]any
	for i := 1; i <= n; i++ {
		out = append(out, map[string]any{"kind": "movie", "title": fmt.Sprintf("Dune %d", i), "year": 2020 + i,
			"ids": map[string]string{"tmdb": fmt.Sprint(100 + i)}})
	}
	return out
}

// press returns the update for pressing the button with label on m.
func press(t *testing.T, m abi.ChatMessage, label string, user int64) abi.ChatUpdate {
	t.Helper()
	for _, row := range m.Buttons {
		for _, b := range row {
			if b.Label == label {
				return abi.ChatUpdate{ID: 9, Type: abi.UpdateButton, ChatID: user, UserID: user, MessageID: 77, ButtonID: "cb", Data: b.Data}
			}
		}
	}
	t.Fatalf("no button %q in %v", label, m.Buttons)
	return abi.ChatUpdate{}
}

func labels(m abi.ChatMessage) []string {
	var out []string
	for _, row := range m.Buttons {
		for _, b := range row {
			out = append(out, b.Label)
		}
	}
	return out
}

// only returns a check of an outcome with exactly one reply.
func only(t *testing.T) func(outcome, error) reply {
	return func(o outcome, err error) reply {
		t.Helper()
		if err != nil || len(o.replies) != 1 {
			t.Fatalf("%d replies, %v", len(o.replies), err)
		}
		return o.replies[0]
	}
}

func TestSearchPagesResultsAsButtonsAndEditsInPlace(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": movies(10), "notes": []string{"music: provider down"}}}}
	c, _, _ := newConv(t, tools, 1)
	first := only(t)(c.handle(ctx, msgFrom(1, "/movie dune")))
	if got := texts(first.msg); got[0] != "🔍 dune · 10 found · page 1 of 2" || got[1] != "⚠️ music: provider down" || len(got) != 10 {
		t.Fatal(got)
	}
	if l := labels(first.msg); strings.Join(l, " ") != "1 2 3 4 5 6 7 8 Next »" {
		t.Fatal(l)
	}
	if rows := len(first.msg.Buttons); rows != 3 || len(first.msg.Buttons[0]) != 4 || len(first.msg.Buttons[1]) != 4 {
		t.Fatalf("index buttons four a row: %v", first.msg.Buttons)
	}
	if got := texts(first.msg)[2]; got != "1. 🎬 Dune 1 (2021)" {
		t.Fatal(got)
	}
	if a := tools.args["find_media"][0]; a["query"] != "dune" || a["kind"] != "movie" {
		t.Fatal(a)
	}
	o, err := c.handle(ctx, press(t, first.msg, "Next »", 1))
	second := only(t)(o, err)
	if second.editID != 77 || o.ack != nil {
		t.Fatalf("paging edits the message (the runner sends its receipt): %+v %+v", second, o.ack)
	}
	if l := labels(second.msg); strings.Join(l, " ") != "9 10 « Previous" || texts(second.msg)[2] != "9. 🎬 Dune 9 (2029)" {
		t.Fatal(l, texts(second.msg))
	}
	if len(tools.args["find_media"]) != 1 {
		t.Fatal("paging searched again")
	}
	back := only(t)(c.handle(ctx, press(t, second.msg, "« Previous", 1)))
	if texts(back.msg)[0] != "🔍 dune · 10 found · page 1 of 2" {
		t.Fatal(texts(back.msg))
	}
	item := only(t)(c.handle(ctx, press(t, second.msg, "10", 1)))
	if a := tools.args["get_media_details"]; len(a) != 1 || a[0]["tmdbId"] != 110.0 {
		t.Fatalf("an index opens its own result: %v %v", a, texts(item.msg))
	}
}

func TestResultLinesCarryTheFactsAndTheLibraryMark(t *testing.T) {
	r := candidate{Kind: "movie", Title: "Dune", Year: 2021, Rating: 7.84, Genres: []string{"Science Fiction", "Adventure", "Drama"},
		Directors: []string{"Denis Villeneuve"}, InLibrary: true, Link: "https://www.themoviedb.org/movie/1"}
	for f, want := range map[marks.Family]string{
		marks.Emoji: "3. 🎬 🏠 Dune (2021) · ⭐ 7.8 · Science Fiction, Adventure · Villeneuve · TMDB",
		marks.Text:  "3. ◉ ⌂ Dune (2021) · ★ 7.8 · Science Fiction, Adventure · Villeneuve · TMDB",
	} {
		spans := resultLine(3, r, f)
		if got := spansText(spans); got != want {
			t.Errorf("%s: %q", f, got)
		}
		if spans[1].Style != abi.StyleBold || spans[1].Text != "Dune (2021)" || spans[len(spans)-1].Style != abi.StyleLink {
			t.Errorf("name bold, site a link: %+v", spans)
		}
	}
	tv := candidate{Kind: "tv", Title: "Show", Rating: 8, Creators: []string{"Ann Lee", "Bo Lee", "Cy Fox", "Di Day"}}
	if got := spansText(resultLine(1, tv, marks.Emoji)); got != "1. 📺 Show · ⭐ 8.0 · Lee, Fox" {
		t.Errorf("at most two surnames, once each: %q", got)
	}
	bare := candidate{Kind: "music", Title: "Band", Genres: []string{"rock"}}
	if got := spansText(resultLine(2, bare, marks.Emoji)); got != "2. 🎵 Band · rock" {
		t.Errorf("unknown facts left out: %q", got)
	}
	if got := spansText(resultLine(4, candidate{Kind: "movie", Title: "X"}, marks.Emoji)); got != "4. 🎬 X" {
		t.Errorf("no facts, no separator: %q", got)
	}
}

func TestSurnames(t *testing.T) {
	for in, want := range map[string]string{"": "", "Denis Villeneuve": "Villeneuve", "Cher": "Cher", "  Bong  Joon Ho ": "Ho"} {
		if got := surname(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	if got := surnames([]string{"", "A B"}); len(got) != 1 || got[0] != "B" {
		t.Errorf("empty names left out: %v", got)
	}
}

func TestSearchAnswersWhenNothingCanBeFound(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": []any{}}}}
	c, _, _ := newConv(t, tools, 1)
	cases := map[string]string{
		"/search":      "What should I look for? For example: /search dune",
		"/tv":          "What should I look for? For example: /tv dune",
		"/music zzz":   "No music found for “zzz”.",
		"/search zzz":  "No movies, series and music found for “zzz”.",
		"/series dune": "No series found for “dune”.",
	}
	for in, want := range cases {
		if got := one(c.handle(ctx, msgFrom(1, in))); got != want {
			t.Errorf("%s → %q", in, got)
		}
	}
	tools.results["find_media"] = map[string]any{"candidates": []any{}, "notes": []string{"movie: metadata unreachable"}}
	if got := one(c.handle(ctx, msgFrom(1, "/movie dune"))); got != "Searching is unavailable right now; try again later.\n⚠️ movie: metadata unreachable" {
		t.Fatal(got)
	}
	tools.errs = map[string]error{"find_media": errors.New("timeout")}
	if got := one(c.handle(ctx, msgFrom(1, "/movie dune"))); got != "⚠️ Searching is unavailable right now: timeout. Try again later." {
		t.Fatal(got)
	}
}

// openFirst searches and opens the first result's view.
func openFirst(t *testing.T, c *conv, cmd, label string) (reply, reply) {
	t.Helper()
	ctx := context.Background()
	results := only(t)(c.handle(ctx, msgFrom(1, cmd)))
	item := only(t)(c.handle(ctx, press(t, results.msg, label, 1)))
	return results, item
}

func TestDownloadAsksForAProfileThenAdds(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{
		"find_media":        map[string]any{"candidates": movies(1)},
		"get_media_details": map[string]any{"title": "Dune 1", "year": 2021},
		"list_profiles":     map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}, {"key": "uhd", "name": "4K <best>"}}},
		"request_movie":     map[string]any{"title": "Dune 1", "created": true},
		"get_health":        map[string]any{"integrations": []map[string]any{{"ref": map[string]string{"type": "indexer", "key": "a"}, "status": "ok"}}},
	}}
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/movie dune", "1")
	picker := only(t)(c.handle(ctx, press(t, item.msg, "⬇️ Download", 1)))
	if texts(picker.msg)[0] != "Which quality profile for Dune 1 (2021)?" || strings.Join(labels(picker.msg), "|") != "HD|4K <best>|‹ Back" {
		t.Fatal(texts(picker.msg), labels(picker.msg))
	}
	if a := tools.args["list_profiles"][0]; a["kind"] != "movie" {
		t.Fatal(a)
	}
	added := only(t)(c.handle(ctx, press(t, picker.msg, "4K <best>", 1)))
	if got := strings.Join(texts(added.msg), "\n"); got != "✅ Added Dune 1 (2021)\nQuality profile: 4K <best>\n🔍 Searching for it now." || added.editID != 77 {
		t.Fatal(got)
	}
	if a := tools.args["request_movie"][0]; a["tmdbId"] != 101.0 || a["profileKey"] != "uhd" || len(a) != 2 {
		t.Fatal(a)
	}
	back := only(t)(c.handle(ctx, press(t, picker.msg, "‹ Back", 1)))
	if texts(back.msg)[0] != "🎬 Dune 1" {
		t.Fatal(texts(back.msg))
	}
}

func TestDownloadWithOneProfileQueuedSearchAndFailures(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{
		"find_media":        map[string]any{"candidates": movies(1)},
		"get_media_details": map[string]any{"title": "Dune 1", "year": 2021},
		"list_profiles":     map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}}},
		"request_movie":     map[string]any{"title": "Dune 1", "created": false},
		"get_health": map[string]any{"integrations": []map[string]any{
			{"ref": map[string]string{"type": "indexer", "key": "a"}, "status": "failing"},
			{"ref": map[string]string{"type": "indexer", "key": "b"}, "status": "backed_off"}}},
	}}
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/movie dune", "1")
	added := only(t)(c.handle(ctx, press(t, item.msg, "⬇️ Download", 1)))
	want := "Dune 1 (2021) is already in lootarr\n⏳ The indexers cannot be reached right now, so the search is queued and runs when they are back."
	if got := strings.Join(texts(added.msg), "\n"); got != want {
		t.Fatal(got)
	}
	if _, ok := tools.args["request_movie"][0]["profileKey"]; ok {
		t.Fatal("a single profile is not sent")
	}
	tools.errs = map[string]error{"request_movie": errors.New("refused: movie is disabled in lootarr"), "list_profiles": errors.New("x")}
	again := only(t)(c.handle(ctx, press(t, item.msg, "⬇️ Download", 1)))
	if got := texts(again.msg)[0]; got != "⚠️ Could not add Dune 1 (2021): refused: movie is disabled in lootarr." {
		t.Fatal(got)
	}
}

func TestDownloadOfALibraryItemAsksNoProfile(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{
		"find_media":        map[string]any{"candidates": []map[string]any{{"kind": "tv", "title": "Show", "inLibrary": true, "libraryId": 4, "ids": map[string]string{"tmdb": "9"}}}},
		"get_media_details": map[string]any{"title": "Show", "inLibrary": true, "seasons": []map[string]any{{"number": 0}, {"number": 1}, {"number": 2}}},
		"list_profiles":     map[string]any{"profiles": []map[string]string{{"key": "hd", "name": "HD"}, {"key": "uhd", "name": "UHD"}}},
		"request_show":      map[string]any{"title": "Show", "created": false},
	}}
	c, _, _ := newConv(t, tools, 1)
	_, item := openFirst(t, c, "/tv show", "1")
	if !strings.Contains(strings.Join(texts(item.msg), "\n"), "🏠 In lootarr") {
		t.Fatal(texts(item.msg))
	}
	got := only(t)(c.handle(ctx, press(t, item.msg, "⬇️ Download all", 1)))
	if texts(got.msg)[0] != "Show is already in lootarr" || len(tools.args["list_profiles"]) != 0 {
		t.Fatal(texts(got.msg))
	}
	if a := tools.args["request_show"][0]; fmt.Sprint(a["seasons"]) != "[1 2]" {
		t.Fatalf("everything of a library series is its seasons: %v", a)
	}
}

func TestRequestArgs(t *testing.T) {
	cases := []struct {
		c    candidate
		tool string
		args string
	}{
		{candidate{Kind: "movie", IDs: map[string]string{"tmdb": "5"}}, "request_movie", "map[tmdbId:5]"},
		{candidate{Kind: "tv", IDs: map[string]string{"tmdb": "6", "tvdb": "7"}}, "request_show", "map[tmdbId:6]"},
		{candidate{Kind: "tv", IDs: map[string]string{"tvdb": "7"}}, "request_show", "map[tvdbId:7]"},
		{candidate{Kind: "music", Level: "album", IDs: map[string]string{"mbid": "al", "artistMbid": "ar"}}, "request_music", "map[artistMbid:ar]"},
		{candidate{Kind: "music", Level: "album", IDs: map[string]string{"mbid": "al"}}, "request_music", "map[artistMbid:al]"},
		{candidate{Kind: "music", Level: "artist", IDs: map[string]string{"mbid": "ar"}}, "request_music", "map[artistMbid:ar]"},
	}
	for _, tc := range cases {
		tool, args, ok := requestArgs(tc.c)
		if !ok || tool != tc.tool || fmt.Sprint(args) != tc.args {
			t.Errorf("%+v → %s %v %v", tc.c, tool, args, ok)
		}
	}
	for _, c := range []candidate{{Kind: "movie"}, {Kind: "book", IDs: map[string]string{"mbid": "x"}}, {Kind: "tv", IDs: map[string]string{"tmdb": "x"}}} {
		if _, _, ok := requestArgs(c); ok {
			t.Errorf("%+v accepted", c)
		}
	}
	tools := &fakeTools{}
	c, _, _ := newConv(t, tools, 1)
	m, _ := c.add(context.Background(), &candidate{Kind: "book", Title: "B"}, download{}, profileChoice{})
	if texts(m)[0] != "⚠️ lootarr cannot add B from here; add it in the web interface." || len(tools.calls) != 0 {
		t.Fatal(texts(m))
	}
}

func TestCandidateNames(t *testing.T) {
	if n := (candidate{Title: "Teardrop", Artist: "Massive Attack", Year: 1998}).name(); n != "Teardrop – Massive Attack (1998)" {
		t.Fatal(n)
	}
	if n := (candidate{Title: "X"}).name(); n != "X" {
		t.Fatal(n)
	}
}

func TestResultPagesAtTheirEdges(t *testing.T) {
	ctx := context.Background()
	c, _, _ := newConv(t, &fakeTools{}, 1)
	u := msgFrom(1, "")
	eight := action{Kind: actPage, Query: "q", Results: candidatesOf(8)}
	m, err := c.resultsView(ctx, u, eight)
	if err != nil || texts(m)[0] != "🔍 q · 8 found" || len(m.Buttons) != 2 || len(labels(m)) != 8 {
		t.Fatalf("one page has no page count and no navigation: %v %v %v", texts(m), labels(m), err)
	}
	nine := action{Kind: actPage, Query: "q", Results: candidatesOf(9)}
	nine.Page = 9 // past the end: the last page
	if m, _ := c.resultsView(ctx, u, nine); texts(m)[0] != "🔍 q · 9 found · page 2 of 2" || len(m.Buttons) != 2 {
		t.Fatalf("%v %v", texts(m), labels(m))
	}
	nine.Page = -3
	if m, _ := c.resultsView(ctx, u, nine); texts(m)[0] != "🔍 q · 9 found · page 1 of 2" || labels(m)[8] != "Next »" {
		t.Fatalf("%v %v", texts(m), labels(m))
	}
	sixteen := action{Kind: actPage, Query: "q", Results: candidatesOf(16)}
	if m, _ := c.resultsView(ctx, u, sixteen); texts(m)[0] != "🔍 q · 16 found · page 1 of 2" {
		t.Fatalf("%v", texts(m))
	}
}

func candidatesOf(n int) []candidate {
	var out []candidate
	for i := 0; i < n; i++ {
		out = append(out, candidate{Kind: "movie", Title: fmt.Sprint("M", i), IDs: map[string]string{"tmdb": "1"}})
	}
	return out
}

func TestSmallestIDsAndYears(t *testing.T) {
	for _, c := range []candidate{{Kind: "movie", IDs: map[string]string{"tmdb": "1"}}, {Kind: "tv", IDs: map[string]string{"tvdb": "1"}},
		{Kind: "tv", IDs: map[string]string{"tmdb": "1"}}} {
		if _, args, ok := requestArgs(c); !ok || fmt.Sprint(args) == "" {
			t.Errorf("%+v refused", c)
		}
	}
	for _, c := range []candidate{{Kind: "movie", IDs: map[string]string{"tmdb": "0"}}, {Kind: "movie", IDs: map[string]string{"tmdb": "-4"}}} {
		if _, _, ok := requestArgs(c); ok {
			t.Errorf("%+v accepted", c)
		}
	}
	if n := (candidate{Title: "X", Year: 1}).name(); n != "X (1)" {
		t.Fatal(n)
	}
	if n := (libItem{Title: "X", Year: 1}).name(); n != "X (1)" {
		t.Fatal(n)
	}
}

func TestIndexersDown(t *testing.T) {
	ix := func(statuses ...string) map[string]any {
		var list []map[string]any
		for _, s := range statuses {
			list = append(list, map[string]any{"ref": map[string]string{"type": "indexer", "key": s}, "status": s})
		}
		list = append(list, map[string]any{"ref": map[string]string{"type": "downloader", "key": "qb"}, "status": "failing"})
		return map[string]any{"integrations": list}
	}
	cases := []struct {
		health map[string]any
		down   bool
	}{
		{ix(), false}, {ix("failing"), true}, {ix("ok"), false}, {ix("failing", "ok"), false}, {ix("action_needed", "backed_off"), true},
	}
	for _, tc := range cases {
		c, _, _ := newConv(t, &fakeTools{results: map[string]any{"get_health": tc.health}}, 1)
		if got := c.indexersDown(context.Background()); got != tc.down {
			t.Errorf("%v → %v", tc.health, got)
		}
	}
	c, _, _ := newConv(t, &fakeTools{errs: map[string]error{"get_health": errors.New("x")}}, 1)
	if c.indexersDown(context.Background()) {
		t.Fatal("unknown health is not down")
	}
}

// Lookups at the providers answer within a bound: a provider that stalls
// (retrying an overloaded service, say) cannot hold the chat up for long,
// while commands that change something run to the end.
func TestProviderLookupsAreTimeBoxed(t *testing.T) {
	ctx := context.Background()
	tools := &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": movies(1)},
		"get_media_details": map[string]any{"title": "Dune 1"}, "list_client_torrents": map[string]any{}}}
	c, _, _ := newConv(t, tools, 1)
	first := only(t)(c.handle(ctx, msgFrom(1, "/movie dune")))
	only(t)(c.handle(ctx, press(t, first.msg, "1", 1)))
	for _, tool := range []string{"find_media", "get_media_details"} {
		if b := tools.budget[tool]; b <= lookupBudget-time.Second || b > lookupBudget {
			t.Fatalf("%s ran with %s; want about %s", tool, b, lookupBudget)
		}
	}
	only(t)(c.handle(ctx, msgFrom(1, "/status")))
	if b := tools.budget["list_client_torrents"]; b != 0 {
		t.Fatalf("a lootarr read got a budget of %s", b)
	}
}

func TestALowRatingIsStillShown(t *testing.T) {
	low := candidate{Rating: 0.5}.facts(marks.Text)
	if !strings.Contains(low, "0.5") {
		t.Fatalf("a rating under one is shown: %q", low)
	}
	if none := (candidate{}).facts(marks.Text); none != "" {
		t.Fatalf("no rating, no facts: %q", none)
	}
}
