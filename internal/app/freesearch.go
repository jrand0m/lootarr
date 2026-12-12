// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/freesearch"
)

// newFreeSearch wires free search over every configured indexer. It asks
// the indexers anew each time and leaves their stored answers alone; a
// result is grabbed for a movie, series or album through that kind's own
// grab path.
func (a *App) newFreeSearch() *freesearch.Service {
	st := a.d.Store
	return freesearch.New(freesearch.Deps{Configured: a.IndexerAdmin.List,
		Indexers: func() []automation.Indexer { return a.indexersWith(false) },
		Queries:  st.Searches(), Modes: domain.Modes(a.mode), Recent: st.RecentReleases(),
		Deciders: map[domain.MediaKind]freesearch.Decider{domain.KindMovie: a.Automation.DecideRelease,
			domain.KindTV: a.TVAuto.DecideRelease, domain.KindMusic: a.MusicAuto.DecideRelease},
		Library: freesearch.Shelves{Movies: st.Movies(), TV: st.TV(), Music: st.Music()}, Log: a.d.Log})
}
