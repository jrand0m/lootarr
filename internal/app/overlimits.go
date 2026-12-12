// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/overlimits"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/tv"
)

// OverLimitsJob runs the "replace files over my limits" rule once a day.
const OverLimitsJob = "library.overlimits"

// overLimitsRule is the rule wired to the library, the media kinds and the searches.
func (a *App) overLimitsRule() rules.Rule {
	lib := a.d.Store.Library()
	return overlimits.Rule(overlimits.Deps{Files: lib.Files, File: lib.File, Item: a.overLimitsItem, Mark: lib.MarkReplace,
		Search: a.overLimitsSearch})
}

// overLimitsItem finds a movie or an episode with the profile it uses.
func (a *App) overLimitsItem(ctx context.Context, ref domain.ItemRef) (overlimits.Item, bool) {
	if ref.Kind == domain.KindMovie {
		m, err := a.Movies.Get(ctx, ref.ID)
		return overlimits.Item{Title: m.Title, Profile: movies.ProfileOrDefault(m.ProfileKey)}, err == nil
	}
	tvs := a.d.Store.TV()
	e, ok, err := tvs.Episode(ctx, ref.ID)
	if err != nil || !ok {
		return overlimits.Item{}, false
	}
	s, ok, err := tvs.Series(ctx, e.SeriesID)
	return overlimits.Item{Title: s.Title + " " + e.Code(), Profile: tv.ProfileOrDefault(s.ProfileKey)}, ok && err == nil
}

// overLimitsSearch searches a chosen item in the background.
func (a *App) overLimitsSearch(ctx context.Context, ref domain.ItemRef) {
	if ref.Kind == domain.KindMovie {
		a.Automation.Request(ctx, ref.ID)
		return
	}
	go func() {
		_, err := a.TVAuto.SearchEpisode(context.WithoutCancel(ctx), ref.ID, domain.OriginAutomatic)
		a.warn("search an episode over its limits", err)
	}()
}

func (a *App) overLimitsJobs() []scheduler.Job {
	return []scheduler.Job{{Name: OverLimitsJob, Interval: 24 * time.Hour, Run: func(ctx context.Context) error {
		_, err := a.Rules.Run(ctx, overlimits.RuleID)
		return err
	}}}
}
