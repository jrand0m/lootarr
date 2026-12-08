// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
)

var errGone = errors.New("not found")

// shelf is a library of a few items, by id.
type shelf struct {
	movies   map[int64]domain.Movie
	series   map[int64]domain.Series
	episodes map[int64]domain.Episode
	albums   map[int64]domain.Album
	artists  map[int64]domain.Artist
}

func find[T any](m map[int64]T, id int64) (T, error) {
	v, ok := m[id]
	if !ok {
		return v, errGone
	}
	return v, nil
}

func (s shelf) Movie(_ context.Context, id int64) (domain.Movie, error)   { return find(s.movies, id) }
func (s shelf) Series(_ context.Context, id int64) (domain.Series, error) { return find(s.series, id) }
func (s shelf) Episode(_ context.Context, id int64) (domain.Episode, error) {
	return find(s.episodes, id)
}
func (s shelf) Episodes(_ context.Context, seriesID int64) ([]domain.Episode, error) {
	var out []domain.Episode
	for _, e := range s.episodes {
		if e.SeriesID == seriesID {
			out = append(out, e)
		}
	}
	return out, nil
}
func (s shelf) Album(_ context.Context, id int64) (domain.Album, error)   { return find(s.albums, id) }
func (s shelf) Artist(_ context.Context, id int64) (domain.Artist, error) { return find(s.artists, id) }

func library() shelf {
	eps := map[int64]domain.Episode{}
	for i := 1; i <= 3; i++ {
		eps[int64(i)] = domain.Episode{ID: int64(i), SeriesID: 7, Season: 18, Number: i}
	}
	for i := 1; i <= 4; i++ { // a longer season, so a season's size is its own
		eps[int64(10+i)] = domain.Episode{ID: int64(10 + i), SeriesID: 7, Season: 19, Number: i}
	}
	eps[30] = domain.Episode{ID: 30, SeriesID: 7, Season: 20, Number: 1} // a season of one episode
	return shelf{
		movies:   map[int64]domain.Movie{1: {ID: 1, Title: "Example", Year: 2021, PosterURL: "https://img.example/p.jpg"}},
		series:   map[int64]domain.Series{7: {ID: 7, Title: "Family Guy", Year: 1999, PosterURL: "https://img.example/fg.jpg"}},
		episodes: eps,
		albums: map[int64]domain.Album{4: {ID: 4, ArtistID: 9, MBID: "rg-4", Title: "First Record"},
			5: {ID: 5, ArtistID: 9, MBID: "rg-5", Title: "Second Record"}},
		artists: map[int64]domain.Artist{9: {ID: 9, Name: "The Band"}},
	}
}

func linked(kind domain.MediaKind, variant string, ids ...int64) store.StoredDownload {
	var d store.StoredDownload
	d.Kind = kind
	for _, id := range ids {
		d.Links = append(d.Links, domain.DownloadLink{Item: domain.ItemRef{Kind: kind, ID: id, Variant: variant}})
	}
	return d
}

func TestLabelsNameADownloadByItsLibraryItems(t *testing.T) {
	ctx, l := t.Context(), labeler{lib: library()}
	cases := []struct {
		name string
		d    store.StoredDownload
		want display.Labels
		pic  string
	}{
		{"movie", linked(domain.KindMovie, "", 1), display.Labels{Title: "Example", Year: 2021}, "https://img.example/p.jpg"},
		{"episode", linked(domain.KindTV, "", 2), display.Labels{Title: "Family Guy", Seasons: []int{18}, Episodes: []int{2}}, "https://img.example/fg.jpg"},
		{"episodes", linked(domain.KindTV, "", 3, 1), display.Labels{Title: "Family Guy", Seasons: []int{18}, Episodes: []int{1, 3}}, "https://img.example/fg.jpg"},
		{"season pack", linked(domain.KindTV, "", 1, 2, 3), display.Labels{Title: "Family Guy", Seasons: []int{18}}, "https://img.example/fg.jpg"},
		{"multi-season pack", linked(domain.KindTV, "", 11, 1, 2, 3, 12, 13, 14), display.Labels{Title: "Family Guy", Seasons: []int{18, 19}}, "https://img.example/fg.jpg"},
		{"some of a season", linked(domain.KindTV, "", 14, 12, 11), display.Labels{Title: "Family Guy", Seasons: []int{19}, Episodes: []int{1, 2, 4}}, "https://img.example/fg.jpg"},
		{"season pack of four", linked(domain.KindTV, "", 14, 12, 11, 13), display.Labels{Title: "Family Guy", Seasons: []int{19}}, "https://img.example/fg.jpg"},
		{"the one episode of a season", linked(domain.KindTV, "", 30), display.Labels{Title: "Family Guy", Seasons: []int{20}, Episodes: []int{1}}, "https://img.example/fg.jpg"},
		{"series", linked(domain.KindTV, domain.VariantSeries, 7), display.Labels{Title: "Family Guy", Year: 1999}, "https://img.example/fg.jpg"},
		{"album", linked(domain.KindMusic, "", 4), display.Labels{Artist: "The Band", Album: "First Record"}, music.CoverURL("rg-4")},
		{"albums", linked(domain.KindMusic, "", 4, 5), display.Labels{Artist: "The Band", Albums: 2}, music.CoverURL("rg-4")},
		{"artist", linked(domain.KindMusic, domain.VariantArtist, 9), display.Labels{Artist: "The Band"}, ""},
		{"deleted movie", linked(domain.KindMovie, "", 99), display.Labels{}, ""},
		{"deleted episode", linked(domain.KindTV, "", 99), display.Labels{}, ""},
		{"deleted series", linked(domain.KindTV, domain.VariantSeries, 99), display.Labels{}, ""},
		{"deleted album", linked(domain.KindMusic, "", 99), display.Labels{}, ""},
		{"deleted artist", linked(domain.KindMusic, domain.VariantArtist, 99), display.Labels{}, ""},
		{"no links", linked(domain.KindMovie, ""), display.Labels{}, ""},
		{"a book", linked(domain.KindBook, "", 1), display.Labels{}, ""},
	}
	for _, c := range cases {
		got, pic, err := l.Labels(ctx, c.d)
		if err != nil || !reflect.DeepEqual(got, c.want) || pic != c.pic {
			t.Errorf("%s: %+v %q %v, want %+v %q", c.name, got, pic, err, c.want, c.pic)
		}
	}
}

func TestLabelsKeepTheAlbumsWhoseArtistIsGone(t *testing.T) {
	ctx, lib := t.Context(), library()
	delete(lib.artists, 9)
	got, pic, err := labeler{lib: lib}.Labels(ctx, linked(domain.KindMusic, "", 4))
	if err != nil || got.Album != "First Record" || got.Artist != "" || pic != music.CoverURL("rg-4") {
		t.Fatalf("%+v %q %v", got, pic, err)
	}
	lib = library()
	delete(lib.series, 7)
	got, pic, _ = labeler{lib: lib}.Labels(ctx, linked(domain.KindTV, "", 2))
	if got.Title != "" || pic != "" || !reflect.DeepEqual(got.Seasons, []int{18}) {
		t.Fatalf("episodes of a series gone: %+v %q", got, pic)
	}
}
