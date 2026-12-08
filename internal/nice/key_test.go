// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func tvReq(season int, eps ...int) domain.SearchRequest {
	return domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "The Show", Titles: []string{"The Show"},
		Year: 1999, IDs: map[string]string{"tvdb": "1", "imdb": "tt2", "tmdb": ""}, Season: season, Episodes: eps}
}

func TestKeysIgnoreWhoAskedAndWhy(t *testing.T) {
	a, b := tvReq(3), tvReq(3)
	b.Origin, b.ItemRefs, b.MaxResolution = domain.OriginInteractive, []domain.ItemRef{{ID: 9}}, 1080
	b.Text, b.Titles = "  the   SHOW ", []string{"THE show"}
	b.IDs = map[string]string{"imdb": "tt2", "tvdb": "1"}
	if Key(a) != Key(b) || Scope(a) != Scope(b) {
		t.Errorf("same query, different keys:\n%s\n%s", Key(a), Key(b))
	}
}

func TestKeysTellQueriesApart(t *testing.T) {
	base := tvReq(3, 4)
	for name, change := range map[string]func(*domain.SearchRequest){
		"season":  func(r *domain.SearchRequest) { r.Season = 4 },
		"episode": func(r *domain.SearchRequest) { r.Episodes = []int{5} },
		"text":    func(r *domain.SearchRequest) { r.Text = "The Show S03E04" },
		"limit":   func(r *domain.SearchRequest) { r.Limit = 300 },
		"id":      func(r *domain.SearchRequest) { r.IDs = map[string]string{"tvdb": "2"} },
		"kind":    func(r *domain.SearchRequest) { r.Kind = domain.KindMovie },
		"mode":    func(r *domain.SearchRequest) { r.Mode = domain.SearchText },
		"year":    func(r *domain.SearchRequest) { r.Year = 2000 },
		"title":   func(r *domain.SearchRequest) { r.Titles = []string{"Other"} },
	} {
		r := tvReq(3, 4)
		change(&r)
		if Key(r) == Key(base) {
			t.Errorf("%s: same key", name)
		}
	}
	if Scope(tvReq(3, 4)) != Scope(tvReq(0)) {
		t.Error("season and episodes are not part of the scope")
	}
	if Scope(domain.SearchRequest{Kind: domain.KindTV}) == "" {
		t.Error("empty scope")
	}
}

func TestWider(t *testing.T) {
	movie := domain.SearchRequest{Kind: domain.KindMovie, Season: 2}
	for name, c := range map[string]struct {
		req  domain.SearchRequest
		want []int
	}{
		"episode": {tvReq(2, 5), []int{2, 0}},
		"season":  {tvReq(2), []int{0}},
		"series":  {tvReq(0), nil},
		"movie":   {movie, nil},
	} {
		if got := Wider(c.req); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func titlesOf(rels []domain.Release) []string {
	out := make([]string, len(rels))
	for i, r := range rels {
		out[i] = r.Title
	}
	return out
}

func TestNarrow(t *testing.T) {
	var rels []domain.Release
	for _, title := range []string{
		"The.Show.S02E05.720p.WEB-GRP",       // episode 5 of season 2
		"The.Show.S02E06.720p.WEB-GRP",       // another episode of season 2
		"The.Show.S02.1080p.BluRay-GRP",      // season 2 pack
		"The.Show.S01-S03.1080p.BluRay-GRP",  // multi-season pack with 2
		"The.Show.S03E05.720p.WEB-GRP",       // other season
		"The.Show.S03.1080p.BluRay-GRP",      // other season pack
		"The.Show.2024.03.15.720p.WEB-GRP",   // daily
		"The.Show.Complete.Collection.1080p", // no season at all
		"The.Show.S02E04E05.720p.WEB-GRP",    // multi-episode naming 5
	} {
		rels = append(rels, domain.Release{ID: title, Title: title})
	}
	season := titlesOf(Narrow(rels, 2, nil))
	want := []string{"The.Show.S02E05.720p.WEB-GRP", "The.Show.S02E06.720p.WEB-GRP", "The.Show.S02.1080p.BluRay-GRP",
		"The.Show.S01-S03.1080p.BluRay-GRP", "The.Show.2024.03.15.720p.WEB-GRP", "The.Show.Complete.Collection.1080p", "The.Show.S02E04E05.720p.WEB-GRP"}
	if !slices.Equal(season, want) {
		t.Errorf("season 2:\n%v\nwant\n%v", season, want)
	}
	episode := titlesOf(Narrow(rels, 2, []int{5}))
	want = []string{"The.Show.S02E05.720p.WEB-GRP", "The.Show.2024.03.15.720p.WEB-GRP", "The.Show.Complete.Collection.1080p", "The.Show.S02E04E05.720p.WEB-GRP"}
	if !slices.Equal(episode, want) {
		t.Errorf("episode 2x5:\n%v\nwant\n%v", episode, want)
	}
	if Narrow(nil, 2, nil) != nil {
		t.Error("nothing in, nothing out")
	}
}
