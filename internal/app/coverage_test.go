// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// shelfLib is a library with a movie, a series with three episodes (two
// with a file) and an album with two tracks, each file at a quality.
type shelfLib struct {
	t     *testing.T
	ctx   context.Context
	st    *store.Store
	c     *coverage
	movie domain.Movie
	eps   []domain.Episode
	album domain.Album
}

func newShelfLib(t *testing.T, movieQ, episodeQ, trackQ string) *shelfLib {
	t.Helper()
	ctx := context.Background()
	st := testkit.Store(t)
	l := &shelfLib{t: t, ctx: ctx, st: st, c: newCoverage(st)}
	var err error
	l.movie, _, err = st.Movies().Add(ctx, domain.Movie{TMDBID: 1, Title: "Seven Samurai", Year: 1954, RuntimeMin: 200,
		Monitored: true, MinAvailability: domain.AvailReleased, Path: "/m/S", ProfileKey: "hd1080p"})
	l.must(err)
	l.must(st.Movies().SetFile(ctx, l.movie.ID, l.file(l.movie.Ref(), "/m/S/s.mkv", movieQ)))
	s, _, err := st.TV().AddSeries(ctx, domain.Series{TMDBID: 2, Title: "Futurama", Year: 1999, Path: "/tv/F", ProfileKey: "hd1080p", Monitored: true, Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll},
		[]domain.Season{{Number: 11, Monitored: true}}, []domain.Episode{{Season: 11, Number: 3, Title: "a"},
			{Season: 11, Number: 4, Title: "b"}, {Season: 11, Number: 5, Title: "c"}})
	l.must(err)
	l.eps, err = st.TV().Episodes(ctx, s.ID)
	l.must(err)
	for _, e := range l.eps[:2] {
		l.must(st.TV().SetFile(ctx, []int64{e.ID}, l.file(e.Ref(), "/tv/F/"+e.Title+".mkv", episodeQ)))
	}
	day := time.Date(2013, 9, 9, 0, 0, 0, 0, time.UTC)
	ar, _, err := st.Music().AddArtist(ctx, domain.Artist{MBID: "a", Name: "Arctic Monkeys", Path: "/mu/A", ProfileKey: "standard", MetadataProfile: "standard",
		MonitorNew: domain.MonitorNewItemsNew, AddedAt: day}, []domain.Album{{MBID: "g", Title: "AM", ReleaseDate: &day}})
	l.must(err)
	albums, err := st.Music().Albums(ctx, ar.ID)
	l.must(err)
	l.album = albums[0]
	l.must(st.Music().SetEdition(ctx, l.album, []domain.Track{{Medium: 1, Number: 1, Title: "One"}, {Medium: 1, Number: 2, Title: "Two"}}))
	tracks, err := st.Music().Tracks(ctx, l.album.ID)
	l.must(err)
	for _, tr := range tracks {
		l.must(st.Music().SetTrackFile(ctx, tr.ID, l.file(tr.Ref(), "/mu/A/"+tr.Title+".flac", trackQ)))
	}
	l.must(l.c.Refresh(ctx))
	return l
}

func (l *shelfLib) must(err error) {
	l.t.Helper()
	if err != nil {
		l.t.Fatal(err)
	}
}

func (l *shelfLib) file(item domain.ItemRef, path, quality string) int64 {
	l.t.Helper()
	f, err := l.st.Library().SaveFile(l.ctx, domain.LibraryFile{Item: item, Path: path, Quality: quality, FormatScore: 0, Revision: 1})
	l.must(err)
	return f.ID
}

func (l *shelfLib) cover(kind domain.MediaKind, title string, size int64, items ...domain.ItemRef) lifecycle.Coverage {
	return l.c.Cover(l.ctx, kind, title, []lifecycle.File{{Path: "x/a.mkv", Size: size}, {Path: "x/a.nfo", Size: 9}}, items)
}

func TestCoverageOfMoviesFollowsTheProfile(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	for _, tc := range []struct {
		title string
		size  int64
		state lifecycle.CoverState
		why   string
	}{
		{"Seven.Samurai.1954.720p.WEB-DL.x264", 1 << 30, lifecycle.CoverCovered, "webdl-720p is not allowed by the profile"},
		{"Seven.Samurai.1954.2160p.UHD.BluRay.HDR.x265", 1 << 30, lifecycle.CoverCovered, "is not allowed by the profile"},
		{"Seven.Samurai.1954.1080p.WEB-DL.x264", 1 << 30, lifecycle.CoverCovered, "the profile keeps the library's bluray-1080p over webdl-1080p"},
		{"Seven.Samurai.1954.1080p.BluRay.x264", 1 << 30, lifecycle.CoverCovered, "the profile keeps the library's bluray-1080p over bluray-1080p"},
		{"Seven Samurai (1954) 1080p BluRay x264", 1 << 40, lifecycle.CoverCovered, "is larger than the profile allows"},
		{"Seven.Samurai.1954.1080p.BluRay.REMUX", 1 << 30, lifecycle.CoverCovered, ""},
		{"Drunken.Master.1978.1080p.BluRay", 1 << 30, lifecycle.CoverUnmatched, "the name matches no library item"},
	} {
		got := l.cover(domain.KindMovie, tc.title, tc.size)
		if got.State != tc.state || !strings.Contains(got.Why, tc.why) {
			t.Errorf("%s: %+v", tc.title, got)
		}
		if tc.state == lifecycle.CoverCovered && !slices.Equal(got.Items, []string{"Seven Samurai (1954)"}) {
			t.Errorf("%s: items %v", tc.title, got.Items)
		}
	}
}

func TestCoverageKeepsAnUpgrade(t *testing.T) {
	l := newShelfLib(t, "hdtv-1080p", "sdtv", "mp3-128")
	got := l.cover(domain.KindMovie, "Seven.Samurai.1954.1080p.BluRay.x264", 1<<30)
	if got.State != lifecycle.CoverNotCovered || got.Why != "bluray-1080p upgrades the library's hdtv-1080p" {
		t.Fatalf("%+v", got)
	}
	// a library file outside its profile covers nothing: replacing it is another rule's decision
	ep := l.cover(domain.KindTV, "Futurama.S11E03.2160p.WEB.H265-X", 1<<29)
	if ep.State != lifecycle.CoverNotCovered || ep.Why != "the library's sdtv is outside the profile; replacing it is a separate decision" {
		t.Fatalf("%+v", ep)
	}
}

func TestCoverageOfEpisodes(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	got := l.cover(domain.KindTV, "Futurama.S11E03.720p.WEB.H264-X", 1<<29)
	if got.State != lifecycle.CoverCovered || !slices.Equal(got.Items, []string{"Futurama S11E03"}) {
		t.Fatalf("one episode: %+v", got)
	}
	pack := l.cover(domain.KindTV, "Futurama.S11.720p.WEB.H264-X", 1<<29)
	if pack.State != lifecycle.CoverNotCovered || !strings.Contains(pack.Why, "Futurama S11E05: no library file") {
		t.Fatalf("a pack with an episode the library lacks: %+v", pack)
	}
	if got := l.cover(domain.KindTV, "Futurama.S12E01.720p.WEB", 1); got.State != lifecycle.CoverUnmatched ||
		!strings.Contains(got.Why, "no episode of Futurama") {
		t.Fatalf("an episode not in the library: %+v", got)
	}
	tracked := l.cover(domain.KindTV, "whatever 720p WEB", 1, l.eps[0].Ref(), l.eps[1].Ref())
	if tracked.State != lifecycle.CoverCovered || !slices.Equal(tracked.Items, []string{"Futurama S11E03", "Futurama S11E04"}) {
		t.Fatalf("a grab's items are used as given: %+v", tracked)
	}
}

func TestCoverageOfAlbums(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	files := []lifecycle.File{{Path: "AM/01.mp3", Size: 9 << 20}, {Path: "AM/cover.jpg", Size: 50 << 20}}
	got := l.c.Cover(l.ctx, domain.KindMusic, "Arctic Monkeys - AM (2013) Mp3 320kbps", files, nil)
	if got.State != lifecycle.CoverCovered || !slices.Equal(got.Items, []string{"Arctic Monkeys - AM"}) {
		t.Fatalf("%+v", got)
	}
	if got := l.c.Cover(l.ctx, domain.KindMusic, "Rammstein - Mutter (2001) FLAC", files, nil); got.State != lifecycle.CoverUnmatched {
		t.Fatalf("%+v", got)
	}
}

func TestCoverageOfGoneOrAmbiguousItems(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	_, _, err := l.st.Movies().Add(l.ctx, domain.Movie{TMDBID: 3, Title: "Seven Samurai", Year: 1955, Path: "/m/S2",
		MinAvailability: domain.AvailReleased})
	l.must(err)
	l.must(l.c.Refresh(l.ctx))
	if got := l.cover(domain.KindMovie, "Seven.Samurai.1954.720p.WEB-DL", 1); got.State != lifecycle.CoverAmbiguous ||
		got.Why != "the name matches 2 library items" {
		t.Fatalf("%+v", got)
	}
	for ref, why := range map[domain.ItemRef]string{{Kind: domain.KindMovie, ID: 99}: "the movie is gone",
		{Kind: domain.KindTV, ID: 99}: "the episode is gone", {Kind: domain.KindMusic, ID: 99}: "the album is gone",
		{Kind: domain.KindBook, ID: 1}: "no library for book"} {
		if got := l.cover(ref.Kind, "x", 1, ref); got.State != lifecycle.CoverNotCovered || !strings.HasSuffix(got.Why, why) {
			t.Errorf("%s: %+v", ref, got)
		}
	}
	if got := l.cover(domain.KindBook, "x", 1); got.State != lifecycle.CoverUnmatched {
		t.Fatalf("books: %+v", got)
	}
}

func TestCoverageMatchesEachNamedMovieOnce(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	// a remake years apart shares the title but is not the release's movie
	_, _, err := l.st.Movies().Add(l.ctx, domain.Movie{TMDBID: 3, Title: "Seven Samurai", Year: 1980, Path: "/m/S2",
		MinAvailability: domain.AvailReleased})
	l.must(err)
	l.must(l.c.Refresh(l.ctx))
	for _, title := range []string{"Seven.Samurai.1954.1080p.BluRay.REMUX", "Seven Samurai AKA Seven Samurai 1954 1080p BluRay REMUX"} {
		if got := l.cover(domain.KindMovie, title, 1<<30); got.State != lifecycle.CoverCovered ||
			!slices.Equal(got.Items, []string{"Seven Samurai (1954)"}) {
			t.Errorf("%s: %+v", title, got)
		}
	}
}

func TestCoverageNeedsEveryLibraryFileAndTrack(t *testing.T) {
	l := newShelfLib(t, "bluray-1080p", "webdl-1080p", "mp3-320")
	day := time.Date(2001, 4, 2, 0, 0, 0, 0, time.UTC)
	ar, _, err := l.st.Music().AddArtist(l.ctx, domain.Artist{MBID: "r", Name: "Rammstein", Path: "/mu/R", ProfileKey: "standard",
		MetadataProfile: "standard", MonitorNew: domain.MonitorNewItemsNew, AddedAt: day},
		[]domain.Album{{MBID: "m", Title: "Mutter", ReleaseDate: &day}, {MBID: "s", Title: "Sehnsucht", ReleaseDate: &day}})
	l.must(err)
	albums, err := l.st.Music().Albums(l.ctx, ar.ID)
	l.must(err)
	single := albums[0]
	l.must(l.st.Music().SetEdition(l.ctx, single, []domain.Track{{Medium: 1, Number: 1, Title: "Mein Herz brennt"}}))
	tracks, err := l.st.Music().Tracks(l.ctx, single.ID)
	l.must(err)
	l.must(l.st.Music().SetTrackFile(l.ctx, tracks[0].ID, l.file(tracks[0].Ref(), "/mu/R/1.flac", "mp3-320")))
	music := []lifecycle.File{{Path: "M/01.mp3", Size: 9 << 20}}
	if got := l.c.Cover(l.ctx, domain.KindMusic, "Rammstein - Mutter (2001) Mp3 320kbps", music, []domain.ItemRef{single.Ref()}); got.State != lifecycle.CoverCovered {
		t.Errorf("an album of one track with its file: %+v", got)
	}
	if got := l.c.Cover(l.ctx, domain.KindMusic, "Rammstein - Sehnsucht (2001) Mp3 320kbps", music, []domain.ItemRef{albums[1].Ref()}); got.State != lifecycle.CoverNotCovered ||
		!strings.HasSuffix(got.Why, "no tracks known") {
		t.Errorf("an album without tracks: %+v", got)
	}
	m, _, err := l.st.Movies().Get(l.ctx, l.movie.ID)
	l.must(err)
	l.must(l.st.Library().DeleteFile(l.ctx, m.FileID))
	if got := l.cover(domain.KindMovie, "Seven.Samurai.1954.720p.WEB-DL.x264", 1<<30); got.State != lifecycle.CoverNotCovered ||
		!strings.HasSuffix(got.Why, "no library file") {
		t.Errorf("a movie whose library file is gone: %+v", got)
	}
}

func TestCandidateIsTheLastOfTheLargestAudioFiles(t *testing.T) {
	p := music.ProfileOrDefault("standard")
	title := "Arctic Monkeys - AM (2013)"
	files := []lifecycle.File{{Path: "AM/01.mp3", Size: 5}, {Path: "AM/02.flac", Size: 5}, {Path: "AM/cover.jpg", Size: 50}}
	got, size := candidateOf(domain.KindMusic, title, files, p)
	want := importer.AudioCandidate(title, "AM/02.flac", p)
	if size != 5 || got.Quality != want.Quality || got.Quality == importer.AudioCandidate(title, "AM/01.mp3", p).Quality {
		t.Fatalf("got %+v (%d), want %+v", got.Quality, size, want.Quality)
	}
}
