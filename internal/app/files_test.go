// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/filecheck"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type fileEnv struct {
	a                     *App
	st                    *store.Store
	health                *health.Registry
	cfg                   atomic.Pointer[config.Config]
	episode               domain.Episode
	movies, tv, music     string
	movie                 domain.Movie
	movieFile, seriesFile domain.LibraryFile
	series                domain.Series
	artist                domain.Artist
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newFileEnv starts the pipeline with movie, TV and music root folders, a
// monitored movie and a series episode with files on disk, and an artist.
func newFileEnv(t *testing.T) *fileEnv {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	base := t.TempDir()
	e := &fileEnv{st: testkit.Store(t), movies: filepath.Join(base, "movies"), tv: filepath.Join(base, "tv"), music: filepath.Join(base, "music")}
	bus := events.New()
	t.Cleanup(bus.Close)
	e.health = health.New(bus, nil, nil)
	cfg := testConfig(e.movies)
	e.cfg.Store(cfg)
	cfg.RootFolders = []config.RootFolder{{Path: e.movies, Kind: domain.KindMovie}, {Path: e.tv, Kind: domain.KindTV},
		{Path: e.music, Kind: domain.KindMusic}}
	jobs := scheduler.New(scheduler.Options{})
	var err error
	aired := time.Now().AddDate(-1, 0, 0)
	e.movie, _, err = e.st.Movies().Add(ctx, domain.Movie{TMDBID: 5, Title: "Gone", Monitored: true, MinAvailability: domain.AvailAnnounced,
		ProfileKey: "any", RootFolder: e.movies, Path: filepath.Join(e.movies, "Gone (2020)"), AddedAt: time.Now()})
	check(t, err)
	e.movieFile = e.saveFile(t, e.movie.Ref(), filepath.Join(e.movie.Path, "Gone.mkv"))
	check(t, e.st.Movies().SetFile(ctx, e.movie.ID, e.movieFile.ID))
	touch(t, filepath.Join(e.movies, "Kept (2021)", "Kept.mkv"))
	e.series, _, err = e.st.TV().AddSeries(ctx, domain.Series{TMDBID: 7, Title: "Show", RootFolder: e.tv, Path: filepath.Join(e.tv, "Show"),
		ProfileKey: "hd1080p", Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll, Monitored: true, Tags: []string{}, AddedAt: time.Now()},
		[]domain.Season{{Number: 1, Monitored: true}}, []domain.Episode{{Season: 1, Number: 1, Title: "Pilot", Monitored: true, InMetadata: true, AirAt: &aired}})
	check(t, err)
	eps, err := e.st.TV().Episodes(ctx, e.series.ID)
	check(t, err)
	e.episode = eps[0]
	check(t, e.st.TV().MarkAvailable(ctx, []int64{eps[0].ID})) // aired long ago: no availability search at start
	e.seriesFile = e.saveFile(t, eps[0].Ref(), filepath.Join(e.series.Path, "Show - S01E01.mkv"))
	check(t, e.st.TV().SetFile(ctx, []int64{eps[0].ID}, e.seriesFile.ID))
	touch(t, filepath.Join(e.tv, "Other", "a.mkv"))
	e.artist, _, err = e.st.Music().AddArtist(ctx, domain.Artist{MBID: "a", Name: "Band", RootFolder: e.music, Path: filepath.Join(e.music, "Band"),
		ProfileKey: "lossless", MetadataProfile: "standard", MonitorNew: domain.MonitorNewItemsNew, AddedAt: time.Now()}, nil)
	check(t, err)
	e.a, err = New(ctx, Deps{Config: e.cfg.Load, Store: e.st, Bus: bus, Health: e.health, Jobs: jobs,
		HTTP: httpFor{}, Plugins: registry(), UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	check(t, err)
	jobs.Start(ctx)
	t.Cleanup(func() { _ = jobs.Stop(context.Background()) })
	check(t, e.a.Start(ctx))
	t.Cleanup(e.a.Close)
	return e
}

func (e *fileEnv) saveFile(t *testing.T, item domain.ItemRef, path string) domain.LibraryFile {
	t.Helper()
	touch(t, path)
	f, err := e.st.Library().SaveFile(context.Background(), domain.LibraryFile{Item: item, Path: path, Quality: "webdl-1080p"})
	check(t, err)
	return f
}

func (e *fileEnv) movieFileID(t *testing.T) int64 {
	t.Helper()
	m, _, err := e.st.Movies().Get(context.Background(), e.movie.ID)
	check(t, err)
	return m.FileID
}

func TestVanishedMovieFileMakesTheMovieWanted(t *testing.T) {
	e := newFileEnv(t)
	ctx := context.Background()
	if _, ok := e.a.Automation.Index().Get(e.movie.ID); ok {
		t.Fatal("a movie with its file is not wanted")
	}
	check(t, os.Remove(e.movieFile.Path))
	check(t, e.a.Files.Run(ctx))
	if id := e.movieFileID(t); id != 0 {
		t.Fatalf("file link kept: %d", id)
	}
	if w, ok := e.a.Automation.Index().Get(e.movie.ID); !ok || w.Reason != automation.ReasonMissing {
		t.Fatalf("not wanted after the file vanished: %+v %v", w, ok)
	}
	if h, ok := e.health.Get(filecheck.Ref(e.movies)); !ok || h.Status != domain.HealthOK {
		t.Fatalf("health %+v %v", h, ok)
	}
}

func TestUnmountedRootReleasesNothing(t *testing.T) {
	e := newFileEnv(t)
	check(t, os.RemoveAll(e.movies))
	check(t, os.MkdirAll(e.movies, 0o700)) // the bare mount point
	check(t, e.a.Files.Run(context.Background()))
	if id := e.movieFileID(t); id != e.movieFile.ID {
		t.Fatalf("released under an empty root: %d", id)
	}
	if h, _ := e.health.Get(filecheck.Ref(e.movies)); h.Status != domain.HealthDegraded {
		t.Fatalf("health %+v", h)
	}
}

func TestRescanChecksTheItemsFolder(t *testing.T) {
	e := newFileEnv(t)
	ctx := context.Background()
	check(t, os.Remove(e.movieFile.Path))
	check(t, os.Remove(e.seriesFile.Path))
	check(t, e.a.checkItemFiles(ctx, domain.ItemRef{Kind: domain.KindTV, ID: e.series.ID}))
	if _, ok, _ := e.st.Library().File(ctx, e.seriesFile.ID); ok {
		t.Fatal("the series file was not released")
	}
	if id := e.movieFileID(t); id != e.movieFile.ID {
		t.Fatal("a series rescan must not touch movies")
	}
	check(t, e.a.checkItemFiles(ctx, domain.ItemRef{Kind: domain.KindMusic, ID: e.artist.ID}))
	check(t, e.a.checkItemFiles(ctx, domain.ItemRef{Kind: domain.KindBook, ID: 1}))
	check(t, e.a.checkItemFiles(ctx, domain.ItemRef{Kind: domain.KindMovie}))
	if id := e.movieFileID(t); id != 0 {
		t.Fatal("a movie rescan checks every movie file")
	}
	if err := e.a.checkItemFiles(ctx, domain.ItemRef{Kind: domain.KindTV, ID: 999}); err == nil {
		t.Fatal("an unknown series is an error")
	}
}

func TestBacklogSearchesWantedEpisodesUnlessTheKindIsDisabled(t *testing.T) {
	e := newFileEnv(t)
	ctx := context.Background()
	check(t, os.Remove(e.seriesFile.Path))
	check(t, e.a.Files.Run(ctx))
	if _, ok := e.a.TVAuto.Index().Wanted(e.episode.ID); !ok {
		t.Fatal("the episode is wanted once its file is gone")
	}
	searched := func() bool {
		st, err := e.st.Searches().State(ctx, e.episode.Ref())
		check(t, err)
		return st.LastSearched != nil
	}
	if searched() {
		t.Fatal("searched before the backlog")
	}
	base := e.cfg.Load()
	disabled := *base // config values are replaced, never mutated in place
	disabled.MediaKinds = map[domain.MediaKind]domain.KindMode{domain.KindTV: domain.ModeDisabled}
	e.cfg.Store(&disabled)
	check(t, e.a.backlog(ctx))
	if searched() {
		t.Fatal("a disabled kind's backlog searched")
	}
	e.cfg.Store(base)
	check(t, e.a.backlog(ctx))
	if !searched() {
		t.Fatal("the backlog did not search the wanted episode")
	}
}

func TestBacklogLeavesEpisodesInTheQueueAlone(t *testing.T) {
	e := newFileEnv(t)
	ctx := context.Background()
	check(t, os.Remove(e.seriesFile.Path))
	check(t, e.a.Files.Run(ctx))
	ref := e.episode.Ref()
	_, _, err := e.st.Queue().CreateGrab(ctx, domain.Grab{Kind: domain.KindTV, ItemRefs: []domain.ItemRef{ref},
		Release: domain.Release{Title: "Show.S01-S03.720p.WEB-DL-GRP"}, Decision: domain.Decision{Quality: "WEBDL-720p"}},
		domain.Download{Kind: domain.KindTV, Title: "Show.S01-S03.720p.WEB-DL-GRP", State: domain.StateStalled,
			Links: []domain.DownloadLink{{Item: ref, Status: domain.LinkPending}}})
	check(t, err)
	if ids := e.a.backlogTV(ctx); slices.Contains(ids, e.episode.ID) {
		t.Fatalf("the backlog may pick an episode a stalled pack covers: %v", ids)
	}
	check(t, e.a.backlog(ctx))
	st, err := e.st.Searches().State(ctx, ref)
	check(t, err)
	if st.LastSearched != nil {
		t.Fatal("the backlog searched an episode a stalled pack covers")
	}
}
