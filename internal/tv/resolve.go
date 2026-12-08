// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"regexp"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/parse"
)

// placeholderTitle matches titles that name no episode: providers fill
// "Episode 11" or "TBA" before the real title is known.
var placeholderTitle = regexp.MustCompile(`^(?:episode|chapter|part|ep)?\d+$|^tb[ad]$`)

// titleKey is a comparable form of an episode title; "" when the title
// cannot tell episodes apart.
func titleKey(title string) string {
	k := movies.Normalize(title)
	if len(k) < 3 || placeholderTitle.MatchString(k) {
		return ""
	}
	return k
}

// Resolve lists the library episodes a release addresses. The numbers
// decide, except for a single episode whose release names a title that the
// numbered episode does not carry: release groups and the metadata provider
// sometimes count seasons or episodes differently. Then the one other
// episode with that title is meant, and when several others carry it the
// release addresses none (it is never matched by a guess). A release
// without a title, or with one no episode carries, keeps its numbers.
func Resolve(p parse.ParsedRelease, eps []domain.Episode) []domain.Episode {
	covered := Covered(p.Episode, eps)
	key := titleKey(p.EpisodeTitle)
	if key == "" || len(p.Episode.Episodes) != 1 || titled(covered, key) {
		return covered
	}
	var named []domain.Episode
	for _, e := range eps {
		if titleKey(e.Title) == key {
			named = append(named, e)
		}
	}
	switch len(named) {
	case 0:
		return covered
	case 1:
		return named
	}
	return nil
}

func titled(eps []domain.Episode, key string) bool {
	for _, e := range eps {
		if titleKey(e.Title) == key {
			return true
		}
	}
	return false
}
