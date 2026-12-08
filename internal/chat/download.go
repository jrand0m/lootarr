// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// What a download asks for: a closed set.
const (
	getAll      = "all"      // the movie, every season, every album
	getSeason   = "season"   // one season
	getEpisodes = "episodes" // the chosen episodes of one season
	getAlbum    = "album"    // one album
)

// download is what a Download button asks lootarr to want and search.
type download struct {
	What     string    `json:"w"`
	Season   int       `json:"s,omitempty"`
	Seasons  []int     `json:"ss,omitempty"` // "all" of a series already in the library
	Episodes []int     `json:"e,omitempty"`
	Album    *albumRef `json:"a,omitempty"`
}

// requestStatus is the part of a request's status the bot shows.
type requestStatus struct {
	Title   string `json:"title"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Created bool   `json:"created"`
}

// profileChoice is a quality profile picked for an add; empty takes the default.
type profileChoice struct{ Key, Name string }

// get handles a Download press: a new item asks for its quality profile
// first when its kind has more than one; otherwise it is requested.
func (c *conv) get(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Pick == nil || a.Get == nil {
		return c.broken(), nil
	}
	if a.Pick.InLibrary {
		return c.add(ctx, a.Pick, *a.Get, profileChoice{})
	}
	var profiles struct {
		Profiles []struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"profiles"`
	}
	if err := c.call(ctx, "list_profiles", map[string]any{"kind": a.Pick.Kind}, &profiles); err != nil || len(profiles.Profiles) < 2 {
		return c.add(ctx, a.Pick, *a.Get, profileChoice{})
	}
	v := c.view(ctx, u, "", action{})
	v.m = message(line(plain("Which quality profile for "), bold(a.Pick.name()), plain("?")))
	for _, p := range profiles.Profiles {
		choice := a
		choice.Kind, choice.Profile, choice.ProfileName = actProfile, p.Key, p.Name
		v.row(v.button(p.Name, choice))
	}
	v.row(v.backButton(a))
	return v.done()
}

// add requests a result through lootarr's request actions with what was
// chosen and an optional profile; the answer names what was added and says
// whether the search started or waits for the indexers.
func (c *conv) add(ctx context.Context, r *candidate, d download, profile profileChoice) (abi.ChatMessage, error) {
	if r == nil {
		return c.broken(), nil
	}
	tool, args, ok := requestArgs(*r)
	if !ok {
		return warnSay(c.family, "lootarr cannot add "+r.name()+" from here; add it in the web interface."), nil
	}
	d.apply(args)
	if profile.Key != "" {
		args["profileKey"] = profile.Key
	}
	var st requestStatus
	if err := c.call(ctx, tool, args, &st); err != nil {
		return warnSay(c.family, "Could not add "+r.name()+d.part()+": "+toolError(err)), nil
	}
	head := marks.Of(c.family, marks.OutcomeDone) + " Added " + r.name() + d.part()
	if !st.Created {
		head = r.name() + d.part() + " is already in lootarr"
	}
	m := message(line(bold(head)))
	if profile.Name != "" {
		m.Lines = append(m.Lines, line(plain("Quality profile: "+profile.Name)))
	}
	if c.indexersDown(ctx) {
		m.Lines = append(m.Lines, line(plain(marks.Of(c.family, marks.OutcomeWaiting)+" The indexers cannot be reached right now, so the search is queued and runs when they are back.")))
	} else {
		m.Lines = append(m.Lines, line(plain(marks.Of(c.family, marks.ActionSearch)+" Searching for it now.")))
	}
	return m, nil
}

// apply adds the chosen part to a request's arguments.
func (d download) apply(args map[string]any) {
	switch d.What {
	case getSeason:
		args["seasons"] = []int{d.Season}
	case getEpisodes:
		eps := make([]map[string]int, 0, len(d.Episodes))
		for _, e := range d.Episodes {
			eps = append(eps, map[string]int{"season": d.Season, "episode": e})
		}
		args["episodes"] = eps
	case getAlbum:
		args["albumMbid"] = d.Album.MBID
	default:
		// Everything: the request's default for a new item; a series in
		// the library by its seasons (a mode applies only when adding).
		if len(d.Seasons) > 0 {
			args["seasons"] = d.Seasons
		}
	}
}

// part names the chosen part for the answer.
func (d download) part() string {
	switch d.What {
	case getSeason:
		return fmt.Sprintf(" · season %d", d.Season)
	case getEpisodes:
		return fmt.Sprintf(" · %d episodes of season %d", len(d.Episodes), d.Season)
	case getAlbum:
		return " · " + d.Album.Title
	}
	return ""
}

// requestRule says which request tool and argument add a result of a kind
// (and level) that carries the id; numeric ids must be positive numbers.
type requestRule struct {
	kind, level, id, tool, arg string
	numeric                    bool
}

// requestRules are tried in order: TMDB before TVDB; an album result by its
// artist (the album is the chosen part).
var requestRules = []requestRule{
	{kind: "movie", id: "tmdb", tool: "request_movie", arg: "tmdbId", numeric: true},
	{kind: "tv", id: "tmdb", tool: "request_show", arg: "tmdbId", numeric: true},
	{kind: "tv", id: "tvdb", tool: "request_show", arg: "tvdbId", numeric: true},
	{kind: "music", level: "album", id: "artistMbid", tool: "request_music", arg: "artistMbid"},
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
