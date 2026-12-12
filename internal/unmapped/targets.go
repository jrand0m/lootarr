// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"iter"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Targets lists library items whose title holds q as adoptable targets for
// the file, at most limit: a movie as it is, a series as the episodes the
// file's name holds, an album as the track of the file's number. A target
// the file cannot be linked to (no episode or track number) is left out.
func (ix *Index) Targets(f File, q string, limit int) []domain.Suggestion {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []domain.Suggestion
	for s := range ix.targetsOf(f, q) {
		if len(out) == limit {
			break
		}
		s.Confidence, s.Reasons = domain.ConfidenceLow, []string{"picked by hand"}
		out = append(out, s)
	}
	return out
}

// targetsOf yields the file's kind's library items whose title holds q,
// each resolved to the items the file would link.
func (ix *Index) targetsOf(f File, q string) iter.Seq[domain.Suggestion] {
	switch f.Kind {
	case domain.KindMovie:
		return ix.movieTargets(q)
	case domain.KindTV:
		return ix.episodeTargets(f, q)
	case domain.KindMusic:
		return ix.trackTargets(f, q)
	}
	return func(func(domain.Suggestion) bool) {}
}

func (ix *Index) movieTargets(q string) iter.Seq[domain.Suggestion] {
	return func(yield func(domain.Suggestion) bool) {
		for _, m := range ix.movies {
			if contains(m.Title, q) && !yield(movieSuggestion(m, domain.ConfidenceLow)) {
				return
			}
		}
	}
}

func (ix *Index) episodeTargets(f File, q string) iter.Seq[domain.Suggestion] {
	return func(yield func(domain.Suggestion) bool) {
		season, numbers, ok := episodeAddress(f, parse.ParseRelease(stem(f.Path)))
		for _, s := range ix.series {
			if !ok || !contains(s.series.Title, q) {
				continue
			}
			if sg, linked := episodeSuggestion(s, season, numbers, domain.ConfidenceLow, ""); linked && !yield(sg) {
				return
			}
		}
	}
}

func (ix *Index) trackTargets(f File, q string) iter.Seq[domain.Suggestion] {
	return func(yield func(domain.Suggestion) bool) {
		_, _, disc := albumFolders(folders(f))
		for _, a := range ix.albums {
			if !contains(a.Album.Title, q) && !contains(a.Artist.Name, q) {
				continue
			}
			if sg, linked := ix.trackSuggestion(a, f, disc); linked && !yield(sg) {
				return
			}
		}
	}
}

func contains(title, q string) bool { return strings.Contains(strings.ToLower(title), q) }
