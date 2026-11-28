package app

import (
	"context"

	"github.com/jrand0m/corsarr/internal/domain"
	"github.com/jrand0m/corsarr/internal/profiles"
)

// newProfiles builds the custom format and profile service and puts the
// catalog in force before any module decides.
func (a *App) newProfiles(ctx context.Context) error {
	a.Profiles = profiles.New(profiles.Deps{Repo: a.d.Store.Quality(), Config: a.d.Config, Pub: a.d.Bus, Log: a.d.Log,
		ModuleName: a.moduleName, Prefs: a.d.Store.Settings()})
	return a.Profiles.Load(ctx)
}

// defaultProfile is the profile key new items of a kind get when none is
// chosen.
func (a *App) defaultProfile(k domain.MediaKind) func() string {
	return func() string { return a.Profiles.DefaultKey(context.Background(), k) }
}
