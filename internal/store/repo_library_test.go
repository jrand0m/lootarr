// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// libraryFixture stores a movie, a series with two episodes and an album
// with one track, each linked to a library file; the two episodes share one.
type libraryFixture struct {
	st                 *Store
	movie              domain.Movie
	ep1, ep2           domain.Episode
	track              domain.Track
	mf, ef, tf, spared domain.LibraryFile
}

func newLibraryFixture(t *testing.T) libraryFixture {
	t.Helper()
	st := open(t, t.TempDir())
	f := libraryFixture{st: st}
	lib := st.Library()
	var err error
	f.movie, _, err = st.Movies().Add(ctx, domain.Movie{TMDBID: 1, Title: "M", Monitored: true, MinAvailability: domain.AvailReleased, Path: "/m/M"})
	must(t, err)
	s, seasons, eps := tvFixture()
	s, _, err = st.TV().AddSeries(ctx, s, seasons, eps)
	must(t, err)
	list, err := st.TV().Episodes(ctx, s.ID)
	must(t, err)
	f.ep1, f.ep2 = list[1], list[2]
	day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	ar, _, err := st.Music().AddArtist(ctx, domain.Artist{MBID: "a", Name: "A", Path: "/mu/A", ProfileKey: "lossless", MetadataProfile: "standard", MonitorNew: domain.MonitorNewItemsNew, AddedAt: day},
		[]domain.Album{{MBID: "g", Title: "G"}})
	must(t, err)
	albums, err := st.Music().Albums(ctx, ar.ID)
	must(t, err)
	must(t, st.Music().SetEdition(ctx, albums[0], []domain.Track{{Medium: 1, Number: 1, Title: "T"}}))
	tracks, err := st.Music().Tracks(ctx, albums[0].ID)
	must(t, err)
	f.track = tracks[0]
	save := func(item domain.ItemRef, path string) domain.LibraryFile {
		lf, err := lib.SaveFile(ctx, domain.LibraryFile{Item: item, Path: path})
		must(t, err)
		return lf
	}
	f.mf = save(f.movie.Ref(), "/m/M/M.mkv")
	f.ef = save(f.ep1.Ref(), "/tv/Show/S01E01E02.mkv")
	f.tf = save(f.track.Ref(), "/mu/A/G/01.flac")
	f.spared = save(domain.ItemRef{Kind: domain.KindMovie, ID: 99}, "/m/Other/O.mkv")
	must(t, st.Movies().SetFile(ctx, f.movie.ID, f.mf.ID))
	must(t, st.TV().SetFile(ctx, []int64{f.ep1.ID, f.ep2.ID}, f.ef.ID))
	must(t, st.Music().SetTrackFile(ctx, f.track.ID, f.tf.ID))
	return f
}

func TestLibraryFilesListsEveryFile(t *testing.T) {
	f := newLibraryFixture(t)
	files, err := f.st.Library().Files(ctx)
	must(t, err)
	var paths []string
	for _, lf := range files {
		paths = append(paths, lf.Path)
	}
	want := []string{f.mf.Path, f.ef.Path, f.tf.Path, f.spared.Path}
	if !slices.Equal(paths, want) {
		t.Fatalf("files %v, want %v", paths, want)
	}
}

func TestLibraryReleaseClearsEveryLinkOnce(t *testing.T) {
	f := newLibraryFixture(t)
	lib := f.st.Library()
	cases := []struct {
		file domain.LibraryFile
		want []domain.ItemRef
	}{
		{f.mf, []domain.ItemRef{f.movie.Ref()}},
		{f.ef, []domain.ItemRef{f.ep1.Ref(), f.ep2.Ref()}},
		{f.tf, []domain.ItemRef{f.track.Ref()}},
	}
	for _, c := range cases {
		items, ok, err := lib.Release(ctx, c.file.ID, c.file.Path)
		must(t, err)
		if !ok || !slices.Equal(items, c.want) {
			t.Fatalf("release %s: %v %v, want %v", c.file.Path, items, ok, c.want)
		}
		if _, found, _ := lib.File(ctx, c.file.ID); found {
			t.Fatalf("%s still recorded", c.file.Path)
		}
		if items, ok, err := lib.Release(ctx, c.file.ID, c.file.Path); err != nil || ok || items != nil {
			t.Fatalf("second release: %v %v %v", items, ok, err)
		}
	}
	m, _, _ := f.st.Movies().Get(ctx, f.movie.ID)
	e1, _, _ := f.st.TV().Episode(ctx, f.ep1.ID)
	e2, _, _ := f.st.TV().Episode(ctx, f.ep2.ID)
	tr, _, _ := f.st.Music().Track(ctx, f.track.ID)
	if m.FileID != 0 || e1.FileID != 0 || e2.FileID != 0 || tr.FileID != 0 {
		t.Fatalf("links left: movie %d episodes %d %d track %d", m.FileID, e1.FileID, e2.FileID, tr.FileID)
	}
	if _, found, _ := lib.File(ctx, f.spared.ID); !found {
		t.Fatal("an unrelated file was dropped")
	}
}

func TestLibraryReleaseKeepsAMovedFile(t *testing.T) {
	f := newLibraryFixture(t)
	lib := f.st.Library()
	must(t, lib.SetPath(ctx, f.mf.ID, "/m/M/M (renamed).mkv"))
	items, ok, err := lib.Release(ctx, f.mf.ID, f.mf.Path)
	if err != nil || ok || items != nil {
		t.Fatalf("release of a moved file: %v %v %v", items, ok, err)
	}
	if m, _, _ := f.st.Movies().Get(ctx, f.movie.ID); m.FileID != f.mf.ID {
		t.Fatalf("link cleared for a moved file: %d", m.FileID)
	}
}

func TestLibraryReleaseReportsAStoreError(t *testing.T) {
	f := newLibraryFixture(t)
	must(t, f.st.Close())
	items, ok, err := f.st.Library().Release(ctx, f.mf.ID, f.mf.Path)
	if err == nil || ok || items != nil {
		t.Fatalf("closed store: %v %v %v", items, ok, err)
	}
}

func TestLibraryMarkReplace(t *testing.T) {
	f := newLibraryFixture(t)
	lib := f.st.Library()
	must(t, lib.MarkReplace(ctx, f.mf.ID, true))
	got, ok, err := lib.File(ctx, f.mf.ID)
	must(t, err)
	if !ok || !got.Replace {
		t.Fatalf("marked: %+v", got)
	}
	if other, _, _ := lib.File(ctx, f.ef.ID); other.Replace {
		t.Fatal("only the marked file")
	}
	must(t, lib.MarkReplace(ctx, f.mf.ID, false))
	if got, _, _ = lib.File(ctx, f.mf.ID); got.Replace {
		t.Fatal("cleared")
	}
	saved, err := lib.SaveFile(ctx, domain.LibraryFile{Item: f.movie.Ref(), Path: "/m/M/new.mkv", Replace: true})
	must(t, err)
	if got, _, _ = lib.File(ctx, saved.ID); got.Replace {
		t.Fatal("a new file starts clear")
	}
}
