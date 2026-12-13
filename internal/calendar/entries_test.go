// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

var (
	now  = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	from = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	to   = from.AddDate(0, 0, 7)
)

func day(d int) *time.Time { t := from.AddDate(0, 0, d); return &t }

func TestStatusOfPicksTheFirstThatHolds(t *testing.T) {
	cases := []struct {
		file, queued, available bool
		want                    Status
	}{
		{true, true, false, StatusHasFile},
		{false, true, false, StatusQueued},
		{false, false, false, StatusNotAvailable},
		{false, false, true, StatusWanted},
		{true, false, true, StatusHasFile},
		{false, true, true, StatusQueued},
	}
	for _, c := range cases {
		if got := StatusOf(c.file, c.queued, c.available); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestMovieReleasesInTheWindow(t *testing.T) {
	m := domain.Movie{InCinemas: day(-1), Digital: day(0), Physical: day(6)}
	got := MovieReleases(m, from, to)
	want := []Release{{DateType: DigitalRelease, At: *day(0)}, {DateType: PhysicalRelease, At: *day(6)}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	m = domain.Movie{InCinemas: day(3), Physical: day(7)}
	if got := MovieReleases(m, from, to); len(got) != 1 || got[0].DateType != InCinemas {
		t.Fatalf("the end is exclusive: %+v", got)
	}
	if got := MovieReleases(domain.Movie{}, from, to); len(got) != 0 {
		t.Fatalf("no dates: %+v", got)
	}
	late := time.Date(2026, 12, 9, 22, 0, 0, 0, time.FixedZone("x", -5*3600))
	if got := MovieReleases(domain.Movie{Digital: &late}, from, to); len(got) != 1 || !got[0].At.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("a release lands on its UTC date at midnight: %+v", got)
	}
}

func episode(id int64, airs *time.Time, file int64) tv.CalendarItem {
	return tv.CalendarItem{Episode: tv.EpisodeView{Episode: domain.Episode{ID: id, SeriesID: 12, Season: 2, Number: int(id), AirAt: airs,
		Monitored: true, FileID: file, RuntimeMin: 50}}, Series: tv.SeriesRef{ID: 12, Title: "Series"}}
}

func TestBuildJoinsEpisodesAndMovieReleases(t *testing.T) {
	aired := episode(5, day(1), 0)
	aired.Episode.Title = "The Title"
	onDisk := episode(6, day(1), 77)
	future := episode(7, day(2), 0)
	queued := episode(8, day(0), 0)
	unmonitored := episode(9, day(1), 0)
	unmonitored.Episode.Monitored = false
	film := domain.Movie{ID: 3, Title: "Movie", Monitored: true, MinAvailability: domain.AvailReleased, Digital: day(1), Physical: day(4)}
	off := domain.Movie{ID: 4, Title: "Off", Digital: day(1)}
	in := Input{Episodes: []tv.CalendarItem{future, onDisk, aired, queued, unmonitored}, Movies: []domain.Movie{film, off},
		Live: map[domain.MediaKind]map[int64]bool{domain.KindTV: {8: true}}, From: from, To: to, Now: now}
	got := Build(in)
	ids := make([]string, len(got))
	for i, e := range got {
		ids[i] = e.ID
	}
	want := []string{"episode-8", "episode-5", "episode-6", "movie-3-digital", "episode-7", "movie-3-physical"}
	if !slices.Equal(ids, want) {
		t.Fatalf("%v", ids)
	}
	ep := got[1]
	if ep.Kind != domain.KindTV || ep.Item != (domain.ItemRef{Kind: domain.KindTV, ID: 5}) || ep.Parent == nil || *ep.Parent != (Parent{ID: 12, Title: "Series"}) ||
		ep.Title != "Series" || ep.Detail != "S02E05 · The Title" || !ep.At.Equal(*day(1)) || ep.AllDay || ep.DateType != Airs || ep.RuntimeMin != 50 {
		t.Fatalf("%+v", ep)
	}
	if got[0].Status != StatusQueued || got[2].Status != StatusHasFile || got[4].Status != StatusNotAvailable || got[2].Detail != "S02E06" {
		t.Fatalf("statuses %+v", got)
	}
	mv := got[3]
	if mv.Kind != domain.KindMovie || mv.Item != film.Ref() || mv.Parent != nil || mv.Title != "Movie" || mv.Detail != "" || !mv.AllDay ||
		mv.DateType != DigitalRelease || mv.Status != StatusWanted {
		t.Fatalf("%+v", mv)
	}
	film.Digital, film.Physical = nil, day(4)
	got = Build(Input{Movies: []domain.Movie{film}, Live: map[domain.MediaKind]map[int64]bool{domain.KindMovie: {3: true}}, From: from, To: to, Now: now})
	if len(got) != 1 || got[0].Status != StatusQueued || got[0].DateType != PhysicalRelease {
		t.Fatalf("queued: %+v", got)
	}
	got = Build(Input{Movies: []domain.Movie{film}, From: from, To: to, Now: now})
	if len(got) != 1 || got[0].Status != StatusNotAvailable {
		t.Fatalf("not out yet: %+v", got)
	}
}

func TestBuildKeepsReleaseOrderOnTheSameDay(t *testing.T) {
	film := domain.Movie{ID: 3, Title: "Movie", Monitored: true, InCinemas: day(1), Digital: day(1), Physical: day(1)}
	got := Build(Input{Movies: []domain.Movie{film}, From: from, To: to, Now: now})
	var types []string
	for _, e := range got {
		types = append(types, e.DateType)
	}
	if !slices.Equal(types, []string{InCinemas, DigitalRelease, PhysicalRelease}) {
		t.Fatalf("%v", types)
	}
}
