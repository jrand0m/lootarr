// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package tvauto is the TV side of automation: the wanted index over
// episodes, searches on add and on air, season-pack preference, the TV RSS
// sync, re-search after failures, interactive search and manual grabs. It
// reuses the kind-neutral pieces of the automation package.
package tvauto

import (
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/tv"
)

// WantedReason is the pure rule: the series and the episode are monitored,
// the episode has aired, and it is missing or below the profile's cutoff.
func WantedReason(s domain.Series, e domain.Episode, cur *decide.CurrentFile, now time.Time) automation.Reason {
	if !s.Monitored || !e.Monitored || !tv.IsAvailable(e, now) {
		return automation.ReasonNotWanted
	}
	if cur == nil {
		return automation.ReasonMissing
	}
	if p, ok := tv.ProfileByKey(s.ProfileKey); ok && automation.BelowCutoff(p, *cur) {
		return automation.ReasonCutoffUnmet
	}
	return automation.ReasonNotWanted
}

// Entry is one wanted episode.
type Entry struct {
	Episode   tv.EpisodeView         `json:"episode"`
	Series    tv.SeriesRef           `json:"series"`
	Reason    automation.Reason      `json:"reason"`
	Available bool                   `json:"available"`
	Current   *decide.CurrentFile    `json:"current,omitempty"`
	Search    *domain.SearchState    `json:"search,omitempty"` // set by the wanted lists, never stored
	Upgrade   *automation.UpgradeGap `json:"upgrade,omitempty"`
}

// Index is the in-memory wanted index: wanted episodes by id grouped by
// series, and every series by normalised title for RSS matching.
type Index struct {
	*automation.Grouped[Entry]
	mu     sync.RWMutex // series and byKey; taken before the episodes' lock
	series map[int64]domain.Series
	byKey  map[string][]int64 // title key → series ids
}

// NewIndex returns an empty index.
func NewIndex() *Index {
	return &Index{Grouped: automation.NewGrouped(func(e Entry) automation.Slot {
		return automation.Slot{Group: e.Series.ID, ID: e.Episode.ID, Reason: e.Reason}
	}), series: map[int64]domain.Series{}, byKey: map[string][]int64{}}
}

// PutSeries files a series and replaces its wanted episodes.
func (x *Index) PutSeries(s domain.Series, wanted []Entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.dropSeries(s.ID)
	x.series[s.ID] = s
	for _, k := range tv.IndexKeys(s) {
		x.byKey[k] = append(x.byKey[k], s.ID)
	}
	x.PutGroup(s.ID, wanted)
}

// PutEpisode files one episode (dropping it when not wanted).
func (x *Index) PutEpisode(e Entry) { x.Put(e) }

// RemoveSeries drops a series and its episodes.
func (x *Index) RemoveSeries(id int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.dropSeries(id)
	x.RemoveGroup(id)
}

func (x *Index) dropSeries(id int64) {
	s, ok := x.series[id]
	if !ok {
		return
	}
	delete(x.series, id)
	automation.Unkey(x.byKey, tv.IndexKeys(s), id)
}

// Match returns the series a parsed release names.
func (x *Index) Match(p parse.ParsedRelease) []domain.Series {
	x.mu.RLock()
	defer x.mu.RUnlock()
	seen := map[int64]bool{}
	var out []domain.Series
	for _, t := range p.Titles {
		for _, id := range x.byKey[movies.Normalize(t)] {
			if s := x.series[id]; !seen[id] && tv.Matches(s, p) {
				seen[id] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// SeriesWanted lists the wanted episodes of a series, by id.
func (x *Index) SeriesWanted(seriesID int64) []int64 { return x.Of(seriesID) }
