// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"cmp"
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
)

// shelfReader reads the library items a download can be for.
type shelfReader interface {
	Movie(ctx context.Context, id int64) (domain.Movie, error)
	Series(ctx context.Context, id int64) (domain.Series, error)
	Episode(ctx context.Context, id int64) (domain.Episode, error)
	Episodes(ctx context.Context, seriesID int64) ([]domain.Episode, error)
	Album(ctx context.Context, id int64) (domain.Album, error)
	Artist(ctx context.Context, id int64) (domain.Artist, error)
}

// appShelf reads the library through the media modules.
type appShelf struct{ a *App }

func (s appShelf) Movie(ctx context.Context, id int64) (domain.Movie, error) {
	return s.a.Movies.Get(ctx, id)
}
func (s appShelf) Series(ctx context.Context, id int64) (domain.Series, error) {
	return s.a.TV.Series(ctx, id)
}
func (s appShelf) Episode(ctx context.Context, id int64) (domain.Episode, error) {
	return s.a.TV.Episode(ctx, id)
}
func (s appShelf) Episodes(ctx context.Context, seriesID int64) ([]domain.Episode, error) {
	return s.a.TV.Episodes(ctx, seriesID)
}
func (s appShelf) Album(ctx context.Context, id int64) (domain.Album, error) {
	return s.a.Music.Album(ctx, id)
}
func (s appShelf) Artist(ctx context.Context, id int64) (domain.Artist, error) {
	return s.a.Music.Artist(ctx, id)
}

// labeler names lootarr's downloads by the library items they are for, with
// the provider address of their poster or cover (served through the image
// cache). An item gone from the library gives no labels.
type labeler struct{ lib shelfReader }

func (l labeler) Labels(ctx context.Context, d store.StoredDownload) (display.Labels, string, error) {
	refs := d.LinkedItems()
	if len(refs) == 0 {
		return display.Labels{}, "", nil
	}
	switch refs[0].Kind {
	case domain.KindMovie:
		return l.movie(ctx, refs[0].ID)
	case domain.KindTV:
		return l.tv(ctx, refs)
	case domain.KindMusic:
		return l.music(ctx, refs)
	}
	return display.Labels{}, "", nil
}

func (l labeler) movie(ctx context.Context, id int64) (display.Labels, string, error) {
	m, err := l.lib.Movie(ctx, id)
	if err != nil {
		return display.Labels{}, "", nil
	}
	return display.Labels{Title: m.Title, Year: m.Year}, m.PosterURL, nil
}

func (l labeler) tv(ctx context.Context, refs []domain.ItemRef) (display.Labels, string, error) {
	if refs[0].Variant == domain.VariantSeries {
		s, err := l.lib.Series(ctx, refs[0].ID)
		if err != nil {
			return display.Labels{}, "", nil
		}
		return display.Labels{Title: s.Title, Year: s.Year}, s.PosterURL, nil
	}
	eps := l.episodes(ctx, refs)
	if len(eps) == 0 {
		return display.Labels{}, "", nil
	}
	out := numbering(eps, l.seasonSize(ctx, eps[0]))
	s, err := l.lib.Series(ctx, eps[0].SeriesID)
	if err != nil {
		return out, "", nil
	}
	out.Title = s.Title
	return out, s.PosterURL, nil
}

// episodes are the linked episodes still in the library, in air order.
func (l labeler) episodes(ctx context.Context, refs []domain.ItemRef) []domain.Episode {
	var out []domain.Episode
	for _, r := range refs {
		if e, err := l.lib.Episode(ctx, r.ID); err == nil {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b domain.Episode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	return out
}

// seasonSize is the number of episodes the library knows in e's season.
func (l labeler) seasonSize(ctx context.Context, e domain.Episode) int {
	all, _ := l.lib.Episodes(ctx, e.SeriesID)
	n := 0
	for _, o := range all {
		if o.Season == e.Season {
			n++
		}
	}
	return n
}

// numbering is the seasons of sorted episodes, with their numbers when they
// are some episodes of one season (pure); a whole season of size episodes
// or several seasons are packs.
func numbering(eps []domain.Episode, size int) display.Labels {
	var seasons, numbers []int
	for _, e := range eps {
		if !slices.Contains(seasons, e.Season) {
			seasons = append(seasons, e.Season)
		}
		numbers = append(numbers, e.Number)
	}
	if len(seasons) > 1 || len(eps) == size && size > 1 {
		numbers = nil
	}
	return display.Labels{Seasons: seasons, Episodes: numbers}
}

func (l labeler) music(ctx context.Context, refs []domain.ItemRef) (display.Labels, string, error) {
	if refs[0].Variant == domain.VariantArtist {
		ar, _ := l.lib.Artist(ctx, refs[0].ID)
		return display.Labels{Artist: ar.Name}, "", nil
	}
	var albums []domain.Album
	for _, r := range refs {
		if al, err := l.lib.Album(ctx, r.ID); err == nil {
			albums = append(albums, al)
		}
	}
	if len(albums) == 0 {
		return display.Labels{}, "", nil
	}
	ar, _ := l.lib.Artist(ctx, albums[0].ArtistID)
	out := display.Labels{Artist: ar.Name, Album: albums[0].Title}
	if len(albums) > 1 {
		out.Album, out.Albums = "", len(albums)
	}
	return out, music.CoverURL(albums[0].MBID), nil
}
