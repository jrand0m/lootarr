package app

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/filecheck"
)

// The library-file check: tracked files gone from disk are released so their
// items are wanted again.

func (a *App) newFileCheck() *filecheck.Checker {
	return filecheck.New(filecheck.Deps{Roots: a.rootPaths, Files: a.d.Store.Library(), Pub: a.d.Bus, Health: a.d.Health,
		Active: domain.Modes(a.mode).Active, OnReleased: a.rebuildWanted, Log: a.d.Log})
}

func (a *App) rootPaths() []string {
	var out []string
	for _, r := range a.roots() {
		out = append(out, r.Path)
	}
	return out
}

// rebuildWanted re-derives the wanted indexes after files were released: a
// burst of file.deleted events may overflow the subscribers' buffers.
func (a *App) rebuildWanted(ctx context.Context) {
	err := errors.Join(a.Automation.Rebuild(ctx), a.TVAuto.Rebuild(ctx), a.MusicAuto.Rebuild(ctx))
	if err != nil {
		a.d.Log.Warn("rebuild wanted indexes", "err", err)
	}
}

// checkItemFiles checks the files of one item before rescan_item refreshes
// it: every movie file for movies, else the series or artist folder.
func (a *App) checkItemFiles(ctx context.Context, ref domain.ItemRef) error {
	dirs, err := a.itemFolders(ctx, ref)
	for _, dir := range dirs {
		if dir == "" {
			continue // an empty folder would mean the whole library
		}
		_, ferr := a.Files.Folder(ctx, dir)
		err = errors.Join(err, ferr)
	}
	return err
}

func (a *App) itemFolders(ctx context.Context, ref domain.ItemRef) ([]string, error) {
	switch ref.Kind {
	case domain.KindMovie:
		return a.movieRoots(), nil
	case domain.KindTV:
		s, err := a.TV.Series(ctx, ref.ID)
		return []string{s.Path}, err
	case domain.KindMusic:
		ar, err := a.Music.Artist(ctx, ref.ID)
		return []string{ar.Path}, err
	}
	return nil, nil
}

// backlog runs the backlog search of every kind, each within its own budget.
func (a *App) backlog(ctx context.Context) error {
	return errors.Join(a.Automation.Backlog(ctx), a.TVAuto.Backlog(ctx), a.MusicAuto.Backlog(ctx))
}
