// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

type musicRepo struct {
	artists   []domain.Artist
	albums    map[int64][]domain.Album
	err, aErr error
}

func (m musicRepo) EachArtist(_ context.Context, fn func(domain.Artist) error) error {
	for _, a := range m.artists {
		if err := fn(a); err != nil {
			return err
		}
	}
	return m.err
}

func (m musicRepo) Albums(_ context.Context, id int64) ([]domain.Album, error) {
	return m.albums[id], m.aErr
}

type movieRepo []domain.Movie

func (r movieRepo) Each(_ context.Context, fn func(domain.Movie) error) error {
	for _, m := range r {
		if err := fn(m); err != nil {
			return err
		}
	}
	return nil
}

type seriesRepo []domain.Series

func (r seriesRepo) EachSeries(_ context.Context, fn func(domain.Series) error) error {
	for _, s := range r {
		if err := fn(s); err != nil {
			return err
		}
	}
	return nil
}

func TestShelvesWalkTheStores(t *testing.T) {
	repo := musicRepo{artists: []domain.Artist{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}},
		albums: map[int64][]domain.Album{1: {{ID: 10}, {ID: 11}}, 2: {{ID: 20}}}}
	lib := Shelves{Movies: movieRepo{{ID: 5, Title: "Dockside", Year: 2026}}, TV: seriesRepo{{ID: 6, Title: "Dockside", Year: 2026}}, Music: repo}
	got, err := Suggest(ctx, lib, videoAndMusic, "Dockside.2026.1080p.WEB-DL-GRP")
	if err != nil || ids(got) != "movie5* tv6* " {
		t.Fatalf("%s %v", ids(got), err)
	}
	var seen []int64
	walkAll := func(l Shelves) error {
		return l.EachAlbum(ctx, func(ar domain.Artist, al domain.Album) error {
			seen = append(seen, ar.ID*100+al.ID)
			if al.ID == 99 {
				return errors.New("stop")
			}
			return nil
		})
	}
	if err := walkAll(lib); err != nil || len(seen) != 3 || seen[0] != 110 || seen[2] != 220 {
		t.Fatalf("every artist's albums: %v %v", seen, err)
	}
	broken := errors.New("broken")
	for _, r := range []musicRepo{{err: broken}, {artists: repo.artists, aErr: broken}} {
		if err := walkAll(Shelves{Music: r}); !errors.Is(err, broken) {
			t.Fatalf("a store error ends the walk: %v", err)
		}
	}
	seen = nil
	stop := Shelves{Music: musicRepo{artists: repo.artists, albums: map[int64][]domain.Album{1: {{ID: 99}, {ID: 12}}, 2: {{ID: 21}}}}}
	if err := walkAll(stop); err == nil || len(seen) != 1 {
		t.Fatalf("the callback's error ends the walk: %v %v", seen, err)
	}
}
