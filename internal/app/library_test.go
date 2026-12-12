// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/librarian"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func scanJob(t *testing.T, f *fedApp) domain.JobState {
	t.Helper()
	for _, j := range f.jobs.List() {
		if j.Name == librarian.ScanJob {
			return j
		}
	}
	t.Fatalf("job %s not registered", librarian.ScanJob)
	return domain.JobState{}
}

// libraryApp runs the app over a movie root folder holding one file no item holds.
func libraryApp(t *testing.T, every time.Duration) (*fedApp, string) {
	t.Helper()
	root := t.TempDir()
	cfg := federationConfig(root, false)
	cfg.Import = config.Import{ScanInterval: every}
	path := filepath.Join(root, "Dockside (2026)", "Dockside.2026.1080p.mkv")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return startFedApp(t, cfg), path
}

func TestLibraryScanRunsOnItsConfiguredSchedule(t *testing.T) {
	f, _ := libraryApp(t, 12*time.Hour)
	if j := scanJob(t, f); !j.Heavy || !j.Enabled || j.Interval != 12*time.Hour {
		t.Fatalf("scan job: %+v", j)
	}
	f.reconfigure(func(c *config.Config) { c.Import.ScanInterval = 6 * time.Hour })
	if j := scanJob(t, f); !j.Enabled || j.Interval != 6*time.Hour {
		t.Fatalf("a new interval applies live: %+v", j)
	}
	f.reconfigure(func(c *config.Config) { c.Import.ScanInterval = time.Hour })
	if j := scanJob(t, f); !j.Enabled || j.Interval != time.Hour {
		t.Fatalf("the shortest interval schedules the scan: %+v", j)
	}
	f.reconfigure(func(c *config.Config) { c.Import.ScanInterval = 0 })
	if j := scanJob(t, f); j.Enabled || j.Interval != time.Hour {
		t.Fatalf("0 turns the schedule off: %+v", j)
	}
	f.reconfigure(func(c *config.Config) { c.Import.ScanInterval = 12 * time.Hour })
	if j := scanJob(t, f); !j.Enabled || j.Interval != 12*time.Hour {
		t.Fatalf("a schedule again turns it back on: %+v", j)
	}
}

func TestScanNowListsUntrackedFilesWhileTheScheduleIsOff(t *testing.T) {
	f, path := libraryApp(t, 0)
	if j := scanJob(t, f); j.Enabled {
		t.Fatalf("0 turns the schedule off: %+v", j)
	}
	rec := f.bus.Subscribe(16, func(et domain.EventType) bool { return et == domain.EvLibraryScanned })
	defer rec.Close()
	if code, body := testkit.Do(t, f.srv, "GET", "/api/v1/library/unmapped/summary", ""); code != 200 || !strings.Contains(body, `"lastScan":null`) {
		t.Fatalf("summary before a scan: %d %s", code, body)
	}
	if err := f.jobs.RunNow(librarian.ScanJob); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ev, err := rec.Next(ctx)
	if err != nil || ev.Actor != "automation" {
		t.Fatalf("the scan reports in history: %+v %v", ev, err)
	}
	if !strings.Contains(f.logs.String(), "library scanned") {
		t.Fatal("the scan logs a line")
	}
	testkit.Eventually(t, 5*time.Second, "the summary shows the last scan", func() bool {
		_, body := testkit.Do(t, f.srv, "GET", "/api/v1/library/unmapped/summary", "")
		return strings.Contains(body, `"lastScan":{`)
	})
	code, body := testkit.Do(t, f.srv, "GET", "/api/v1/library/unmapped", "")
	if code != 200 || !strings.Contains(body, filepath.ToSlash(filepath.Base(path))) {
		t.Fatalf("the untracked file is listed: %d %s", code, body)
	}
	if code, _ := testkit.Do(t, f.srv, "GET", "/api/v1/library/recycle/summary", ""); code != 200 {
		t.Fatalf("the recycle area answers: %d", code)
	}
}

func TestImportedFilesLeaveTheUnmappedList(t *testing.T) {
	f, path := libraryApp(t, 0)
	ctx := context.Background()
	if err := f.a.Librarian.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		s, err := f.a.Librarian.Summary(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return s.Count
	}
	if n := count(); n != 1 {
		t.Fatalf("listed: %d", n)
	}
	_, _ = f.bus.Publish(domain.Event{Type: domain.EvImportCompleted, Actor: "user", Data: domain.ImportEventData{
		Outcome: domain.ImportOutcome{Items: []domain.ImportItem{{NewPaths: []string{path}, Placement: domain.PlacementInPlace}}}}})
	testkit.Eventually(t, 5*time.Second, "the imported file leaves the list", func() bool { return count() == 0 })
}

func TestRecyclePurgeJobLogsItsRun(t *testing.T) {
	f, _ := libraryApp(t, 0)
	if err := f.jobs.RunNow(PurgeJob); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 10*time.Second, "the purge job logs its run", func() bool {
		return strings.Contains(f.logs.String(), "recycle purge ran")
	})
}

func TestCatalogReadsMoviesSeriesAndAlbums(t *testing.T) {
	f, _ := libraryApp(t, 0)
	ctx, st := context.Background(), f.a.d.Store
	if _, _, err := st.Movies().Add(ctx, domain.Movie{TMDBID: 7, Title: "Dockside", Year: 2026, MinAvailability: domain.AvailReleased, ProfileKey: "any", RootFolder: "/m", Path: "/m/Dockside (2026)"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.TV().AddSeries(ctx, domain.Series{TMDBID: 1, Title: "Show", RootFolder: "/tv", Path: "/tv/Show", ProfileKey: "any",
		Type: domain.SeriesStandard, MonitorNew: domain.MonitorNewAll, Tags: []string{}}, nil, []domain.Episode{{Season: 1, Number: 2}}); err != nil {
		t.Fatal(err)
	}
	ar, _, err := st.Music().AddArtist(ctx, domain.Artist{MBID: "m", Name: "Band", RootFolder: "/music", Path: "/music/Band",
		ProfileKey: "standard", MetadataProfile: "standard", MonitorNew: domain.MonitorNewItemsAll, Tags: []string{}}, []domain.Album{{MBID: "g", Title: "Record"}})
	if err != nil {
		t.Fatal(err)
	}
	albums, _ := st.Music().Albums(ctx, ar.ID)
	if err := st.Music().SetEdition(ctx, albums[0], []domain.Track{{Medium: 1, Number: 1, Title: "One"}, {Medium: 1, Number: 2, Title: "Two"}}); err != nil {
		t.Fatal(err)
	}
	c, err := f.a.catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Movies) != 1 || c.Movies[0].Title != "Dockside" {
		t.Fatalf("movies: %+v", c.Movies)
	}
	if len(c.Series) != 1 || len(c.Series[0].Episodes) != 1 || c.Series[0].Episodes[0].Number != 2 {
		t.Fatalf("series: %+v", c.Series)
	}
	if len(c.Albums) != 1 || c.Albums[0].Path != filepath.Join("/music/Band", "Record") || len(c.Albums[0].Tracks) != 2 || c.Albums[0].Artist.Name != "Band" {
		t.Fatalf("albums: %+v", c.Albums)
	}
}

func TestDownloadPathsAreTheUnimportedDownloads(t *testing.T) {
	f, _ := libraryApp(t, 0)
	ctx, q := context.Background(), f.a.d.Store.Queue()
	add := func(hash string, state domain.DownloadState, content string) {
		t.Helper()
		ref := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
		_, d, err := q.CreateGrab(ctx, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{ref}, Downloader: "a", DownloadID: hash},
			domain.Download{Downloader: "a", DownloadID: hash, Kind: domain.KindMovie, State: state, Protocol: domain.ProtoTorrent, AddedAt: time.Now(),
				Links: []domain.DownloadLink{{Item: ref, Status: domain.LinkPending}}})
		if err != nil {
			t.Fatal(err)
		}
		d.ContentPath = content
		if err := q.Save(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	add("a1", domain.StateDownloading, "/dl/One")
	add("a2", domain.StateImportBlocked, "/dl/Two")
	add("a3", domain.StateImported, "/dl/Three")
	paths, err := f.a.downloadPaths(ctx)
	slices.Sort(paths)
	if err != nil || !slices.Equal(paths, []string{"/dl/One", "/dl/Two"}) {
		t.Fatalf("content paths of downloads not imported yet: %v %v", paths, err)
	}
}
