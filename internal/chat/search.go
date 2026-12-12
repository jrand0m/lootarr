// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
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
	PosterURL string            `json:"posterUrl,omitempty"`
	Link      string            `json:"link,omitempty"` // a public page that shows what it is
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
	if err := c.lookup(ctx, "find_media", args, &found); err != nil {
		return answer(u.ChatID, warnSay(c.family, "Searching is unavailable right now: "+toolError(err)+" Try again later.")), nil
	}
	if len(found.Candidates) == 0 {
		return answer(u.ChatID, noResults(kind, q, found.Notes, c.family)), nil
	}
	m, err := c.resultsView(ctx, u, action{Kind: actPage, Query: q, MediaKind: kind, Results: found.Candidates, Notes: found.Notes})
	return answer(u.ChatID, m), err
}

// noResults explains an empty search: nothing matched, or the providers
// could not be asked.
func noResults(kind, q string, notes []string, f marks.Family) abi.ChatMessage {
	if len(notes) == 0 {
		return say(fmt.Sprintf("No %s found for “%s”.", kindNames[kind], q))
	}
	m := say("Searching is unavailable right now; try again later.")
	for _, n := range notes {
		m.Lines = append(m.Lines, line(plain(marks.Of(f, marks.NoteWarning)+" "+n)))
	}
	return m
}

// resultsView renders one page of results as a numbered list, each name
// with a link to a page that shows what it is, a button per result that
// opens it, and previous/next buttons that edit the message in place.
func (c *conv) resultsView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	pages := pageCount(len(a.Results), pageSize)
	p := min(max(a.Page, 0), pages-1)
	head := fmt.Sprintf("%s %s · %d found", marks.Of(c.family, marks.ActionSearch), a.Query, len(a.Results))
	if pages > 1 {
		head += fmt.Sprintf(" · page %d of %d", p+1, pages)
	}
	v := c.view(ctx, u, "", action{})
	v.m = message(line(bold(head)))
	for _, n := range a.Notes {
		v.text(plain(marks.Of(c.family, marks.NoteWarning) + " " + n))
	}
	at := a
	at.Page = p
	for i, r := range a.Results[p*pageSize : min((p+1)*pageSize, len(a.Results))] {
		v.text(resultLine(p*pageSize+i+1, r, c.family)...)
		open := at
		open.Kind, open.Pick = actItem, &r
		v.row(v.button(resultLabel(r, c.family), open))
	}
	v.pager(at, p, pages, func(a *action, to int) { a.Page = to })
	return v.done()
}

// pageCount is how many pages of size n hold total items (at least one).
func pageCount(total, n int) int { return max((total+n-1)/n, 1) }

// resultLine is a list entry: number, kind, name and the page to check it.
func resultLine(n int, r candidate, f marks.Family) []abi.ChatSpan {
	spans := []abi.ChatSpan{plain(fmt.Sprintf("%d. %s", n, kindPrefix(r.Kind, f))), bold(r.name())}
	if site := siteOf(r.Link); site != "" {
		spans = append(spans, plain(" · "), link(site, r.Link))
	}
	return spans
}

// sites name the pages results link to.
var sites = map[string]string{"www.imdb.com": "IMDb", "www.themoviedb.org": "TMDB", "musicbrainz.org": "MusicBrainz"}

// siteOf names the site of a link; "" for none or an unknown site.
func siteOf(link string) string {
	rest, ok := strings.CutPrefix(link, "https://")
	if !ok {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	return sites[host]
}

func resultLabel(r candidate, f marks.Family) string {
	label := r.name()
	if r.InLibrary {
		label += " " + marks.Of(f, marks.FactLibrary)
	}
	return label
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
