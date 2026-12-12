// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package wanted answers the cross-kind view of the wanted lists: how many
// items each enabled kind misses or holds below cutoff, its mode, and the
// backlog budget that searches them.
package wanted

import (
	"net/http"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Counter counts a kind's wanted items with a reason (the wanted indexes).
type Counter interface {
	Count(r automation.Reason) int
}

// Deps are the wanted indexes and the kind modes.
type Deps struct {
	Movies, TV, Music Counter
	Modes             domain.Modes
}

// Backlog is the backlog search budget: items per run and the run interval.
type Backlog struct {
	PerRun          int `json:"perRun"`
	IntervalSeconds int `json:"intervalSeconds"`
}

// KindCount is one enabled kind's wanted counts and mode.
type KindCount struct {
	Kind        domain.MediaKind `json:"kind"`
	Mode        domain.KindMode  `json:"mode"`
	Missing     int              `json:"missing"`
	CutoffUnmet int              `json:"cutoffUnmet"`
}

// Summary is the answer of the summary read.
type Summary struct {
	Backlog Backlog     `json:"backlog"`
	Kinds   []KindCount `json:"kinds"`
}

// Summary counts the enabled kinds in the order movie, TV, music.
func (d Deps) Summary() Summary {
	out := Summary{Backlog: Backlog{PerRun: automation.BacklogBudget, IntervalSeconds: int(automation.BacklogInterval.Seconds())},
		Kinds: []KindCount{}}
	for _, k := range []struct {
		kind domain.MediaKind
		c    Counter
	}{{domain.KindMovie, d.Movies}, {domain.KindTV, d.TV}, {domain.KindMusic, d.Music}} {
		if mode := d.Modes.Of(k.kind); mode != domain.ModeDisabled {
			out.Kinds = append(out.Kinds, KindCount{Kind: k.kind, Mode: mode, Missing: k.c.Count(automation.ReasonMissing),
				CutoffUnmet: k.c.Count(automation.ReasonCutoffUnmet)})
		}
	}
	return out
}

// Mount registers the summary read.
func (d Deps) Mount(m api.Mounter) {
	m.Handle("GET /api/v1/wanted/summary", func(w http.ResponseWriter, _ *http.Request) { api.WriteJSON(w, http.StatusOK, d.Summary()) })
}
