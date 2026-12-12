// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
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
	add := func(s domain.Suggestion, ok bool) bool {
		if ok {
			s.Confidence, s.Reasons = domain.ConfidenceLow, []string{"picked by hand"}
			out = append(out, s)
		}
		return len(out) < limit
	}
	switch f.Kind {
	case domain.KindMovie:
		for _, m := range ix.movies {
			if contains(m.Title, q) && !add(movieSuggestion(m, domain.ConfidenceLow), true) {
				break
			}
		}
	case domain.KindTV:
		season, numbers, ok := episodeAddress(f, parse.ParseRelease(stem(f.Path)))
		for _, s := range ix.series {
			if ok && contains(s.series.Title, q) && !add(episodeSuggestion(s, season, numbers, domain.ConfidenceLow, "")) {
				break
			}
		}
	case domain.KindMusic:
		_, _, disc := albumFolders(folders(f))
		for _, a := range ix.albums {
			if (contains(a.Album.Title, q) || contains(a.Artist.Name, q)) && !add(ix.trackSuggestion(a, f, disc)) {
				break
			}
		}
	}
	return out
}

func contains(title, q string) bool { return strings.Contains(strings.ToLower(title), q) }
