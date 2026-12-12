// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"fmt"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// shelf is a library over slices.
type shelf struct {
	movies []domain.Movie
	series []domain.Series
	albums [][2]any // artist, album
	err    error
}

func (s shelf) EachMovie(_ context.Context, fn func(domain.Movie) error) error {
	for _, m := range s.movies {
		if err := fn(m); err != nil {
			return err
		}
	}
	return s.err
}

func (s shelf) EachSeries(_ context.Context, fn func(domain.Series) error) error {
	for _, x := range s.series {
		if err := fn(x); err != nil {
			return err
		}
	}
	return nil
}

func (s shelf) EachAlbum(_ context.Context, fn func(domain.Artist, domain.Album) error) error {
	for _, p := range s.albums {
		if err := fn(p[0].(domain.Artist), p[1].(domain.Album)); err != nil {
			return err
		}
	}
	return nil
}

func library() shelf {
	return shelf{
		movies: []domain.Movie{{ID: 1, Title: "Harbour Lights", Year: 2019}, {ID: 2, Title: "Dockside", Year: 2026}, {ID: 3, Title: "Dockside", Year: 1990},
			{ID: 4, Title: "The Dockside Affair", Year: 2001}},
		series: []domain.Series{{ID: 7, Title: "Dockside", Year: 2026}, {ID: 8, Title: "Night Shift", Year: 2010}},
		albums: [][2]any{
			{domain.Artist{ID: 1, Name: "Example Artist"}, domain.Album{ID: 11, ArtistID: 1, Title: "First Album"}},
			{domain.Artist{ID: 1, Name: "Example Artist"}, domain.Album{ID: 12, ArtistID: 1, Title: "Dockside Sessions"}},
		},
	}
}

var videoAndMusic = []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic}

func ids(ss []Suggestion) string {
	var out string
	for _, s := range ss {
		m := ""
		if s.Matched {
			m = "*"
		}
		out += fmt.Sprintf("%s%d%s ", s.Kind, s.ID, m)
	}
	return out
}

func TestSuggestNamesTheItemsTheTitleNames(t *testing.T) {
	lib := library()
	got, err := Suggest(ctx, lib, videoAndMusic, "Dockside.2026.1080p.WEB-DL.x264-GRP")
	if err != nil || ids(got) != "movie2* tv7* " {
		t.Fatalf("title and year within one: %s %v", ids(got), err)
	}
	if got, _ := Suggest(ctx, lib, videoAndMusic, "Dockside.2027.1080p.WEB-DL.x264-GRP"); ids(got) != "movie2* tv7* " {
		t.Fatalf("a year one off still matches: %s", ids(got))
	}
	if got, _ := Suggest(ctx, lib, videoAndMusic, "Example Artist - First Album (2020) [FLAC]"); ids(got) != "music11* " ||
		got[0].Title != "First Album" || got[0].Subtitle != "Example Artist" {
		t.Fatalf("albums by artist and album: %+v", got)
	}
	if got, _ := Suggest(ctx, lib, []domain.MediaKind{domain.KindTV}, "Dockside.2026.1080p.WEB-DL.x264-GRP"); ids(got) != "tv7* " {
		t.Fatalf("only the given kinds: %s", ids(got))
	}
	if got, _ := Suggest(ctx, lib, videoAndMusic, "Something.Else.2026.1080p-GRP"); len(got) != 0 {
		t.Fatalf("nothing named: %s", ids(got))
	}
	lib.err = fmt.Errorf("database gone")
	if _, err := Suggest(ctx, lib, videoAndMusic, "x"); err == nil {
		t.Fatal("a library error is returned")
	}
}

func TestFindMatchesTypedTextPrefixFirst(t *testing.T) {
	lib := library()
	got, err := Find(ctx, lib, videoAndMusic, "Dockside 2026.1080p", "dock")
	if err != nil || ids(got) != "movie2* tv7* movie3 music12 movie4 " {
		t.Fatalf("named first, then prefixes, then the rest: %s %v", ids(got), err)
	}
	if got, _ := Find(ctx, lib, videoAndMusic, "", "SHIFT"); ids(got) != "tv8 " || got[0].Subtitle != "TV" || got[0].Year != 2010 {
		t.Fatalf("case and spacing folded: %+v", got)
	}
	if got, _ := Find(ctx, lib, videoAndMusic, "", "example artist"); ids(got) != "music11 music12 " {
		t.Fatalf("an artist name finds their albums: %s", ids(got))
	}
	many := shelf{}
	for i := range 30 {
		many.movies = append(many.movies, domain.Movie{ID: int64(i), Title: fmt.Sprintf("Film %d", i)})
	}
	if got, _ := Find(ctx, many, videoAndMusic, "", "film"); len(got) != MaxSuggestions {
		t.Fatalf("at most %d: %d", MaxSuggestions, len(got))
	}
	if got, _ := Find(ctx, lib, videoAndMusic, "", "  "); len(got) != 0 {
		t.Fatal("blank text finds nothing")
	}
}
