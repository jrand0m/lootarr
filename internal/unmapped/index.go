// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/tv"
)

// SeriesItem is a series with its episodes.
type SeriesItem struct {
	Series   domain.Series
	Episodes []domain.Episode
}

// AlbumItem is an album with its artist, its folder and its tracks.
type AlbumItem struct {
	Artist domain.Artist
	Album  domain.Album
	Path   string // the album's folder
	Tracks []domain.Track
}

// Catalog is the library the suggestions are made from.
type Catalog struct {
	Movies []domain.Movie
	Series []SeriesItem
	Albums []AlbumItem
}

// epKey addresses an episode by season and number.
type epKey struct{ season, number int }

type seriesEntry struct {
	series domain.Series
	eps    map[epKey]domain.Episode
}

// folderItem is the library item whose own folder a path is.
type folderItem struct {
	kind  domain.MediaKind
	index int
}

// Index finds library items by normalised title and by folder; it is built
// once per scan and read only.
type Index struct {
	movies     []domain.Movie
	movieKeys  map[string][]int
	series     []seriesEntry
	seriesKeys map[string][]int
	albums     []AlbumItem
	albumKeys  map[string][]int
	folders    map[string]folderItem
}

// NewIndex indexes a catalog.
func NewIndex(c Catalog) *Index {
	ix := &Index{movies: c.Movies, albums: c.Albums, movieKeys: map[string][]int{}, seriesKeys: map[string][]int{},
		albumKeys: map[string][]int{}, folders: map[string]folderItem{}}
	for i, m := range c.Movies {
		for _, k := range movies.IndexKeys(m) {
			ix.movieKeys[k] = append(ix.movieKeys[k], i)
		}
		ix.folder(m.Path, domain.KindMovie, i)
	}
	for i, s := range c.Series {
		e := seriesEntry{series: s.Series, eps: map[epKey]domain.Episode{}}
		for _, ep := range s.Episodes {
			e.eps[epKey{ep.Season, ep.Number}] = ep
		}
		ix.series = append(ix.series, e)
		for _, k := range tv.IndexKeys(s.Series) {
			ix.seriesKeys[k] = append(ix.seriesKeys[k], i)
		}
		ix.folder(s.Series.Path, domain.KindTV, i)
	}
	for i, a := range c.Albums {
		k := movies.Normalize(a.Album.Title)
		ix.albumKeys[k] = append(ix.albumKeys[k], i)
		ix.folder(a.Path, domain.KindMusic, i)
	}
	return ix
}

func (ix *Index) folder(path string, k domain.MediaKind, i int) {
	if path != "" {
		ix.folders[filepath.Clean(path)] = folderItem{kind: k, index: i}
	}
}

// owner is the item of the kind whose folder holds path (the nearest one).
func (ix *Index) owner(path string, k domain.MediaKind) (int, bool) {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if f, ok := ix.folders[dir]; ok && f.kind == k {
			return f.index, true
		}
	}
	return 0, false
}
