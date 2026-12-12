// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"slices"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
)

// Roster is which chosen indexers a free search asks and which it skips
// before asking anyone. Every chosen indexer is in exactly one of Ask and
// Done; indexers left out of the choice are in neither.
type Roster struct {
	Ask   []automation.Indexer
	Done  []Outcome // final: skipped with a reason
	names map[domain.ObjectKey]string
}

// NewRoster compares the configured indexers with the usable ones (running
// and not blocked by health). chosen empty means every indexer. A usable
// indexer that is not configured as an indexer (a source) is asked too.
func NewRoster(configured []indexers.Row, usable []automation.Indexer, chosen []domain.ObjectKey) Roster {
	in := func(k domain.ObjectKey) bool { return len(chosen) == 0 || slices.Contains(chosen, k) }
	r := Roster{names: map[domain.ObjectKey]string{}}
	ready := map[domain.ObjectKey]bool{}
	for _, ix := range usable {
		ready[ix.Key] = true
	}
	for _, row := range configured {
		if !in(row.Key) {
			continue
		}
		r.names[row.Key] = row.Name
		if o, skip := skipped(row, ready[row.Key]); skip {
			r.Done = append(r.Done, o)
		}
	}
	for _, ix := range usable {
		if in(ix.Key) {
			r.Ask = append(r.Ask, ix)
		}
	}
	return r
}

// skipped is a configured indexer's outcome when it cannot be asked.
func skipped(row indexers.Row, ready bool) (Outcome, bool) {
	o := Outcome{Source: row.Key, Name: row.Name, State: StateSkipped, Final: true}
	switch {
	case !row.Enabled:
		o.Reason = ReasonDisabled
	case !ready:
		o.Reason = ReasonUnavailable
		if row.Health != nil {
			o.Message = row.Health.LastErrorMessage
		}
	default:
		return Outcome{}, false
	}
	return o, true
}

// Name is an indexer's display name (its key when it has none).
func (r Roster) Name(k domain.ObjectKey) string {
	if n := r.names[k]; n != "" {
		return n
	}
	return string(k)
}

// Len is how many indexers the search covers, asked or skipped.
func (r Roster) Len() int { return len(r.Ask) + len(r.Done) }
