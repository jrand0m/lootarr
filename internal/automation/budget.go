// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// Backlog search: an hourly job searches wanted items that are due, least
// recently searched first, within a global budget per run.
const (
	BacklogJob      = "automation.backlog"
	BacklogInterval = time.Hour
	BacklogBudget   = 30 // item searches per hour
	// RetryBase is the wait after a search that grabbed nothing; it doubles
	// with every further miss up to RetryMax.
	RetryBase = 6 * time.Hour
	RetryMax  = 7 * 24 * time.Hour
	// QueryLogKeep is how long the per-indexer query log is kept (the longest limit window).
	QueryLogKeep = 24 * time.Hour
)

// NextEligible is when an item searched at `at` may be searched again
// automatically: RetryBase after a grab, else doubling per miss up to RetryMax.
func NextEligible(at time.Time, misses int) time.Time {
	if misses <= 1 {
		return at.Add(RetryBase)
	}
	return at.Add(min(RetryBase<<min(misses-1, 10), RetryMax))
}

// Due picks up to budget wanted items that are eligible at now, never
// searched first, then least recently searched; ties by id (pure).
func Due(wanted []int64, states map[int64]domain.SearchState, now time.Time, budget int) []int64 {
	var due []int64
	for _, id := range wanted {
		st := states[id]
		if st.NextEligible == nil || !st.NextEligible.After(now) {
			due = append(due, id)
		}
	}
	last := func(id int64) int64 {
		if st := states[id]; st.LastSearched != nil {
			return st.LastSearched.UnixMilli()
		}
		return -1
	}
	sort.Slice(due, func(i, j int) bool {
		a, b := last(due[i]), last(due[j])
		return a < b || (a == b && due[i] < due[j])
	})
	return due[:min(len(due), budget)]
}

// DueOf picks the wanted ids of a kind that the backlog searches now: Due
// over the kind's stored search states, within BacklogBudget.
func DueOf(ctx context.Context, st StateLister, kind domain.MediaKind, wanted []int64, now time.Time) ([]int64, error) {
	states, err := st.States(ctx, kind)
	if err != nil {
		return nil, err
	}
	return Due(wanted, states, now, BacklogBudget), nil
}

// SearchDue searches the due wanted ids of a kind with search (the TV and
// music backlogs); the states are read even when nothing is wanted.
func SearchDue(ctx context.Context, st StateLister, kind domain.MediaKind, wanted []int64, now time.Time,
	search func(context.Context, []int64)) error {
	due, err := DueOf(ctx, st, kind, wanted, now)
	search(ctx, due)
	return err
}

// Limit is an indexer's query limit: at most Queries per Per (0 = none).
type Limit struct {
	Queries int
	Per     time.Duration
}

// ParseLimit reads an indexer's queryLimit/queryLimitPer settings.
func ParseLimit(queries int, per string) Limit {
	if per == "hour" {
		return Limit{Queries: queries, Per: time.Hour}
	}
	return Limit{Queries: queries, Per: 24 * time.Hour}
}

// LimitError says an indexer was skipped because its query limit is used up.
type LimitError struct {
	Indexer domain.ObjectKey
	Resets  time.Time
}

func (e LimitError) Error() string {
	return fmt.Sprintf("query limit reached, resets at %s", e.Resets.UTC().Format(time.RFC3339))
}

// Searches persists search state and the query log (store.Searches).
type Searches interface {
	SaveState(ctx context.Context, st domain.SearchState) error
	State(ctx context.Context, item domain.ItemRef) (domain.SearchState, error)
	States(ctx context.Context, kind domain.MediaKind) (map[int64]domain.SearchState, error)
	RecordQuery(ctx context.Context, indexer domain.ObjectKey, at time.Time) error
	Queries(ctx context.Context, indexer domain.ObjectKey, since time.Time) (int, time.Time, error)
	PruneQueries(ctx context.Context, before time.Time) error
}

// QueryLog is the per-indexer query log a query-limit check reads and writes.
type QueryLog interface {
	RecordQuery(ctx context.Context, indexer domain.ObjectKey, at time.Time) error
	Queries(ctx context.Context, indexer domain.ObjectKey, since time.Time) (int, time.Time, error)
}

// QueryLimit returns the check every search runs before asking an indexer:
// an indexer whose query limit is used up is refused with a LimitError
// naming when the window frees up; otherwise the query is recorded.
func QueryLimit(log QueryLog, now func() time.Time) func(context.Context, Indexer) error {
	return func(ctx context.Context, ix Indexer) error {
		at := now()
		if ix.Limit.Queries > 0 {
			n, oldest, err := log.Queries(ctx, ix.Key, at.Add(-ix.Limit.Per))
			if err != nil {
				return err
			}
			if n >= ix.Limit.Queries {
				return LimitError{Indexer: ix.Key, Resets: oldest.Add(ix.Limit.Per)}
			}
		}
		return log.RecordQuery(ctx, ix.Key, at)
	}
}

// allow checks an indexer's limit and, when there is room, logs the query.
func (s *Service) allow(ctx context.Context, ix Indexer) error {
	return QueryLimit(s.d.Searches, s.d.Now)(ctx, ix)
}

// record stores the result of one search for the movie.
func (s *Service) record(ctx context.Context, m domain.Movie, res domain.SearchEventData) {
	s.warn("save search state", RecordSearch(ctx, s.d.Searches, m.Ref(), s.d.Now().UTC(), res), "movie", m.ID)
}

// Request queues an automatic search for a movie (on add, on availability,
// backlog). Searches run one at a time in the background; a movie already
// waiting is not queued twice.
func (s *Service) Request(ctx context.Context, movieID int64) { s.request(ctx, movieID, false) }

// RequestFresh is Request for a search that must ask the indexers anew
// instead of using kept answers (after a failed download).
func (s *Service) RequestFresh(ctx context.Context, movieID int64) { s.request(ctx, movieID, true) }

func (s *Service) request(ctx context.Context, movieID int64, fresh bool) {
	s.queue.add(ctx, movieID, fresh, func(ctx context.Context, id int64, fresh bool) {
		_, err := s.Search(nice.WithFresh(ctx, fresh), id, domain.OriginAutomatic)
		s.warn("search", err, "movie", id)
	})
}

// Wait blocks until the search queue is empty (shutdown and tests).
func (s *Service) Wait() { s.queue.wait() }

// Backlog queues the wanted movies that are due, within the budget, and
// prunes the query log.
func (s *Service) Backlog(ctx context.Context) error {
	if s.searchable() != nil {
		return nil
	}
	ids := s.index.IDs()
	states, err := s.d.Searches.States(ctx, domain.KindMovie)
	if err != nil {
		return err
	}
	for _, id := range s.undeferred(ctx, Due(ids, states, s.d.Now(), len(ids)), BacklogBudget) {
		s.Request(ctx, id)
	}
	return s.d.Searches.PruneQueries(ctx, s.d.Now().Add(-QueryLogKeep))
}

// undeferred takes up to budget of the due movies, in order, skipping those
// another module defers.
func (s *Service) undeferred(ctx context.Context, due []int64, budget int) []int64 {
	var out []int64
	for _, id := range due {
		if len(out) == budget {
			break
		}
		if s.d.Deferred == nil || !s.d.Deferred(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: id}) {
			out = append(out, id)
		}
	}
	return out
}

// searchQueue runs searches one at a time in FIFO order; an id waiting is
// queued once. Its goroutine lives only while there is work.
type searchQueue struct {
	mu      sync.Mutex
	pending []int64
	waiting map[int64]bool
	fresh   map[int64]bool // waiting ids whose search must ask the indexers anew
	wg      sync.WaitGroup
}

func newSearchQueue() *searchQueue {
	return &searchQueue{waiting: map[int64]bool{}, fresh: map[int64]bool{}}
}

func (q *searchQueue) add(ctx context.Context, id int64, fresh bool, run func(context.Context, int64, bool)) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.fresh[id] = q.fresh[id] || fresh
	if q.waiting[id] {
		return
	}
	q.waiting[id] = true
	q.pending = append(q.pending, id)
	if len(q.pending) == 1 {
		q.wg.Add(1)
		go q.drain(ctx, run)
	}
}

func (q *searchQueue) drain(ctx context.Context, run func(context.Context, int64, bool)) {
	defer q.wg.Done()
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.mu.Unlock()
			return
		}
		id := q.pending[0]
		fresh := q.fresh[id]
		delete(q.waiting, id)
		delete(q.fresh, id)
		q.mu.Unlock()
		if ctx.Err() == nil {
			run(ctx, id, fresh)
		}
		q.mu.Lock()
		q.pending = q.pending[1:]
		q.mu.Unlock()
	}
}

func (q *searchQueue) wait() { q.wg.Wait() }
