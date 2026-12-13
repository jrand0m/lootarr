// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

// coverage tells the torrent keeper whether the library already holds what
// a torrent carries, by each item's quality profile alone: a release the
// profile would not take as an upgrade of the item's library file (a quality
// it does not allow, larger than it allows, cutoffs met, upgrades off, not
// better) is covered. A torrent lootarr did not grab is matched by its name
// to exactly one movie, one series' episodes or one album.
type coverage struct {
	st *store.Store

	mu  sync.Mutex
	idx shelfIndex
}

// shelfIndex is the library by name, read once per sync.
type shelfIndex struct {
	movies  map[string][]domain.Movie
	series  map[string][]domain.Series
	artists []artistAlbums
}

type artistAlbums struct {
	artist domain.Artist
	albums []domain.Album
}

// errNoFile marks an item without a library file.
var errNoFile = errors.New("no library file")

func newCoverage(st *store.Store) *coverage { return &coverage{st: st} }

// Refresh reads the library's names.
func (c *coverage) Refresh(ctx context.Context) error {
	x := shelfIndex{movies: map[string][]domain.Movie{}, series: map[string][]domain.Series{}}
	err := errors.Join(c.st.Movies().Each(ctx, func(m domain.Movie) error {
		for _, k := range movies.IndexKeys(m) {
			x.movies[k] = append(x.movies[k], m)
		}
		return nil
	}), c.st.TV().EachSeries(ctx, func(s domain.Series) error {
		for _, k := range tv.IndexKeys(s) {
			x.series[k] = append(x.series[k], s)
		}
		return nil
	}), c.st.Music().EachArtist(ctx, func(a domain.Artist) error {
		albums, err := c.st.Music().Albums(ctx, a.ID)
		x.artists = append(x.artists, artistAlbums{artist: a, albums: albums})
		return err
	}))
	c.mu.Lock()
	c.idx = x
	c.mu.Unlock()
	return err
}

// Cover answers for one torrent.
func (c *coverage) Cover(ctx context.Context, kind domain.MediaKind, title string, files []lifecycle.File,
	items []domain.ItemRef) lifecycle.Coverage {
	if len(items) == 0 {
		var miss lifecycle.Coverage
		if items, miss = c.match(ctx, kind, title); len(items) == 0 {
			return miss
		}
	}
	out := lifecycle.Coverage{State: lifecycle.CoverCovered}
	for _, ref := range items {
		name, ok, why := c.coverItem(ctx, ref, title, files)
		out.Items = append(out.Items, name)
		if !ok {
			return lifecycle.Coverage{State: lifecycle.CoverNotCovered, Items: out.Items, Why: why}
		}
		out.Why = why
	}
	return out
}

// unmatched is the coverage of a name that names no item, with the reason.
func unmatched(why string) lifecycle.Coverage {
	return lifecycle.Coverage{State: lifecycle.CoverUnmatched, Why: why}
}

// match names the items a release name names; none with the coverage that
// says why when it names no item or several.
func (c *coverage) match(ctx context.Context, kind domain.MediaKind, title string) ([]domain.ItemRef, lifecycle.Coverage) {
	c.mu.Lock()
	x := c.idx
	c.mu.Unlock()
	switch kind {
	case domain.KindMovie:
		return x.matchMovie(title)
	case domain.KindTV:
		return c.matchEpisodes(ctx, x, title)
	case domain.KindMusic:
		return x.matchAlbum(title)
	}
	return nil, unmatched("no library for " + string(kind))
}

// one answers the single match, or why there is none.
func one[T any](found []T, ref func(T) domain.ItemRef) ([]domain.ItemRef, lifecycle.Coverage) {
	switch len(found) {
	case 0:
		return nil, unmatched("the name matches no library item")
	case 1:
		return []domain.ItemRef{ref(found[0])}, lifecycle.Coverage{}
	}
	return nil, lifecycle.Coverage{State: lifecycle.CoverAmbiguous, Why: fmt.Sprintf("the name matches %d library items", len(found))}
}

// candidatesBy are the distinct values filed under any of the release's
// titles that match it.
func candidatesBy[T any](byKey map[string][]T, p parse.ParsedRelease, id func(T) int64, ok func(T) bool) []T {
	seen := map[int64]bool{}
	var out []T
	for _, t := range p.Titles {
		for _, v := range byKey[movies.Normalize(t)] {
			if !seen[id(v)] && ok(v) {
				seen[id(v)] = true
				out = append(out, v)
			}
		}
	}
	return out
}

func (x shelfIndex) matchMovie(title string) ([]domain.ItemRef, lifecycle.Coverage) {
	p := parse.ParseRelease(title)
	found := candidatesBy(x.movies, p, func(m domain.Movie) int64 { return m.ID }, func(m domain.Movie) bool { return movies.Matches(m, p) })
	return one(found, domain.Movie.Ref)
}

func (c *coverage) matchEpisodes(ctx context.Context, x shelfIndex, title string) ([]domain.ItemRef, lifecycle.Coverage) {
	p := parse.ParseRelease(title)
	found := candidatesBy(x.series, p, func(s domain.Series) int64 { return s.ID }, func(s domain.Series) bool { return tv.Matches(s, p) })
	refs, miss := one(found, func(s domain.Series) domain.ItemRef { return domain.ItemRef{Kind: domain.KindTV, ID: s.ID} })
	if len(refs) == 0 {
		return nil, miss
	}
	eps, err := c.st.TV().Episodes(ctx, refs[0].ID)
	if err != nil {
		return nil, lifecycle.Coverage{State: lifecycle.CoverNotCovered, Why: "could not read the series' episodes: " + err.Error()}
	}
	covered := tv.Covered(p.Episode, eps)
	if len(covered) == 0 {
		return nil, unmatched("the name names no episode of " + found[0].Title + " in the library")
	}
	out := make([]domain.ItemRef, len(covered))
	for i, e := range covered {
		out[i] = e.Ref()
	}
	return out, lifecycle.Coverage{}
}

func (x shelfIndex) matchAlbum(title string) ([]domain.ItemRef, lifecycle.Coverage) {
	m := parse.ParseMusic(title)
	var found []domain.Album
	for _, aa := range x.artists {
		for _, al := range aa.albums {
			if music.Matches(aa.artist, al, m) {
				found = append(found, al)
			}
		}
	}
	return one(found, domain.Album.Ref)
}

// holding is what the library holds of one item.
type holding struct {
	name    string
	files   []domain.LibraryFile
	profile decide.QualityProfile
	runtime int // minutes; 0 = unknown
}

// coverItem answers for one item: its name, whether it is covered and why.
func (c *coverage) coverItem(ctx context.Context, ref domain.ItemRef, title string, files []lifecycle.File) (string, bool, string) {
	h, err := c.holdingOf(ctx, ref)
	if err != nil {
		name := cmpName(h.name, ref)
		return name, false, name + ": " + err.Error()
	}
	cand, size := candidateOf(ref.Kind, title, files, h.profile)
	oversized := ref.Kind != domain.KindMusic && h.profile.Oversized(nil, cand.Quality, ref.Kind, h.runtime, size)
	var why string
	for _, f := range h.files {
		ok, w := decide.Covers(h.profile, importer.CurrentOf(f), cand, oversized)
		if !ok {
			return h.name, false, w
		}
		why = w
	}
	return h.name, true, why
}

func cmpName(name string, ref domain.ItemRef) string {
	if name == "" {
		return ref.String()
	}
	return name
}

// candidateOf is the release as the upgrade check reads it, and the size of
// its largest file.
func candidateOf(kind domain.MediaKind, title string, files []lifecycle.File, p decide.QualityProfile) (decide.Candidate, int64) {
	var big lifecycle.File
	for _, f := range files {
		if (kind != domain.KindMusic || music.IsAudio(f.Path)) && f.Size >= big.Size {
			big = f
		}
	}
	if kind == domain.KindMusic {
		return importer.AudioCandidate(title, big.Path, p), big.Size
	}
	return importer.VideoCandidate(title, p), big.Size
}

// holdingOf reads an item's library files and profile; errNoFile when it
// has none.
func (c *coverage) holdingOf(ctx context.Context, ref domain.ItemRef) (holding, error) {
	switch ref.Kind {
	case domain.KindMovie:
		return c.movieHolding(ctx, ref.ID)
	case domain.KindTV:
		return c.episodeHolding(ctx, ref.ID)
	case domain.KindMusic:
		return c.albumHolding(ctx, ref.ID)
	}
	return holding{}, fmt.Errorf("no library for %s", ref.Kind)
}

func (c *coverage) movieHolding(ctx context.Context, id int64) (holding, error) {
	m, ok, err := c.st.Movies().Get(ctx, id)
	if err != nil || !ok {
		return holding{}, cmpErr(err, "the movie is gone")
	}
	h := holding{name: fmt.Sprintf("%s (%d)", m.Title, m.Year), profile: movies.ProfileOrDefault(m.ProfileKey), runtime: m.RuntimeMin}
	return c.withFiles(ctx, h, m.FileID)
}

func (c *coverage) episodeHolding(ctx context.Context, id int64) (holding, error) {
	e, ok, err := c.st.TV().Episode(ctx, id)
	if err != nil || !ok {
		return holding{}, cmpErr(err, "the episode is gone")
	}
	s, ok, err := c.st.TV().Series(ctx, e.SeriesID)
	if !ok { // a failed read finds none
		return holding{}, cmpErr(err, "the series is gone")
	}
	h := holding{name: fmt.Sprintf("%s S%02dE%02d", s.Title, e.Season, e.Number), profile: tv.ProfileOrDefault(s.ProfileKey)}
	return c.withFiles(ctx, h, e.FileID)
}

func (c *coverage) albumHolding(ctx context.Context, id int64) (holding, error) {
	al, ok, err := c.st.Music().Album(ctx, id)
	if err != nil || !ok {
		return holding{}, cmpErr(err, "the album is gone")
	}
	ar, ok, err := c.st.Music().Artist(ctx, al.ArtistID)
	if !ok { // a failed read finds none
		return holding{}, cmpErr(err, "the artist is gone")
	}
	h := holding{name: ar.Name + " - " + al.Title, profile: music.ProfileOrDefault(ar.ProfileKey)}
	tracks, err := c.st.Music().Tracks(ctx, id)
	if err != nil || len(tracks) == 0 {
		return h, cmpErr(err, "no tracks known")
	}
	ids := make([]int64, len(tracks))
	for i, t := range tracks {
		ids[i] = t.FileID
	}
	return c.withFiles(ctx, h, ids...)
}

// withFiles adds the library files by id; errNoFile when any is missing.
func (c *coverage) withFiles(ctx context.Context, h holding, ids ...int64) (holding, error) {
	for _, id := range ids {
		f, ok, err := c.st.Library().File(ctx, id)
		if err != nil {
			return h, err
		}
		if id == 0 || !ok {
			return h, errNoFile
		}
		h.files = append(h.files, f)
	}
	return h, nil
}

func cmpErr(err error, gone string) error {
	if err != nil {
		return err
	}
	return errors.New(gone)
}
