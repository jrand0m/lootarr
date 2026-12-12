// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Shelves is the Library over the library's stores: movies, series, and
// every artist's albums.
type Shelves struct {
	Movies interface {
		Each(ctx context.Context, fn func(domain.Movie) error) error
	}
	TV interface {
		EachSeries(ctx context.Context, fn func(domain.Series) error) error
	}
	Music interface {
		EachArtist(ctx context.Context, fn func(domain.Artist) error) error
		Albums(ctx context.Context, artistID int64) ([]domain.Album, error)
	}
}

func (s Shelves) EachMovie(ctx context.Context, fn func(domain.Movie) error) error {
	return s.Movies.Each(ctx, fn)
}

func (s Shelves) EachSeries(ctx context.Context, fn func(domain.Series) error) error {
	return s.TV.EachSeries(ctx, fn)
}

// EachAlbum reads the artists first, then each artist's albums, so no read
// is held open while another runs.
func (s Shelves) EachAlbum(ctx context.Context, fn func(domain.Artist, domain.Album) error) error {
	var artists []domain.Artist
	if err := s.Music.EachArtist(ctx, func(a domain.Artist) error { artists = append(artists, a); return nil }); err != nil {
		return err
	}
	for _, ar := range artists {
		albums, err := s.Music.Albums(ctx, ar.ID)
		if err != nil {
			return err
		}
		for _, al := range albums {
			if err := fn(ar, al); err != nil {
				return err
			}
		}
	}
	return nil
}
