package musicauto

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

type failingStates struct{ automation.StateStore }

func (failingStates) States(context.Context, domain.MediaKind) (map[int64]domain.SearchState, error) {
	return nil, errors.New("database is locked")
}

func (ix *indexer) count() int {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return len(ix.reqs)
}

func TestBacklogSearchesDueAlbumsOnce(t *testing.T) {
	f := newFixture(t)
	if ids := f.svc.Index().IDs(); len(ids) != 2 {
		t.Fatalf("wanted ids %v", ids)
	}
	if err := f.svc.Backlog(ctx); err != nil || f.ix.count() != 2 || f.q.count() != 2 {
		t.Fatalf("backlog: %v searches %d grabs %d", err, f.ix.count(), f.q.count())
	}
	if err := f.svc.Backlog(ctx); err != nil || f.ix.count() != 2 {
		t.Fatalf("searched again before the retry wait: %v %d", err, f.ix.count())
	}
}

func TestBacklogIdleWhenDisabledOrStatelessAndReportsStoreErrors(t *testing.T) {
	f := newFixture(t)
	f.mode = domain.ModeDisabled
	f.svc.d.Searches = failingStates{} // a disabled kind does not even read its states
	if err := f.svc.Backlog(ctx); err != nil || f.ix.count() != 0 {
		t.Fatalf("disabled: %v %d", err, f.ix.count())
	}
	f.mode = domain.ModeActive
	f.svc.d.Searches = nil
	if err := f.svc.Backlog(ctx); err != nil || f.ix.count() != 0 {
		t.Fatalf("no state store: %v %d", err, f.ix.count())
	}
	f.svc.d.Searches = failingStates{}
	if err := f.svc.Backlog(ctx); err == nil || f.ix.count() != 0 {
		t.Fatalf("store error: %v %d", err, f.ix.count())
	}
}
