// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/tv"
)

// maxCandidates caps the library items offered for one download.
const maxCandidates = 20

// libraryWalker reads the whole library, kind by kind.
type libraryWalker interface {
	shelfReader
	EachMovie(ctx context.Context, fn func(domain.Movie) error) error
	EachSeries(ctx context.Context, fn func(domain.Series) error) error
	EachArtist(ctx context.Context, fn func(domain.Artist) error) error
	Albums(ctx context.Context, artistID int64) ([]domain.Album, error)
}

func (s appShelf) EachMovie(ctx context.Context, fn func(domain.Movie) error) error {
	return s.a.Movies.Each(ctx, fn)
}
func (s appShelf) EachSeries(ctx context.Context, fn func(domain.Series) error) error {
	return s.a.TV.EachSeries(ctx, fn)
}
func (s appShelf) EachArtist(ctx context.Context, fn func(domain.Artist) error) error {
	return s.a.Music.EachArtist(ctx, fn)
}
func (s appShelf) Albums(ctx context.Context, artistID int64) ([]domain.Album, error) {
	return s.a.Music.Albums(ctx, artistID)
}

// assignShelf finds the library items a download can be assigned to with
// the matchers the automation uses.
type assignShelf struct{ lib libraryWalker }

// Candidates are the items the release name names (query empty) or the
// items whose title holds the query, exact matches first, at most
// maxCandidates.
func (s assignShelf) Candidates(ctx context.Context, kind domain.MediaKind, release, query string) ([]queue.Candidate, error) {
	want := assignFilter(query)
	switch kind {
	case domain.KindMovie:
		return s.movies(ctx, parse.ParseRelease(release), want)
	case domain.KindTV:
		return s.series(ctx, parse.ParseRelease(release), want)
	case domain.KindMusic:
		return s.albums(ctx, parse.ParseMusic(release), query == "", want)
	}
	return []queue.Candidate{}, nil
}

// assignFilter keeps the exact matches without a query, else the items one of
// whose names holds it (letters and digits only, any case).
func assignFilter(query string) func(exact bool, names ...string) bool {
	q := movies.Normalize(query)
	return func(exact bool, names ...string) bool {
		if query == "" {
			return exact
		}
		for _, n := range names {
			if strings.Contains(movies.Normalize(n), q) {
				return true
			}
		}
		return false
	}
}

// top orders candidates exact first, then by title, and caps them.
func top(list []queue.Candidate) []queue.Candidate {
	slices.SortStableFunc(list, func(a, b queue.Candidate) int {
		if a.Exact != b.Exact {
			if a.Exact {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return list[:min(len(list), maxCandidates)]
}

func (s assignShelf) movies(ctx context.Context, p parse.ParsedRelease, want func(bool, ...string) bool) ([]queue.Candidate, error) {
	out := []queue.Candidate{}
	err := s.lib.EachMovie(ctx, func(m domain.Movie) error {
		if exact := movies.Matches(m, p); want(exact, append([]string{m.Title}, m.AltTitles...)...) {
			ref := domain.ItemRef{Kind: domain.KindMovie, ID: m.ID}
			out = append(out, queue.Candidate{Item: ref, Title: m.Title, Year: m.Year, Exact: exact, Links: []domain.ItemRef{ref}})
		}
		return nil
	})
	return top(out), err
}

func (s assignShelf) series(ctx context.Context, p parse.ParsedRelease, want func(bool, ...string) bool) ([]queue.Candidate, error) {
	out := []queue.Candidate{}
	err := s.lib.EachSeries(ctx, func(se domain.Series) error {
		if exact := tv.Matches(se, p); want(exact, tv.Titles(se)...) {
			out = append(out, queue.Candidate{Item: domain.ItemRef{Kind: domain.KindTV, ID: se.ID, Variant: domain.VariantSeries},
				Title: se.Title, Year: se.Year, Exact: exact})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out = top(out)
	for i := range out {
		eps, err := s.lib.Episodes(ctx, out[i].Item.ID)
		if err != nil {
			return nil, err
		}
		out[i].Links, out[i].Units = episodeUnits(p.Episode, eps)
	}
	return out, nil
}

// episodeUnits are a series' episodes in air order, the ones the release
// covers proposed, and the links those make.
func episodeUnits(ep parse.Episode, eps []domain.Episode) ([]domain.ItemRef, []queue.Unit) {
	slices.SortFunc(eps, func(a, b domain.Episode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	covered := map[int64]bool{}
	for _, e := range tv.Covered(ep, eps) {
		covered[e.ID] = true
	}
	links, units := []domain.ItemRef{}, make([]queue.Unit, len(eps))
	for i, e := range eps {
		ref := domain.ItemRef{Kind: domain.KindTV, ID: e.ID}
		units[i] = queue.Unit{Item: ref, Season: e.Season, Number: e.Number, Label: episodeLabel(e), Proposed: covered[e.ID]}
		if covered[e.ID] {
			links = append(links, ref)
		}
	}
	return links, units
}

func episodeLabel(e domain.Episode) string {
	l := fmt.Sprintf("S%02dE%02d", e.Season, e.Number)
	if e.Title != "" {
		l += " · " + e.Title
	}
	return l
}

// albums looks at every artist's albums; without a query only artists the
// release could name (same name, or a various-artists compilation).
func (s assignShelf) albums(ctx context.Context, m parse.MusicRelease, exactOnly bool, want func(bool, ...string) bool) ([]queue.Candidate, error) {
	out := []queue.Candidate{}
	err := s.lib.EachArtist(ctx, func(ar domain.Artist) error {
		if exactOnly && !music.IsVarious(ar) && !music.SameName(m.Artist, ar.Name) {
			return nil
		}
		als, err := s.lib.Albums(ctx, ar.ID)
		if err != nil {
			return err
		}
		for _, al := range als {
			if exact := music.Matches(ar, al, m); want(exact, al.Title, ar.Name) {
				ref := domain.ItemRef{Kind: domain.KindMusic, ID: al.ID}
				out = append(out, queue.Candidate{Item: ref, Title: al.Title, Year: al.Year(), Subtitle: ar.Name, Exact: exact, Links: []domain.ItemRef{ref}})
			}
		}
		return nil
	})
	return top(out), err
}

// Check fails unless every ref is a library item of the kind that a
// download links to: a movie, an episode or an album.
func (s assignShelf) Check(ctx context.Context, kind domain.MediaKind, refs []domain.ItemRef) error {
	for _, r := range refs {
		if r.Kind != kind {
			return fmt.Errorf("%s is not a %s item", r, kind)
		}
		if err := s.exists(ctx, r); err != nil {
			return fmt.Errorf("%s is not in the library: %w", r, err)
		}
	}
	return nil
}

func (s assignShelf) exists(ctx context.Context, r domain.ItemRef) error {
	var err error
	switch r.Kind {
	case domain.KindMovie:
		_, err = s.lib.Movie(ctx, r.ID)
	case domain.KindTV:
		_, err = s.lib.Episode(ctx, r.ID)
	case domain.KindMusic:
		_, err = s.lib.Album(ctx, r.ID)
	default:
		err = fmt.Errorf("%s items cannot be linked", r.Kind)
	}
	return err
}
