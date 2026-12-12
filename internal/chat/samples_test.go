// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The samples of the views, answers and notifications that are not about
// one download, rendered through the conversation as a user meets them.

// renderFn renders one sample for a family.
type renderFn = func(t *testing.T, f marks.Family) abi.ChatMessage

// talk is a conversation in family f with the tools.
func talk(t *testing.T, f marks.Family, tools Tools) *conv {
	t.Helper()
	c, _, _ := newConv(t, &fakeTools{}, 1)
	c.tools, c.family = tools, f
	return c
}

// walk sends cmd and presses each label in turn; a label is built for the
// family, so the same walk works in both.
func walk(tools func() *fakeTools, wrap func(*fakeTools) Tools, cmd string, path ...func(marks.Family) string) renderFn {
	return func(t *testing.T, f marks.Family) abi.ChatMessage {
		var tt Tools = tools()
		if wrap != nil {
			tt = wrap(tools())
		}
		c := talk(t, f, tt)
		m := said(t, c, cmd)
		for _, label := range path {
			m = tap(t, c, m, label(f))
		}
		return m
	}
}

// word is a label without a mark.
func word(s string) func(marks.Family) string { return func(marks.Family) string { return s } }

// marked is a label with a mark in front.
func marked(key, s string) func(marks.Family) string {
	return func(f marks.Family) string { return marks.Of(f, key) + " " + s }
}

func browseSamples() []sample {
	noPoster := func() *fakeTools {
		tools := movieTools()
		tools.results["find_media"] = map[string]any{"candidates": []map[string]any{{"kind": "movie", "title": "Dune", "year": 2021,
			"ids": map[string]string{"tmdb": "5"}}}}
		return tools
	}
	inLibrary := func() *fakeTools {
		return &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": []map[string]any{
			{"kind": "tv", "title": "Show", "year": 2010, "inLibrary": true, "libraryId": 4, "ids": map[string]string{"tmdb": "9"},
				"rating": 8.4, "genres": []string{"Drama", "Crime", "Mystery"}, "creators": []string{"Ann Writer", "Bo Maker", "Cy Third"}},
			{"kind": "tv", "title": "Show Again", "year": 2019, "ids": map[string]string{"tmdb": "10"}, "rating": 6.9, "genres": []string{"Comedy"}},
			{"kind": "tv", "title": "Show", "year": 2010, "ids": map[string]string{"tmdb": "11"}}}}}}
	}
	none := func() *fakeTools {
		return &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": []map[string]any{}}}}
	}
	several := func() *fakeTools {
		return &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": []map[string]any{
			{"kind": "movie", "title": "Dune", "year": 2021, "ids": map[string]string{"tmdb": "1"}, "rating": 7.8,
				"genres": []string{"Science Fiction", "Adventure"}, "directors": []string{"Denis Villeneuve"}},
			{"kind": "movie", "title": "Dune", "year": 1984, "ids": map[string]string{"tmdb": "2"}, "rating": 6.5,
				"genres": []string{"Science Fiction"}, "directors": []string{"David Lynch"}, "inLibrary": true, "libraryId": 3},
			{"kind": "movie", "title": "Dune: Part Two", "year": 2024, "ids": map[string]string{"tmdb": "3"}, "rating": 8.2,
				"genres": []string{"Science Fiction", "Adventure", "Drama"}, "directors": []string{"Denis Villeneuve"}},
			{"kind": "movie", "title": "Dune", "year": 2021, "ids": map[string]string{"tmdb": "4"}}}}}}
	}
	music := func() *fakeTools {
		return &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": []map[string]any{
			{"kind": "music", "level": "artist", "title": "Band", "ids": map[string]string{"mbid": "a1"}, "genres": []string{"rock", "art rock"},
				"inLibrary": true, "libraryId": 2},
			{"kind": "music", "level": "artist", "title": "Band", "ids": map[string]string{"mbid": "a2"}, "genres": []string{"jazz"}},
			{"kind": "music", "level": "artist", "title": "The Band", "ids": map[string]string{"mbid": "a3"}}}}}}
	}
	many := func() *fakeTools {
		return &fakeTools{results: map[string]any{"find_media": map[string]any{"candidates": movies(9)}}}
	}
	itemMovie := func() *fakeTools {
		tools := movieTools()
		d := tools.results["get_media_details"].(map[string]any)
		d["directors"] = []string{"Denis Villeneuve"}
		d["ratings"] = []map[string]any{{"source": "TMDB", "value": 7.8, "scale": 10, "votes": 13000}}
		return tools
	}
	itemSeries := func() *fakeTools {
		tools := series()
		tools.results["get_media_details"].(map[string]any)["creators"] = []string{"Ann Writer", "Bo Maker"}
		return tools
	}
	season := []func(marks.Family) string{word("1"), word("Season 2 · 10 episodes · 2012")}
	return []sample{
		{typ: "results", name: "typical", title: "Search · results", render: walk(several, nil, "/movie dune")},
		{typ: "results", name: "in-library", title: "Search · one already in lootarr", render: walk(inLibrary, nil, "/tv show")},
		{typ: "results", name: "music", title: "Search · artists", render: walk(music, nil, "/music band")},
		{typ: "results", name: "paged", title: "Search · more than one page", render: walk(many, nil, "/movie dune")},
		{typ: "results", name: "none", title: "Search · nothing found", render: walk(none, nil, "/movie zzz")},
		{typ: "item", name: "movie", title: "A movie", render: walk(itemMovie, nil, "/movie dune", word("1"))},
		{typ: "item", name: "series", title: "A series with paged seasons", render: walk(itemSeries, nil, "/tv show", word("1"))},
		{typ: "item", name: "no-picture", title: "A movie without a poster", render: walk(noPoster, nil, "/movie dune", word("1"))},
		{typ: "season", name: "typical", title: "A season", render: walk(seasonTools, withSeason, "/tv show", season...)},
		{typ: "episodes", name: "typical", title: "Choose episodes", render: walk(seasonTools, withSeason, "/tv show",
			append(season, word("Episodes ›"), word(marks.Of(marks.Emoji, marks.ChoiceOff)+" 3. Ep 3"))...)},
		{typ: "artist", name: "typical", title: "An artist and their albums", render: walk(artistTools, nil, "/music band", word("1"))},
		{typ: "album", name: "typical", title: "An album", render: walk(artistTools, nil, "/music band", word("1"), word("Record (2010)"))},
	}
}

// addTools answer a movie download with the profiles and the indexers'
// health given.
func addTools(created bool, profiles []map[string]string, indexer string) func() *fakeTools {
	return func() *fakeTools {
		return &fakeTools{results: map[string]any{
			"find_media":        map[string]any{"candidates": movies(1)},
			"get_media_details": map[string]any{"title": "Dune 1", "year": 2021},
			"list_profiles":     map[string]any{"profiles": profiles},
			"request_movie":     map[string]any{"title": "Dune 1", "created": created},
			"get_health": map[string]any{"integrations": []map[string]any{
				{"ref": map[string]string{"type": "indexer", "key": "a"}, "status": indexer}}},
		}}
	}
}

func addSamples() []sample {
	two := []map[string]string{{"key": "hd", "name": "HD"}, {"key": "uhd", "name": "4K"}}
	open := []func(marks.Family) string{word("1"), marked(marks.ActionDownload, "Download")}
	return []sample{
		{typ: "profile", name: "typical", title: "Download · which quality profile",
			render: walk(addTools(true, two, "ok"), nil, "/movie dune", open...)},
		{typ: "added", name: "typical", title: "Download · added and searching",
			render: walk(addTools(true, two, "ok"), nil, "/movie dune", append(open, word("4K"))...)},
		{typ: "added", name: "queued", title: "Download · already wanted, search queued",
			render: walk(addTools(false, two[:1], "failing"), nil, "/movie dune", open...)},
	}
}

func removeSamples() []sample {
	pick := []func(marks.Family) string{marked(marks.KindMovie, "Dune (2021)")}
	return []sample{
		{typ: "remove", name: "pick", title: "Remove · which item", render: walk(libTools, nil, "/remove dune")},
		{typ: "remove", name: "confirm", title: "Remove · confirm", render: walk(libTools, nil, "/remove dune", pick...)},
		{typ: "remove", name: "done", title: "Remove · done", render: walk(libTools, nil, "/remove dune", append(pick, word("Remove, keep files"))...)},
	}
}

// pairing answers user 5's message, with a live code when coded.
func pairing(text string, coded bool) renderFn {
	return func(t *testing.T, f marks.Family) abi.ChatMessage {
		c, repo, now := newConv(t, &fakeTools{})
		c.family = f
		if coded {
			_ = repo.SetPairing(context.Background(), "phone", codeHash("ABCD-EFGH"), now.Add(pairingTTL))
		}
		o, err := c.handle(context.Background(), msgFrom(5, text))
		if err != nil || len(o.replies) != 1 {
			t.Fatalf("%s: %v", text, err)
		}
		return o.replies[0].msg
	}
}

func pairingSamples() []sample {
	return []sample{
		{typ: "pairing", name: "paired", title: "Pairing · paired", render: pairing("/pair abcd efgh", true)},
		{typ: "pairing", name: "wrong", title: "Pairing · wrong code", render: pairing("/pair WRONG-CODE", true)},
		{typ: "pairing", name: "expired", title: "Pairing · no valid code", render: pairing("/pair ABCD-EFGH", false)},
		{typ: "pairing", name: "private", title: "A stranger · the bot is private", render: pairing("/status", false)},
		{typ: "error", name: "slow-down", title: "Too many commands", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := talk(t, f, &fakeTools{})
			c.limit = newLimiter(1)
			said(t, c, "/help")
			return said(t, c, "/help")
		}},
	}
}

// healthIn renders /health in UTC so the waits read the same everywhere.
func healthIn(integrations ...map[string]any) renderFn {
	return inUTC(func(t *testing.T, f marks.Family) abi.ChatMessage {
		report := map[string]any{"integrations": integrations}
		if len(integrations) > 1 {
			withFolders(report)
		}
		return said(t, talk(t, f, &fakeTools{results: map[string]any{"get_health": report}}), "/health")
	})
}

// inUTC renders in UTC so times read the same everywhere.
func inUTC(render renderFn) renderFn {
	return func(t *testing.T, f marks.Family) abi.ChatMessage {
		old := time.Local
		time.Local = time.UTC
		defer func() { time.Local = old }()
		return render(t, f)
	}
}

// withFolders adds a missing and a fine root folder and a kind in shadow mode.
func withFolders(report map[string]any) map[string]any {
	report["rootFolders"] = []map[string]any{{"path": "/media/tv", "accessible": false}, {"path": "/media/m", "accessible": true}}
	report["modes"] = map[string]string{"tv": "active", "movie": "shadow"}
	return report
}

func healthSamples() []sample {
	ref := func(typ, key string) map[string]string { return map[string]string{"type": typ, "key": key} }
	ok := map[string]any{"ref": ref("indexer", "a"), "status": "ok"}
	wait := map[string]any{"ref": ref("indexer", "slow"), "status": "backed_off", "lastErrorMessage": "rate limited",
		"nextRetryAt": t0.Add(25 * time.Minute).Format(time.RFC3339)}
	failing := map[string]any{"ref": ref("indexer", "x"), "status": "failing", "lastErrorMessage": "timeout"}
	degraded := map[string]any{"ref": ref("downloader", "qb"), "status": "degraded"}
	return []sample{
		{typ: "health", name: "all-good", title: "Health · all good", render: healthIn(ok)},
		{typ: "health", name: "waits-only", title: "Health · only rate limits being waited out", render: healthIn(wait)},
		{typ: "health", name: "mixed", title: "Health · what needs a look", render: healthIn(failing, degraded, wait)},
		{typ: "health", name: "fixes", title: "Health · fix buttons and the link to the deployment", render: healthLinked(nil, failing, degraded, wait)},
		{typ: "health", name: "fixed", title: "Health · a fix that worked", render: healthLinked(fixedIndexer, failing, degraded, wait)},
		{typ: "health", name: "still-failing", title: "Health · a fix that did not help", render: healthLinked(still, failing, degraded, wait)},
	}
}

// fixedIndexer and still press the first fix button: the indexer works
// again, or still fails.
var (
	fixedIndexer = func(report map[string]any) map[string]any {
		after := maps.Clone(report)
		after["integrations"] = report["integrations"].([]map[string]any)[1:]
		return after
	}
	still = func(report map[string]any) map[string]any { return report }
)

// healthLinked renders /health with the deployment's address set; with
// press set, the first fix button is pressed and health then reads as
// press makes it.
func healthLinked(press func(map[string]any) map[string]any, integrations ...map[string]any) renderFn {
	return inUTC(func(t *testing.T, f marks.Family) abi.ChatMessage {
		report := withFolders(map[string]any{"integrations": integrations, "link": "https://lootarr.example.invalid/#/system/health"})
		var after map[string]any
		if press != nil {
			after = press(report)
		}
		c := talk(t, f, &healthTools{fakeTools: &fakeTools{results: map[string]any{"get_health": report}}, after: after})
		m := said(t, c, "/health")
		if press == nil {
			return m
		}
		return tap(t, c, m, marks.Of(f, marks.ActionRefresh)+" 1")
	})
}

// notified is the notification of ev with every group switched on.
func notified(ev domain.Event) renderFn {
	return func(t *testing.T, f marks.Family) abi.ChatMessage {
		m, _, ok := notification(ev, []string{abi.NotifyGrab, abi.NotifyImport, abi.NotifyDownloadFailed, abi.NotifyHealth}, f)
		if !ok {
			t.Fatalf("%s: not sent", ev.Type)
		}
		return m
	}
}

func notifySamples() []sample {
	const release = "Dune.Part.Two.2024.2160p.WEB-DL-GRP"
	dune := []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 3}, Title: "Dune: Part Two"}}
	return []sample{
		{typ: "notify", name: "grab", title: "Notification · grabbed", render: notified(domain.Event{Type: domain.EvGrabSent, Items: dune,
			Data: domain.GrabEventData{Release: domain.Release{Title: release}, Decision: domain.Decision{Quality: "WEBDL-2160p"}, Downloader: "qbit"}})},
		{typ: "notify", name: "import", title: "Notification · imported", render: notified(domain.Event{Type: domain.EvImportCompleted, Items: dune})},
		{typ: "notify", name: "failed", title: "Notification · download failed", render: notified(domain.Event{Type: domain.EvDownloadFailed,
			Items: dune, Data: domain.DownloadEventData{Title: release, Reason: "missingFiles"}})},
		{typ: "notify", name: "health", title: "Notification · an integration stopped working", render: notified(domain.Event{
			Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer", Key: "x"},
				"from": domain.HealthDegraded, "to": domain.HealthFailing, "message": "timeout"}})},
	}
}

// rung is the message a priority event leaves for the one allowed user.
func rung(ev domain.Event) renderFn {
	return func(t *testing.T, f marks.Family) abi.ChatMessage {
		fx := newRunner(t, 1)
		fx.r.conv.family = f
		fx.r.conv.tools = &fakeTools{results: map[string]any{"answer_priority": rescuer.Answered{}}}
		if err := fx.r.notify(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
		return pending(t, fx)[0].Message
	}
}

func rungSamples() []sample {
	retry := t0.Add(30 * time.Minute)
	return []sample{
		{typ: "rung", name: "started", title: "Priority · at the top of the queue",
			render: rung(prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{Downloader: "qbit", QueuePos: 1}))},
		{typ: "rung", name: "started-no-queue", title: "Priority · a client without a queue",
			render: rung(prioEvent(domain.EvPriorityStarted, domain.PriorityEventData{Downloader: "sab", NoQueue: true}))},
		{typ: "rung", name: "switched", title: "Priority · switched to a release with seeders",
			render: rung(prioEvent(domain.EvPrioritySwitched, domain.PriorityEventData{From: &domain.PrioritySide{DownloadID: 9, Title: "Dune.2160p"},
				To: &domain.PrioritySide{DownloadID: 10, Title: "Dune.B.2160p", Level: "2160p", Seeders: 140}}))},
		{typ: "rung", name: "switched-downgrade", title: "Priority · took a lower quality as chosen",
			render: rung(prioEvent(domain.EvPrioritySwitched, domain.PriorityEventData{Note: "downgrade", From: &domain.PrioritySide{Title: "Dune.2160p"},
				To: &domain.PrioritySide{Title: "Dune.1080p", Level: "1080p", Seeders: 90}}))},
		{typ: "rung", name: "asked", title: "Priority · take a lower quality?",
			render: rung(prioEvent(domain.EvPriorityAsked, domain.PriorityEventData{Step: "asked", From: &domain.PrioritySide{Level: "2160p"},
				Levels: []domain.PriorityRung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}}))},
		{typ: "rung", name: "noted", title: "Priority · the search is queued",
			render: rung(prioEvent(domain.EvPriorityNoted, domain.PriorityEventData{Note: rescuer.NoteQueued, RetryAt: &retry}))},
		{typ: "rung", name: "ended", title: "Priority · done, imported",
			render: rung(prioEvent(domain.EvPriorityEnded, domain.PriorityEventData{Why: rescuer.WhyImported}))},
	}
}

// prioTalk is a conversation whose priority tools answer with results.
func prioTalk(t *testing.T, f marks.Family, results map[string]any, errs map[string]error) *conv {
	return talk(t, f, &fakeTools{results: results, errs: errs})
}

func prioritySamples() []sample {
	asked := duneView
	asked.Step, asked.Levels = "asked", []rescuer.Rung{{Level: "1080p", Seeders: 90}, {Level: "720p", Seeders: 400}}
	u := msgFrom(1, "")
	return []sample{
		{typ: "priority", name: "list", title: "Priority · the list", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			return said(t, prioTalk(t, f, map[string]any{"list_priorities": rescuer.Listing{Priorities: []rescuer.View{duneView}, Max: 3,
				Downloads: []rescuer.View{otherView}, Total: 1}}, nil), "/priority")
		}},
		{typ: "priority", name: "list-empty", title: "Priority · nothing prioritised", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			return said(t, prioTalk(t, f, map[string]any{"list_priorities": rescuer.Listing{Max: 3, Downloads: []rescuer.View{otherView},
				Total: 1}}, nil), "/priority")
		}},
		{typ: "priority", name: "question", title: "Priority · the question answered", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := prioTalk(t, f, map[string]any{
				"list_priorities": rescuer.Listing{Max: 3, Download: &asked, Eligible: &rescuer.Eligibility{OK: true}},
				"answer_priority": rescuer.Answered{Priority: asked, Switched: &rescuer.Switch{To: rescuer.Side{Title: "Dune.1080p", Level: "1080p",
					Seeders: 90}, Downgrade: &domain.Downgrade{From: "2160p", To: "1080p"}}}}, nil)
			m, err := c.cardView(context.Background(), u, action{Download: 9})
			if err != nil {
				t.Fatal(err)
			}
			return tap(t, c, m, "1080p · 90 seeders")
		}},
		{typ: "priority", name: "releases", title: "Priority · other releases", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := prioTalk(t, f, map[string]any{"list_priority_releases": releasePage(1)}, nil)
			m, err := c.prioReleases(context.Background(), u, action{Priority: 4, Title: "Dune.2160p"})
			if err != nil {
				t.Fatal(err)
			}
			return m
		}},
		{typ: "priority", name: "confirm-grab", title: "Priority · grab a release set aside?", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := prioTalk(t, f, map[string]any{"list_priority_releases": releasePage(1)},
				map[string]error{"grab_priority_release": errors.New("needs_confirm: Too large")})
			m, err := c.prioReleases(context.Background(), u, action{Priority: 4, Title: "Dune.2160p"})
			if err != nil {
				t.Fatal(err)
			}
			return tap(t, c, m, "Grab 2")
		}},
		{typ: "priority", name: "limit", title: "Priority · the most allowed already", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c := prioTalk(t, f, map[string]any{"list_priorities": rescuer.Listing{Max: 2, Priorities: []rescuer.View{duneView, otherView}}},
				map[string]error{"prioritize_download": errors.New("limit: 2")})
			m, err := c.prioritise(context.Background(), u, action{Download: 12})
			if err != nil {
				t.Fatal(err)
			}
			return m
		}},
	}
}

func init() {
	sampleSets = append(sampleSets, browseSamples, addSamples, removeSamples, pairingSamples, healthSamples, notifySamples,
		rungSamples, prioritySamples)
}
