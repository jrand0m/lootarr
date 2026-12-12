// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/calendar"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/wanted"
)

// mountWanted registers the wanted summary, the calendar read and the
// calendar feed.
func (a *App) mountWanted(m api.Mounter) {
	modes := domain.Modes(a.mode)
	wanted.Deps{Movies: a.Automation.Index(), TV: a.TVAuto.Index(), Music: a.MusicAuto.Index(), Modes: modes}.Mount(m)
	cal := calendar.Deps{TV: a.TV, Movies: a.d.Store.Movies(), Queue: a.d.Store.Queue(), Modes: modes, Now: time.Now}
	cal.Mount(m)
	if fm, ok := m.(api.FeedMounter); ok {
		cal.MountFeed(fm)
	}
}
