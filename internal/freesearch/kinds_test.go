// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestSupportsReadsTheCategoryRanges(t *testing.T) {
	video := plugin.Caps{Categories: map[int]string{2000: "Movies", 2040: "Movies/HD", 5000: "TV"}}
	music := plugin.Caps{Categories: map[int]string{3000: "Audio", 3040: "Audio/Lossless"}}
	for _, c := range []struct {
		caps plugin.Caps
		kind domain.MediaKind
		want bool
	}{
		{video, domain.KindMovie, true}, {video, domain.KindTV, true}, {video, domain.KindMusic, false}, {video, domain.KindBook, false},
		{music, domain.KindMusic, true}, {music, domain.KindMovie, false},
		{plugin.Caps{Categories: map[int]string{7020: "Books/EBook"}}, domain.KindBook, true},
		{plugin.Caps{Categories: map[int]string{2999: "Movies/Other"}}, domain.KindMovie, true},
		{plugin.Caps{Categories: map[int]string{1999: "Console"}}, domain.KindMovie, false},
		{plugin.Caps{}, domain.KindMusic, true}, // no categories: not known, so asked
		{music, "", true},                       // any kind
	} {
		if got := Supports(c.caps, c.kind); got != c.want {
			t.Errorf("%v %s: %v", c.caps.Categories, c.kind, got)
		}
	}
}

func TestFilterCategories(t *testing.T) {
	rels := []domain.Release{
		{ID: "hd", Categories: []int{2040}},
		{ID: "uhd", Categories: []int{2045, 100001}},
		{ID: "tv", Categories: []int{5040}},
		{ID: "none"},
		{ID: "parent", Categories: []int{2000}},
	}
	ids := func(rs []domain.Release) string {
		var s string
		for _, r := range rs {
			s += r.ID + " "
		}
		return s
	}
	if got := ids(FilterCategories(rels, nil)); got != "hd uhd tv none parent " {
		t.Errorf("no filter keeps all: %s", got)
	}
	if got := ids(FilterCategories(rels, []int{2000})); got != "hd uhd none parent " {
		t.Errorf("a parent keeps its children: %s", got)
	}
	if got := ids(FilterCategories(rels, []int{2045, 5040})); got != "uhd tv none " {
		t.Errorf("children match exactly: %s", got)
	}
}
