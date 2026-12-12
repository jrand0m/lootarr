// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Browsing: a result opens in the same message as its own view (a movie, a
// series with its seasons, an artist with its albums), a season or an album
// opens from there, and Back goes one level up. Every view is rendered from
// the state its button carries and get_media_details.

// Page sizes of the browse views.
const (
	partsPerPage    = 6  // seasons or albums on a series or artist
	episodesPerPage = 20 // toggles on the episode picker, two per row
	maxOverview     = 300
)

// rating is one community rating from get_media_details.
type rating struct {
	Source string  `json:"source"`
	Value  float64 `json:"value"`
	Scale  int     `json:"scale"`
	Votes  int     `json:"votes"`
}

type seasonInfo struct {
	Number       int        `json:"number"`
	Name         string     `json:"name"`
	EpisodeCount int        `json:"episodeCount"`
	AirDate      *time.Time `json:"airDate"`
	PosterURL    string     `json:"posterUrl"`
	Rating       float64    `json:"rating"`
}

// episodeRef is one episode of a season, kept by the episode picker.
type episodeRef struct {
	Number int    `json:"n"`
	Title  string `json:"t,omitempty"`
}

type seasonDetails struct {
	seasonInfo
	Overview string     `json:"overview"`
	AirFrom  *time.Time `json:"airFrom"`
	AirTo    *time.Time `json:"airTo"`
	Episodes []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	} `json:"episodes"`
}

// albumRef is one album of an artist, kept by its button.
type albumRef struct {
	MBID  string `json:"mbid"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	Type  string `json:"type,omitempty"`
}

type albumDetails struct {
	albumRef
	Genres     []string `json:"genres"`
	Ratings    []rating `json:"ratings"`
	TrackCount int      `json:"trackCount"`
	CoverURL   string   `json:"coverUrl"`
	Link       string   `json:"link"`
}

// details is the part of get_media_details the bot shows.
type details struct {
	Title      string         `json:"title"`
	Year       int            `json:"year"`
	Overview   string         `json:"overview"`
	RuntimeMin int            `json:"runtimeMin"`
	Genres     []string       `json:"genres"`
	Directors  []string       `json:"directors"`
	Creators   []string       `json:"creators"`
	Status     string         `json:"status"`
	Network    string         `json:"network"`
	PosterURL  string         `json:"posterUrl"`
	Link       string         `json:"link"`
	Ratings    []rating       `json:"ratings"`
	InLibrary  bool           `json:"inLibrary"`
	Seasons    []seasonInfo   `json:"seasons"`
	Albums     []albumRef     `json:"albums"`
	ArtistType string         `json:"artistType"`
	Country    string         `json:"country"`
	BeginYear  int            `json:"beginYear"`
	Season     *seasonDetails `json:"season"`
	Album      *albumDetails  `json:"album"`
}

// ── the view builder ────────────────────────────────────────────────────────

// view builds one browse message: lines, a picture and buttons whose
// tokens remember which picture the message shows.
type view struct {
	c     *conv
	ctx   context.Context
	u     abi.ChatUpdate
	m     abi.ChatMessage
	shown string
	err   error
}

// view starts a message showing picture ("" for none); from is the state
// of the pressed button: when its message already shows the picture, the
// picture is kept instead of sent again.
func (c *conv) view(ctx context.Context, u abi.ChatUpdate, picture string, from action) *view {
	v := &view{c: c, ctx: ctx, u: u, shown: picture}
	if picture != "" {
		v.m.Photo = &abi.ChatPhoto{Source: picture, Keep: from.Shown == picture}
	}
	return v
}

func (v *view) text(spans ...abi.ChatSpan) { v.m.Lines = append(v.m.Lines, spans) }

// button makes a button doing a; the first failure to store one is kept.
func (v *view) button(label string, a action) abi.ChatButton {
	if v.err != nil {
		return abi.ChatButton{}
	}
	a.Shown = v.shown
	tok, err := v.c.token(v.ctx, v.u, a, browseTTL, "")
	v.err = err
	return abi.ChatButton{Label: buttonText(label), Data: tok}
}

// backButton goes one level up from a.
func (v *view) backButton(a action) abi.ChatButton {
	return v.button(marks.Of(v.c.family, marks.NavBack)+" Back", a.back())
}

// page is a button opening a page; none without an address.
func page(label, url string) abi.ChatButton { return abi.ChatButton{Label: label, URL: url} }

// row adds the buttons that do something; an empty row is left out.
func (v *view) row(buttons ...abi.ChatButton) {
	var r []abi.ChatButton
	for _, b := range buttons {
		if b.Data != "" || b.URL != "" {
			r = append(r, b)
		}
	}
	if len(r) > 0 {
		v.m.Buttons = append(v.m.Buttons, r)
	}
}

// pager adds previous/next buttons for page p of pages; set moves a copy
// of a to another page.
func (v *view) pager(a action, p, pages int, set func(*action, int)) {
	f := v.c.family
	previous, next := marks.Of(f, marks.NavPrevious)+" Previous", "Next "+marks.Of(f, marks.NavNext)
	var prevB, nextB abi.ChatButton
	if p > 0 {
		to := a
		set(&to, p-1)
		prevB = v.button(previous, to)
	}
	if p+1 < pages {
		to := a
		set(&to, p+1)
		nextB = v.button(next, to)
	}
	v.row(prevB, nextB)
}

// navigation is the previous/next row for page p of pages of a list whose
// button a carries its page; empty when there is one page.
func (c *conv) navigation(ctx context.Context, u abi.ChatUpdate, a action, p, pages int) ([]abi.ChatButton, error) {
	v := c.view(ctx, u, "", action{})
	v.pager(a, p, pages, func(to *action, n int) { to.Page = n })
	if len(v.m.Buttons) == 0 {
		return nil, v.err
	}
	return v.m.Buttons[0], v.err
}

func (v *view) done() (abi.ChatMessage, error) {
	if len(v.m.Lines) == 0 {
		v.text(plain("…"))
	}
	return v.m, v.err
}

// ── fetching ────────────────────────────────────────────────────────────────

// detailArgs addresses a result for get_media_details.
func detailArgs(r candidate) map[string]any {
	args := map[string]any{"kind": r.Kind}
	for _, k := range []struct{ id, arg string }{{"tmdb", "tmdbId"}, {"tvdb", "tvdbId"}} {
		if n, err := strconv.ParseInt(r.IDs[k.id], 10, 64); err == nil && n > 0 {
			args[k.arg] = n
			return args
		}
	}
	if r.Kind == "music" {
		args["artistMbid"] = cmp.Or(r.IDs["artistMbid"], r.IDs["mbid"])
	} else {
		args["imdbId"] = r.IDs["imdb"]
	}
	return args
}

// details asks for a result's details with extra arguments.
func (c *conv) details(ctx context.Context, r candidate, extra map[string]any) (details, error) {
	args := detailArgs(r)
	for k, v := range extra {
		args[k] = v
	}
	var d details
	return d, c.lookup(ctx, "get_media_details", args, &d)
}

// unavailable answers a view whose details could not be read, with Back.
func (c *conv) unavailable(ctx context.Context, u abi.ChatUpdate, a action, err error) (abi.ChatMessage, error) {
	v := c.view(ctx, u, "", a)
	v.text(plain(marks.Of(v.c.family, marks.NoteWarning) + " Details are unavailable right now: " + toolError(err) + " Try again later."))
	v.row(v.backButton(a))
	return v.done()
}

// ── text helpers ────────────────────────────────────────────────────────────

// long is a longer plain text (an overview).
func long(s string) abi.ChatSpan { return abi.ChatSpan{Text: plaintext.Clean(s, maxOverview, false)} }

func link(text, url string) abi.ChatSpan {
	return abi.ChatSpan{Text: plaintext.Clean(text, maxSpan, false), Style: abi.StyleLink, URL: url}
}

func titled(title string, year int) string {
	if year > 0 {
		return fmt.Sprintf("%s (%d)", title, year)
	}
	return title
}

// ratingText reads "⭐ 7.8/10 TMDB (1,234 votes)" for each rating.
func ratingText(rs []rating, f marks.Family) string {
	var parts []string
	for _, r := range rs {
		s := fmt.Sprintf("%s %s/%d %s", marks.Of(f, marks.FactRating), strconv.FormatFloat(r.Value, 'f', -1, 64), r.Scale, r.Source)
		if r.Votes > 0 {
			s += fmt.Sprintf(" (%s votes)", thousands(r.Votes))
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " · ")
}

// thousands writes n with comma separators.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func duration(min int) string {
	if min < 60 {
		return fmt.Sprintf("%dm", min)
	}
	return fmt.Sprintf("%dh %02dm", min/60, min%60)
}

// facts joins the non-empty parts with " · ".
func joinFacts(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func (v *view) fact(parts ...string) {
	if s := joinFacts(parts...); s != "" {
		v.text(plain(s))
	}
}

func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2 Jan 2006")
}
