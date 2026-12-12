// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"net/http"
	"sync"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
)

// UpgradeGap is what an item below its cutoff has and what it works towards.
type UpgradeGap struct {
	CurrentQuality decide.QualityID `json:"currentQuality"`
	CurrentScore   int              `json:"currentScore"`
	CutoffQuality  decide.QualityID `json:"cutoffQuality"`
	CutoffScore    int              `json:"cutoffScore"`
}

// GapOf is the upgrade gap of an item wanted for reason: set only when it
// is below the cutoff and has a file (pure).
func GapOf(p decide.QualityProfile, cur *decide.CurrentFile, r Reason) *UpgradeGap {
	if r != ReasonCutoffUnmet || cur == nil {
		return nil
	}
	spec := p.Spec()
	return &UpgradeGap{CurrentQuality: cur.Quality, CurrentScore: cur.FormatScore, CutoffQuality: spec.Cutoff, CutoffScore: spec.CutoffFormatScore}
}

// LockedCount counts the entries of a wanted index map with reason r under
// its read lock.
func LockedCount[V any](mu *sync.RWMutex, m map[int64]V, reasonOf func(V) Reason, r Reason) int {
	mu.RLock()
	defer mu.RUnlock()
	n := 0
	for _, v := range m {
		if reasonOf(v) == r {
			n++
		}
	}
	return n
}

// Count is the number of wanted movies with reason r.
func (x *Index) Count(r Reason) int {
	return LockedCount(&x.mu, x.byID, func(e Entry) Reason { return e.Reason }, r)
}

// WantedPage serves one cursor page of a kind's wanted index.
type WantedPage[E any] struct {
	Kind   domain.MediaKind
	States StateLister // nil = search states are not kept
	Page   func(r Reason, cursor int64, limit int) ([]E, int64)
	// Fill completes an entry with what the response adds to the index
	// (its search state, artwork).
	Fill func(e *E, states map[int64]domain.SearchState)
}

// Mount registers the kind's missing and cutoff-unmet lists at
// /api/v1/wanted/missing<suffix> and /api/v1/wanted/cutoff<suffix>.
func (p WantedPage[E]) Mount(m api.Mounter, suffix string) {
	m.Handle("GET /api/v1/wanted/missing"+suffix, p.Handler(ReasonMissing))
	m.Handle("GET /api/v1/wanted/cutoff"+suffix, p.Handler(ReasonCutoffUnmet))
}

// Handler answers the page of entries wanted for reason r, reading the
// kind's search states once per page.
func (p WantedPage[E]) Handler(r Reason) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		cursor, limit, ok := api.Page(w, req)
		if !ok {
			return
		}
		states, err := readStates(req.Context(), p.States, p.Kind)
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
			return
		}
		items, next := p.Page(r, cursor, limit)
		for i := range items {
			p.Fill(&items[i], states)
		}
		api.WritePage(w, items, next)
	}
}

func readStates(ctx context.Context, st StateLister, kind domain.MediaKind) (map[int64]domain.SearchState, error) {
	if st == nil {
		return nil, nil
	}
	return st.States(ctx, kind)
}

// StateOf is the stored search state of an item that was ever searched.
func StateOf(states map[int64]domain.SearchState, id int64) *domain.SearchState {
	if st, ok := states[id]; ok && st.LastSearched != nil {
		return &st
	}
	return nil
}

// wantedPage serves the movie lists.
func (s *Service) wantedPage() WantedPage[Entry] {
	return WantedPage[Entry]{Kind: domain.KindMovie, States: s.d.Searches, Page: s.index.Page,
		Fill: func(e *Entry, states map[int64]domain.SearchState) { e.Search = StateOf(states, e.Movie.ID) }}
}

// gapOf is a movie's upgrade gap under its own profile.
func gapOf(m domain.Movie, cur *decide.CurrentFile, r Reason) *UpgradeGap {
	p, _ := movies.ProfileByKey(m.ProfileKey)
	return GapOf(p, cur, r)
}
