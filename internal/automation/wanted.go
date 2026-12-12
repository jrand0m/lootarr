// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Reason is why an item is wanted.
type Reason string

const (
	ReasonMissing     Reason = "missing"
	ReasonCutoffUnmet Reason = "cutoff_unmet"
	ReasonNotWanted   Reason = ""
)

// Entry is one item in the wanted index.
type Entry struct {
	Movie     domain.Movie        `json:"movie"`
	Reason    Reason              `json:"reason"`
	Current   *decide.CurrentFile `json:"current,omitempty"`
	Available bool                `json:"available"`
	Search    *domain.SearchState `json:"search,omitempty"` // last searched, next eligible, last result
	Upgrade   *UpgradeGap         `json:"upgrade,omitempty"`
}

// WantedReason is the pure rule: monitored, available, and missing or
// below the profile's cutoff.
func WantedReason(m domain.Movie, cur *decide.CurrentFile, now time.Time) Reason {
	if !m.Monitored || !movies.IsAvailable(m, now) {
		return ReasonNotWanted
	}
	if cur == nil {
		return ReasonMissing
	}
	p, ok := movies.ProfileByKey(m.ProfileKey)
	if ok && belowCutoff(p, *cur) {
		return ReasonCutoffUnmet
	}
	return ReasonNotWanted
}

// belowCutoff reports whether a file still has an upgrade to wait for: the
// profile upgrades, and the owner chose to replace the file, or the file's
// quality is below the profile, ranks below the cutoff or scores below the
// cutoff score. A file above the profile (4K under a 1080p profile) waits
// for nothing unless chosen.
func belowCutoff(p decide.QualityProfile, cur decide.CurrentFile) bool {
	spec := p.Spec()
	if !spec.Upgrades {
		return false
	}
	if cur.Replace {
		return true
	}
	if p.Beyond(cur.Quality) {
		return false
	}
	cutRank, _ := p.Rank(spec.Cutoff)
	rank, ok := p.Rank(cur.Quality)
	return !ok || rank < cutRank || cur.FormatScore < spec.CutoffFormatScore
}

// Index is the one in-memory wanted index, keyed by movie
// id and by normalised title for RSS matching.
type Index struct {
	mu    sync.RWMutex
	byID  map[int64]Entry
	byKey map[string][]int64
}

// NewIndex returns an empty index.
func NewIndex() *Index { return &Index{byID: map[int64]Entry{}, byKey: map[string][]int64{}} }

// Put files a movie (wanted or not) under its id and title keys.
func (x *Index) Put(e Entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.drop(e.Movie.ID)
	if e.Reason == ReasonNotWanted {
		return
	}
	x.byID[e.Movie.ID] = e
	for _, k := range movies.IndexKeys(e.Movie) {
		x.byKey[k] = append(x.byKey[k], e.Movie.ID)
	}
}

// Remove drops a movie.
func (x *Index) Remove(id int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.drop(id)
}

func (x *Index) drop(id int64) {
	e, ok := x.byID[id]
	if !ok {
		return
	}
	delete(x.byID, id)
	Unkey(x.byKey, movies.IndexKeys(e.Movie), id)
}

// Unkey drops id from the title keys it is filed under; a key left with no
// id goes.
func Unkey(byKey map[string][]int64, keys []string, id int64) {
	for _, k := range keys {
		byKey[k] = without(byKey[k], id)
		if len(byKey[k]) == 0 {
			delete(byKey, k)
		}
	}
}

func without(ids []int64, id int64) []int64 {
	out := ids[:0]
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

// Get returns a wanted entry.
func (x *Index) Get(id int64) (Entry, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	e, ok := x.byID[id]
	return e, ok
}

// Match returns the wanted movies a parsed release names (title key, year ±1).
func (x *Index) Match(p parse.ParsedRelease) []Entry {
	x.mu.RLock()
	defer x.mu.RUnlock()
	seen := map[int64]bool{}
	var out []Entry
	for _, t := range p.Titles {
		for _, id := range x.byKey[movies.Normalize(t)] {
			if e := x.byID[id]; !seen[id] && movies.Matches(e.Movie, p) {
				seen[id] = true
				out = append(out, e)
			}
		}
	}
	return out
}

// Page lists wanted entries of one reason by ascending movie id after cursor.
func (x *Index) Page(reason Reason, cursor int64, limit int) ([]Entry, int64) {
	return lockedPage(&x.mu, x.byID, func(e Entry) bool { return e.Reason == reason }, cursor, limit)
}

// IDs lists the wanted movie ids.
func (x *Index) IDs() []int64 { return LockedIDs(&x.mu, x.byID) }

// LockedIDs lists the ids of a wanted index map under its read lock.
func LockedIDs[V any](mu *sync.RWMutex, m map[int64]V) []int64 {
	mu.RLock()
	defer mu.RUnlock()
	return slices.Collect(maps.Keys(m))
}

// Len is the number of wanted items.
func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.byID)
}

// entry derives a movie's index entry from its current file.
func (s *Service) entry(ctx context.Context, m domain.Movie) Entry {
	var cur *decide.CurrentFile
	if m.FileID != 0 {
		if f, ok, err := s.d.Files.File(ctx, m.FileID); err == nil && ok {
			c := decide.CurrentOf(f)
			cur = &c
		}
	}
	now := s.d.Now()
	r := WantedReason(m, cur, now)
	return Entry{Movie: m, Current: cur, Available: movies.IsAvailable(m, now), Reason: r, Upgrade: gapOf(m, cur, r)}
}

// Rebuild fills the index from every movie (start-up).
func (s *Service) Rebuild(ctx context.Context) error {
	return s.d.Movies.Each(ctx, func(m domain.Movie) error {
		s.index.Put(s.entry(ctx, m))
		return nil
	})
}

// refresh re-derives one movie's entry (or drops it when gone).
func (s *Service) refresh(ctx context.Context, id int64) {
	m, err := s.d.Movies.Get(ctx, id)
	if err != nil {
		s.index.Remove(id)
		return
	}
	s.index.Put(s.entry(ctx, m))
}
