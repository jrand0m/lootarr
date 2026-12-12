// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// kindBase is the first standard category of each media kind's range.
var kindBase = map[domain.MediaKind]int{domain.KindMovie: 2000, domain.KindMusic: 3000, domain.KindTV: 5000, domain.KindBook: 7000}

// Supports reports whether an indexer serves a media kind: one of its
// categories lies in the kind's standard range. An indexer that lists no
// categories, and a search for any kind, are not ruled out.
func Supports(caps plugin.Caps, kind domain.MediaKind) bool {
	base, ok := kindBase[kind]
	if !ok || len(caps.Categories) == 0 {
		return true
	}
	for c := range caps.Categories {
		if c >= base && c < base+1000 {
			return true
		}
	}
	return false
}

// FilterCategories keeps the releases in one of the wanted categories: a
// parent category (2000) takes its children (2040), a child only itself.
// Releases that report no category are kept; no wanted category keeps all.
func FilterCategories(rels []domain.Release, wanted []int) []domain.Release {
	if len(wanted) == 0 {
		return rels
	}
	var out []domain.Release
	for _, r := range rels {
		if len(r.Categories) == 0 || slices.ContainsFunc(r.Categories, func(c int) bool { return inAny(c, wanted) }) {
			out = append(out, r)
		}
	}
	return out
}

func inAny(c int, wanted []int) bool {
	for _, w := range wanted {
		if c == w || (w%1000 == 0 && c/1000 == w/1000) {
			return true
		}
	}
	return false
}
