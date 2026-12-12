// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/tv"
)

// MaxSuggestions bounds the library items offered for a grab.
const MaxSuggestions = 20

// Suggestion is a library item a release can be grabbed for.
type Suggestion struct {
	Kind     domain.MediaKind `json:"kind"`
	ID       int64            `json:"id"`
	Title    string           `json:"title"`
	Year     int              `json:"year,omitempty"`
	Subtitle string           `json:"subtitle,omitempty"` // the artist of an album; "TV" for a series
	Matched  bool             `json:"matched"`            // the release title names this item
}

// Library walks the library items a release can be grabbed for, one at a
// time.
type Library interface {
	EachMovie(ctx context.Context, fn func(domain.Movie) error) error
	EachSeries(ctx context.Context, fn func(domain.Series) error) error
	EachAlbum(ctx context.Context, fn func(domain.Artist, domain.Album) error) error
}

// Suggest lists the items of the given kinds a release title names, by each
// kind's own matching rule (title and year for movies and series, artist and
// album for music).
func Suggest(ctx context.Context, lib Library, kinds []domain.MediaKind, title string) ([]Suggestion, error) {
	var out []Suggestion
	err := walk(ctx, lib, kinds, title, func(c candidate) {
		if c.Matched {
			out = append(out, c.Suggestion)
		}
	})
	return out[:min(len(out), MaxSuggestions)], err
}

// Find lists the items whose name holds the typed text, ignoring case,
// accents and punctuation: items the release title names first, then names
// that start with the text, then the rest.
func Find(ctx context.Context, lib Library, kinds []domain.MediaKind, title, text string) ([]Suggestion, error) {
	n := movies.Normalize(text)
	if n == "" {
		return nil, nil
	}
	type ranked struct {
		s    Suggestion
		rank int
	}
	var hits []ranked
	err := walk(ctx, lib, kinds, title, func(c candidate) {
		if r := c.rank(n); r != noMatch {
			hits = append(hits, ranked{c.Suggestion, r})
		}
	})
	slices.SortStableFunc(hits, func(a, b ranked) int { return cmp.Compare(a.rank, b.rank) })
	out := make([]Suggestion, 0, min(len(hits), MaxSuggestions))
	for _, h := range hits[:min(len(hits), MaxSuggestions)] {
		out = append(out, h.s)
	}
	return out, err
}

// candidate is one library item with its normalised names.
type candidate struct {
	Suggestion
	names []string
}

// noMatch is the rank of a candidate the typed text does not match.
const noMatch = -1

// rank places a candidate for typed text n: 0 named by the title, 1 a name
// starts with n, 2 a name holds n, noMatch otherwise.
func (c candidate) rank(n string) int {
	r := noMatch
	for _, name := range c.names {
		if strings.HasPrefix(name, n) {
			r = 1
			break
		}
		if strings.Contains(name, n) {
			r = 2
		}
	}
	if r == noMatch || !c.Matched {
		return r
	}
	return 0
}

// reading is a release title read once, as video and as music.
type reading struct {
	named bool
	video parse.ParsedRelease
	music parse.MusicRelease
}

type walker func(context.Context, Library, reading, func(candidate)) error

var walkers = map[domain.MediaKind]walker{domain.KindMovie: walkMovies, domain.KindTV: walkSeries, domain.KindMusic: walkAlbums}

// walk calls fn for every item of the kinds, marking those title names.
func walk(ctx context.Context, lib Library, kinds []domain.MediaKind, title string, fn func(candidate)) error {
	rd := reading{named: strings.TrimSpace(title) != "", video: parse.ParseRelease(title), music: parse.ParseMusic(title)}
	for _, k := range kinds {
		if w, ok := walkers[k]; ok {
			if err := w(ctx, lib, rd, fn); err != nil {
				return err
			}
		}
	}
	return nil
}

func walkMovies(ctx context.Context, lib Library, rd reading, fn func(candidate)) error {
	return lib.EachMovie(ctx, func(m domain.Movie) error {
		fn(candidate{Suggestion{Kind: domain.KindMovie, ID: m.ID, Title: m.Title, Year: m.Year,
			Matched: rd.named && movies.Matches(m, rd.video)}, movies.IndexKeys(m)})
		return nil
	})
}

func walkSeries(ctx context.Context, lib Library, rd reading, fn func(candidate)) error {
	return lib.EachSeries(ctx, func(s domain.Series) error {
		fn(candidate{Suggestion{Kind: domain.KindTV, ID: s.ID, Title: s.Title, Year: s.Year, Subtitle: "TV",
			Matched: rd.named && tv.Matches(s, rd.video)}, tv.IndexKeys(s)})
		return nil
	})
}

func walkAlbums(ctx context.Context, lib Library, rd reading, fn func(candidate)) error {
	return lib.EachAlbum(ctx, func(ar domain.Artist, al domain.Album) error {
		fn(candidate{Suggestion{Kind: domain.KindMusic, ID: al.ID, Title: al.Title, Year: al.Year(), Subtitle: ar.Name,
			Matched: rd.named && music.Matches(ar, al, rd.music)}, []string{movies.Normalize(al.Title), movies.Normalize(ar.Name)}})
		return nil
	})
}
