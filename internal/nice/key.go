// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package nice keeps indexers from being asked the same thing twice: it
// stores their answers for a while and answers later searches from them, it
// lets a broad answer stand in for narrower ones when the indexer vouched
// that the broad answer is complete, and it gathers searches asked for in
// quick succession into one bundle.
package nice

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Scope names what a request is about, without the parts that narrow it
// (season, episodes) or only phrase it (text, limit): the kind, the form,
// the year, the first title and the external ids.
func Scope(req domain.SearchRequest) string {
	title := ""
	if len(req.Titles) > 0 {
		title = norm(req.Titles[0])
	}
	keys := slices.Sorted(maps.Keys(req.IDs))
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		if req.IDs[k] != "" {
			ids = append(ids, k+"="+req.IDs[k])
		}
	}
	return fmt.Sprintf("%s|%s|%d|%s|%s", req.Kind, req.Mode, req.Year, title, strings.Join(ids, ","))
}

// Key is the exact identity of a request as an indexer sees it.
func Key(req domain.SearchRequest) string {
	return fmt.Sprintf("%s|%s|%d|%s|%d", Scope(req), norm(req.Text), req.Season, episodes(req.Episodes), req.Limit)
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func episodes(eps []int) string {
	parts := make([]string, len(eps))
	for i, e := range eps {
		parts[i] = fmt.Sprint(e)
	}
	return strings.Join(parts, ",")
}

// Wider lists the seasons of the broader answers that can stand in for a TV
// request, nearest first: an episode request may be answered by its
// season's answer, then by the series answer (season 0); a season request by
// the series answer. Other requests have none.
func Wider(req domain.SearchRequest) []int {
	switch {
	case req.Kind != domain.KindTV || req.Season <= 0:
		return nil
	case len(req.Episodes) > 0:
		return []int{req.Season, 0}
	}
	return []int{0}
}

// Narrow keeps the releases of a broader answer that the request itself
// could have found: titles naming the season (a season request; packs that
// list it count) or naming one of the episodes (an episode request), and
// titles that name no season at all (daily shows, unparsed), which the
// decision matches on its own.
func Narrow(rels []domain.Release, season int, eps []int) []domain.Release {
	var out []domain.Release
	for _, r := range rels {
		if names(parse.ParseRelease(r.Title).Episode, season, eps) {
			out = append(out, r)
		}
	}
	return out
}

func names(ep parse.Episode, season int, eps []int) bool {
	switch ep.Kind {
	case parse.EpisodeStandard:
		return slices.Contains(ep.Seasons, season) && (len(eps) == 0 || slices.ContainsFunc(eps, func(e int) bool { return slices.Contains(ep.Episodes, e) }))
	case parse.EpisodeSeason:
		return len(eps) == 0 && slices.Contains(ep.Seasons, season)
	}
	return true
}
