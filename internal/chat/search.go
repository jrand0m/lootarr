// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// candidate is one find_media match.
type candidate struct {
	Kind      string            `json:"kind"`
	Level     string            `json:"level,omitempty"`
	Title     string            `json:"title"`
	Artist    string            `json:"artist,omitempty"`
	Year      int               `json:"year,omitempty"`
	IDs       map[string]string `json:"ids"`
	InLibrary bool              `json:"inLibrary"`
	LibraryID int64             `json:"libraryId,omitempty"`
}

// name is how a candidate reads: title, artist, year.
func (c candidate) name() string {
	s := c.Title
	if c.Artist != "" {
		s += " – " + c.Artist
	}
	if c.Year > 0 {
		s += fmt.Sprintf(" (%d)", c.Year)
	}
	return s
}

// pageSize is how many results one page shows.
const pageSize = 5

// kindNames are the words for each media kind in messages.
var kindNames = map[string]string{"movie": "movies", "tv": "series", "music": "music", "": "movies, series and music"}

// search runs /search, /movie, /tv and /music: one lookup, results paged by
// five as buttons. When a provider cannot be reached the answer says so.
func (c *conv) search(ctx context.Context, u abi.ChatUpdate, kind, q string) (outcome, error) {
	if q == "" {
		return answer(u.ChatID, say("What should I look for? For example: /"+map[string]string{"": "search", "movie": "movie", "tv": "tv", "music": "music"}[kind]+" dune")), nil
	}
	var found struct {
		Candidates []candidate `json:"candidates"`
		Notes      []string    `json:"notes"`
	}
	args := map[string]any{"query": q}
	if kind != "" {
		args["kind"] = kind
	}
	if err := c.call(ctx, "find_media", args, &found); err != nil {
		return answer(u.ChatID, say("Searching is unavailable right now: "+toolError(err)+" Try again later.")), nil
	}
	if len(found.Candidates) == 0 {
		return answer(u.ChatID, noResults(kind, q, found.Notes)), nil
	}
	m, err := c.resultsView(ctx, u, action{Kind: actPage, Query: q, MediaKind: kind, Results: found.Candidates, Notes: found.Notes})
	return answer(u.ChatID, m), err
}

// noResults explains an empty search: nothing matched, or the providers
// could not be asked.
func noResults(kind, q string, notes []string) abi.ChatMessage {
	if len(notes) == 0 {
		return say(fmt.Sprintf("No %s found for “%s”.", kindNames[kind], q))
	}
	m := say("Searching is unavailable right now; try again later.")
	for _, n := range notes {
		m.Lines = append(m.Lines, line(plain("⚠️ "+n)))
	}
	return m
}

// resultsView renders one page of results with a button per result and
// previous/next buttons that edit the message in place.
func (c *conv) resultsView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	pages := (len(a.Results) + pageSize - 1) / pageSize
	p := min(max(a.Page, 0), pages-1)
	head := fmt.Sprintf("🔍 %s · %d found", a.Query, len(a.Results))
	if pages > 1 {
		head += fmt.Sprintf(" · page %d of %d", p+1, pages)
	}
	m := message(line(bold(head)))
	for _, n := range a.Notes {
		m.Lines = append(m.Lines, line(plain("⚠️ "+n)))
	}
	for _, r := range a.Results[p*pageSize : min((p+1)*pageSize, len(a.Results))] {
		pick := r
		tok, err := c.token(ctx, u, action{Kind: actPick, Pick: &pick}, browseTTL, "")
		if err != nil {
			return m, err
		}
		m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: buttonText(resultLabel(r)), Data: tok}})
	}
	nav, err := c.navigation(ctx, u, a, p, pages)
	if len(nav) > 0 {
		m.Buttons = append(m.Buttons, nav)
	}
	return m, err
}

func resultLabel(r candidate) string {
	label := kindMarks[r.Kind] + r.name()
	if r.InLibrary {
		label += " ✅"
	}
	return label
}

// navigation is the previous/next row of a results page.
func (c *conv) navigation(ctx context.Context, u abi.ChatUpdate, a action, p, pages int) ([]abi.ChatButton, error) {
	var row []abi.ChatButton
	for _, step := range []struct {
		to    int
		label string
	}{{p - 1, "◀ Previous"}, {p + 1, "Next ▶"}} {
		if step.to < 0 || step.to >= pages {
			continue
		}
		next := a
		next.Page = step.to
		tok, err := c.token(ctx, u, next, browseTTL, "")
		if err != nil {
			return row, err
		}
		row = append(row, abi.ChatButton{Label: step.label, Data: tok})
	}
	return row, nil
}

// picked handles a chosen result: one already in lootarr shows its status;
// otherwise a profile is asked for when there is a choice, else it is added.
func (c *conv) picked(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	r := a.Pick
	if r == nil {
		return say("This button is broken; send the command again."), nil
	}
	if r.InLibrary {
		return c.libraryStatus(ctx, r), nil
	}
	var profiles struct {
		Profiles []struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"profiles"`
	}
	if err := c.call(ctx, "list_profiles", map[string]any{"kind": r.Kind}, &profiles); err != nil || len(profiles.Profiles) < 2 {
		return c.add(ctx, r, profileChoice{})
	}
	m := message(line(plain("Which quality profile for "), bold(r.name()), plain("?")))
	for _, p := range profiles.Profiles {
		tok, err := c.token(ctx, u, action{Kind: actProfile, Pick: r, Profile: p.Key, ProfileName: p.Name}, browseTTL, "")
		if err != nil {
			return m, err
		}
		m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: buttonText(p.Name), Data: tok}})
	}
	return m, nil
}

// requestStatus is the part of a request's status the bot shows.
type requestStatus struct {
	Title   string `json:"title"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Created bool   `json:"created"`
}

func (c *conv) libraryStatus(ctx context.Context, r *candidate) abi.ChatMessage {
	var st requestStatus
	if err := c.call(ctx, "request_status", map[string]any{"kind": r.Kind, "id": r.LibraryID}, &st); err != nil {
		return say(r.name() + " is already in lootarr.")
	}
	return statusOf(r.name()+" is already in lootarr", st)
}

func statusOf(head string, st requestStatus) abi.ChatMessage {
	m := message(line(bold(head)))
	if st.State != "" {
		m.Lines = append(m.Lines, line(plain(strings.TrimSpace(st.State+": "+st.Reason))))
	}
	return m
}

// profileChoice is a quality profile picked for an add; empty takes the default.
type profileChoice struct{ Key, Name string }

// add requests a result through lootarr's request actions with an optional
// profile; the answer names the profile by its name and says whether the
// search started or waits for the indexers.
func (c *conv) add(ctx context.Context, r *candidate, profile profileChoice) (abi.ChatMessage, error) {
	if r == nil {
		return say("This button is broken; send the command again."), nil
	}
	tool, args, ok := requestArgs(*r)
	if !ok {
		return say("lootarr cannot add " + r.name() + " from here; add it in the web interface."), nil
	}
	if profile.Key != "" {
		args["profileKey"] = profile.Key
	}
	var st requestStatus
	if err := c.call(ctx, tool, args, &st); err != nil {
		return say("Could not add " + r.name() + ": " + toolError(err)), nil
	}
	head := "✅ Added " + r.name()
	if !st.Created {
		head = r.name() + " was already in lootarr"
	}
	m := message(line(bold(head)))
	if profile.Name != "" {
		m.Lines = append(m.Lines, line(plain("Quality profile: "+profile.Name)))
	}
	if c.indexersDown(ctx) {
		m.Lines = append(m.Lines, line(plain("⏳ The indexers cannot be reached right now, so the search is queued and runs when they are back.")))
	} else {
		m.Lines = append(m.Lines, line(plain("🔍 Searching for it now.")))
	}
	return m, nil
}

// requestRule says which request tool and argument add a result of a kind
// (and level) that carries the id; numeric ids must be positive numbers.
type requestRule struct {
	kind, level, id, tool, arg string
	numeric                    bool
}

// requestRules are tried in order: TMDB before TVDB, an album before an artist.
var requestRules = []requestRule{
	{kind: "movie", id: "tmdb", tool: "request_movie", arg: "tmdbId", numeric: true},
	{kind: "tv", id: "tmdb", tool: "request_show", arg: "tmdbId", numeric: true},
	{kind: "tv", id: "tvdb", tool: "request_show", arg: "tvdbId", numeric: true},
	{kind: "music", level: "album", id: "mbid", tool: "request_music", arg: "albumMbid"},
	{kind: "music", id: "mbid", tool: "request_music", arg: "artistMbid"},
}

// requestArgs picks the request tool and ids for a result.
func requestArgs(r candidate) (string, map[string]any, bool) {
	for _, rule := range requestRules {
		if v, ok := rule.value(r); ok {
			return rule.tool, map[string]any{rule.arg: v}, true
		}
	}
	return "", nil, false
}

func (u requestRule) value(r candidate) (any, bool) {
	id := r.IDs[u.id]
	if r.Kind != u.kind || (u.level != "" && r.Level != u.level) || id == "" {
		return nil, false
	}
	if !u.numeric {
		return id, true
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return n, err == nil && n > 0
}

// healthView is the part of get_health the bot reads.
type healthView struct {
	Integrations []integration `json:"integrations"`
	RootFolders  []struct {
		Path       string `json:"path"`
		Accessible bool   `json:"accessible"`
		Problem    string `json:"problem"`
	} `json:"rootFolders"`
	Modes map[string]string `json:"modes"`
}

type integration struct {
	Ref struct {
		Type string `json:"type"`
		Key  string `json:"key"`
	} `json:"ref"`
	Status      string     `json:"status"`
	Message     string     `json:"lastErrorMessage"`
	NextRetryAt *time.Time `json:"nextRetryAt"`
}

// indexersDown reports that indexers exist and none of them works.
func (c *conv) indexersDown(ctx context.Context) bool {
	var h healthView
	if c.call(ctx, "get_health", map[string]any{}, &h) != nil {
		return false
	}
	seen, working := 0, 0
	for _, i := range h.Integrations {
		if i.Ref.Type == "indexer" {
			seen++
			if !badHealth(i.Status) {
				working++
			}
		}
	}
	return seen > 0 && working == 0
}

// badHealth reports a status that means the integration does not work now.
func badHealth(status string) bool {
	return status == "failing" || status == "action_needed" || status == "backed_off"
}
