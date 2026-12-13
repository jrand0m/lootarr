// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/queue"
)

var ctx = context.Background()

// walker is the test library that can also be walked.
type walker struct {
	shelf
	failAlbums, failEpisodes, failEach bool
}

func eachOf[T any](m map[int64]T, fail bool, fn func(T) error) error {
	if fail {
		return errGone
	}
	for _, v := range m {
		if err := fn(v); err != nil {
			return err
		}
	}
	return nil
}

func (w walker) EachMovie(_ context.Context, fn func(domain.Movie) error) error {
	return eachOf(w.movies, w.failEach, fn)
}
func (w walker) EachSeries(_ context.Context, fn func(domain.Series) error) error {
	return eachOf(w.series, w.failEach, fn)
}
func (w walker) EachArtist(_ context.Context, fn func(domain.Artist) error) error {
	return eachOf(w.artists, w.failEach, fn)
}
func (w walker) Albums(_ context.Context, artistID int64) ([]domain.Album, error) {
	if w.failAlbums {
		return nil, errGone
	}
	var out []domain.Album
	for _, a := range w.albums {
		if a.ArtistID == artistID {
			out = append(out, a)
		}
	}
	return out, nil
}
func (w walker) Episodes(ctx context.Context, seriesID int64) ([]domain.Episode, error) {
	if w.failEpisodes {
		return nil, errGone
	}
	return w.shelf.Episodes(ctx, seriesID)
}

func assignLibrary() walker {
	lib := library()
	lib.movies[2] = domain.Movie{ID: 2, Title: "Example", Year: 1980}
	lib.movies[3] = domain.Movie{ID: 3, Title: "Another Film", Year: 2021, AltTitles: []string{"Example Two"}}
	lib.series[8] = domain.Series{ID: 8, Title: "Guy Next Door", Year: 2010}
	lib.episodes[1] = domain.Episode{ID: 1, SeriesID: 7, Season: 18, Number: 1, Title: "Pilot"}
	lib.artists[10] = domain.Artist{ID: 10, Name: "Other Band"}
	lib.albums[6] = domain.Album{ID: 6, ArtistID: 10, Title: "First Record"}
	return walker{shelf: lib}
}

func ids(cs []queue.Candidate) []int64 {
	out := make([]int64, len(cs))
	for i, c := range cs {
		out[i] = c.Item.ID
	}
	return out
}

func TestMovieCandidates(t *testing.T) {
	s := assignShelf{lib: assignLibrary()}
	got, err := s.Candidates(ctx, domain.KindMovie, "Example.2021.1080p.WEB-DL-GRP", "")
	if err != nil || !reflect.DeepEqual(ids(got), []int64{1}) || !got[0].Exact || got[0].Year != 2021 ||
		!reflect.DeepEqual(got[0].Links, []domain.ItemRef{{Kind: domain.KindMovie, ID: 1}}) {
		t.Fatalf("exact: %+v %v", got, err)
	}
	got, _ = s.Candidates(ctx, domain.KindMovie, "Example.2021.1080p.WEB-DL-GRP", "EXAMPLE")
	if !reflect.DeepEqual(ids(got), []int64{1, 3, 2}) || got[1].Exact {
		t.Fatalf("search, exact first then by title, alt titles too: %+v", got)
	}
	if got, _ := s.Candidates(ctx, domain.KindMovie, "x", "nothing"); got == nil || len(got) != 0 {
		t.Fatalf("none: %+v", got)
	}
	if _, err := (assignShelf{lib: walker{shelf: library(), failEach: true}}).Candidates(ctx, domain.KindMovie, "x", ""); !errors.Is(err, errGone) {
		t.Fatal(err)
	}
	if got, err := s.Candidates(ctx, domain.KindBook, "x", ""); err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestSeriesCandidatesProposeTheCoveredEpisodes(t *testing.T) {
	s := assignShelf{lib: assignLibrary()}
	got, err := s.Candidates(ctx, domain.KindTV, "Family.Guy.S19.1080p.WEB-GRP", "")
	if err != nil || len(got) != 1 || got[0].Item != (domain.ItemRef{Kind: domain.KindTV, ID: 7, Variant: domain.VariantSeries}) || !got[0].Exact {
		t.Fatalf("%+v %v", got, err)
	}
	if !reflect.DeepEqual(got[0].Links, []domain.ItemRef{{Kind: domain.KindTV, ID: 11}, {Kind: domain.KindTV, ID: 12}, {Kind: domain.KindTV, ID: 13}, {Kind: domain.KindTV, ID: 14}}) {
		t.Fatalf("links %+v", got[0].Links)
	}
	u := got[0].Units
	if len(u) != 8 || u[0].Label != "S18E01 · Pilot" || u[0].Proposed || u[1].Label != "S18E02" || !u[3].Proposed || u[3].Season != 19 || u[3].Number != 1 || u[7].Proposed {
		t.Fatalf("units %+v", u)
	}
	got, _ = s.Candidates(ctx, domain.KindTV, "Family.Guy.S19.1080p.WEB-GRP", "guy")
	if !reflect.DeepEqual(ids(got), []int64{7, 8}) || got[1].Exact || len(got[1].Links) != 0 {
		t.Fatalf("search %+v", got)
	}
	if _, err := (assignShelf{lib: walker{shelf: library(), failEpisodes: true}}).Candidates(ctx, domain.KindTV, "Family.Guy.S19", ""); !errors.Is(err, errGone) {
		t.Fatal(err)
	}
	if _, err := (assignShelf{lib: walker{shelf: library(), failEach: true}}).Candidates(ctx, domain.KindTV, "Family.Guy.S19", ""); !errors.Is(err, errGone) {
		t.Fatal(err)
	}
}

func TestAlbumCandidates(t *testing.T) {
	s := assignShelf{lib: assignLibrary()}
	got, err := s.Candidates(ctx, domain.KindMusic, "The Band - First Record (2001) [FLAC]", "")
	if err != nil || !reflect.DeepEqual(ids(got), []int64{4}) || got[0].Subtitle != "The Band" || !got[0].Exact {
		t.Fatalf("exact, the other band's same title is not offered: %+v %v", got, err)
	}
	got, _ = s.Candidates(ctx, domain.KindMusic, "The Band - First Record (2001) [FLAC]", "record")
	if !reflect.DeepEqual(ids(got), []int64{4, 6, 5}) {
		t.Fatalf("search: %+v", got)
	}
	got, _ = s.Candidates(ctx, domain.KindMusic, "x", "other band")
	if !reflect.DeepEqual(ids(got), []int64{6}) {
		t.Fatalf("by artist: %+v", got)
	}
	lib := assignLibrary()
	lib.artists[11] = domain.Artist{ID: 11, Name: "Various Artists"}
	lib.albums[12] = domain.Album{ID: 12, ArtistID: 11, Title: "Summer Hits"}
	if got, _ = (assignShelf{lib: lib}).Candidates(ctx, domain.KindMusic, "VA - Summer Hits (2001) [FLAC]", ""); !reflect.DeepEqual(ids(got), []int64{12}) {
		t.Fatalf("a compilation is found under various artists without a query: %+v", got)
	}
	if _, err := (assignShelf{lib: walker{shelf: library(), failAlbums: true}}).Candidates(ctx, domain.KindMusic, "The Band - First Record", ""); !errors.Is(err, errGone) {
		t.Fatal(err)
	}
}

func TestTopCapsAndOrders(t *testing.T) {
	var list []queue.Candidate
	for i := 24; i >= 0; i-- {
		list = append(list, queue.Candidate{Title: fmt.Sprintf("t%02d", i)})
	}
	list = append(list, queue.Candidate{Title: "zzz", Exact: true}, queue.Candidate{Title: "B"}, queue.Candidate{Title: "a"})
	got := top(list)
	if len(got) != maxCandidates || got[0].Title != "zzz" || got[1].Title != "a" || got[2].Title != "B" || got[3].Title != "t00" {
		t.Fatalf("%+v", got[:4])
	}
}

func TestCheckPickedItems(t *testing.T) {
	s := assignShelf{lib: assignLibrary()}
	ok := []struct {
		kind domain.MediaKind
		ref  domain.ItemRef
	}{
		{domain.KindMovie, domain.ItemRef{Kind: domain.KindMovie, ID: 1}},
		{domain.KindTV, domain.ItemRef{Kind: domain.KindTV, ID: 11}},
		{domain.KindMusic, domain.ItemRef{Kind: domain.KindMusic, ID: 4}},
	}
	for _, c := range ok {
		if err := s.Check(ctx, c.kind, []domain.ItemRef{c.ref}); err != nil {
			t.Errorf("%v: %v", c.ref, err)
		}
	}
	bad := map[string]struct {
		kind domain.MediaKind
		ref  domain.ItemRef
		has  string
	}{
		"other kind": {domain.KindMovie, domain.ItemRef{Kind: domain.KindTV, ID: 11}, "tv:11 is not a movie item"},
		"gone movie": {domain.KindMovie, domain.ItemRef{Kind: domain.KindMovie, ID: 99}, "movie:99 is not in the library"},
		"gone ep":    {domain.KindTV, domain.ItemRef{Kind: domain.KindTV, ID: 99}, "not in the library"},
		"gone album": {domain.KindMusic, domain.ItemRef{Kind: domain.KindMusic, ID: 99}, "not in the library"},
		"book":       {domain.KindBook, domain.ItemRef{Kind: domain.KindBook, ID: 1}, "book items cannot be linked"},
	}
	for name, c := range bad {
		if err := s.Check(ctx, c.kind, []domain.ItemRef{c.ref}); err == nil || !strings.Contains(err.Error(), c.has) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
