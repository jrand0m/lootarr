// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

func TestWantedEntriesLinkPostersThroughTheCache(t *testing.T) {
	s := &Service{d: Deps{Art: func(r domain.ArtRole, o string) string { return "cache/" + o }}}
	in := []Entry{{Series: tv.SeriesRef{ID: 1, PosterURL: "https://img.example/p.jpg"}}, {Series: tv.SeriesRef{ID: 2}}}
	out := s.withArt(in)
	if out[0].Series.PosterURL != "cache/https://img.example/p.jpg" || out[1].Series.PosterURL != "" || in[0].Series.PosterURL != "https://img.example/p.jpg" {
		t.Fatalf("%+v", out)
	}
}
