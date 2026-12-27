// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/filecheck"
	"github.com/jrand0m/lootarr/internal/librarian"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// The unmapped files: a scan of the root folders lists the media files no
// item holds, and the user adopts them in place or ignores them.

// defaultScanInterval is the scan schedule when the config sets none.
const defaultScanInterval = 12 * time.Hour

func (a *App) newLibrarian() *librarian.Service {
	st := a.d.Store
	return librarian.New(librarian.Deps{Entries: st.Unmapped(), Tracked: st.Library().EachPath, Roots: a.libraryRoots,
		Catalog: a.catalog, Downloads: a.downloadPaths, Importer: a.Importer, Pub: a.d.Bus, Job: a.scanState, Probe: a.probeRoot, Log: a.d.Log})
}

// probeRoot says whether a root folder may be read now: its storage is not
// waited for, and it lists something.
func (a *App) probeRoot(root string) error {
	if err := a.Storage.Away("", root); err != nil {
		return err
	}
	return filecheck.ProbeRoot(root)
}

func (a *App) libraryRoots() []librarian.Root {
	var out []librarian.Root
	for _, r := range a.roots() {
		out = append(out, librarian.Root{Path: r.Path, Kind: r.Kind})
	}
	return out
}

// catalog reads the library the suggestions are made from.
func (a *App) catalog(ctx context.Context) (unmapped.Catalog, error) {
	var c unmapped.Catalog
	st := a.d.Store
	err := st.Movies().Each(ctx, func(m domain.Movie) error { c.Movies = append(c.Movies, m); return nil })
	if err == nil {
		err = st.TV().EachSeries(ctx, func(s domain.Series) error {
			eps, err := st.TV().Episodes(ctx, s.ID)
			c.Series = append(c.Series, unmapped.SeriesItem{Series: s, Episodes: eps})
			return err
		})
	}
	if err == nil {
		err = st.Music().EachArtist(ctx, func(ar domain.Artist) error { return a.addAlbums(ctx, &c, ar) })
	}
	return c, err
}

// addAlbums adds an artist's albums with their folders and tracks.
func (a *App) addAlbums(ctx context.Context, c *unmapped.Catalog, ar domain.Artist) error {
	albums, err := a.d.Store.Music().Albums(ctx, ar.ID)
	sch := a.naming(domain.KindMusic)
	for _, al := range albums {
		tracks, terr := a.d.Store.Music().Tracks(ctx, al.ID)
		if terr != nil {
			return terr
		}
		c.Albums = append(c.Albums, unmapped.AlbumItem{Artist: ar, Album: al, Path: music.AlbumPath(ar, al, sch), Tracks: tracks})
	}
	return err
}

// downloadPaths are the content paths of downloads not imported yet: the
// scan leaves them alone while they are being written.
func (a *App) downloadPaths(ctx context.Context) ([]string, error) {
	list, err := a.d.Store.Queue().Downloads(ctx, domain.StateQueued, domain.StateDownloading, domain.StateStalled,
		domain.StateCompleted, domain.StateImportPending, domain.StateImporting, domain.StateImportBlocked)
	out := make([]string, 0, len(list))
	for _, d := range list {
		out = append(out, d.ContentPath)
	}
	return out, err
}

func (a *App) scanState() (domain.JobState, bool) {
	for _, j := range a.d.Jobs.List() {
		if j.Name == librarian.ScanJob {
			return j, true
		}
	}
	return domain.JobState{}, false
}

func (a *App) libraryJobs() []scheduler.Job {
	return []scheduler.Job{{Name: librarian.ScanJob, Interval: defaultScanInterval, Heavy: true, Run: a.Librarian.Scan}}
}

// applyScan follows import.scanInterval when it differs from the job's
// schedule: 0 turns the schedule off, and Scan now still runs the job.
func (a *App) applyScan(cfg *config.Config) {
	every := cfg.Import.ScanInterval
	on := every >= time.Hour // the config takes 0 (no schedule) or at least an hour
	j, _ := a.scanState()
	if on && every != j.Interval {
		a.warn("set the library scan interval", a.d.Jobs.SetInterval(librarian.ScanJob, every))
	}
	if j.Enabled != on {
		a.warn("turn the library scan schedule on or off", a.d.Jobs.SetEnabled(librarian.ScanJob, on))
	}
}
