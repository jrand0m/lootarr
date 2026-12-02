package tvauto

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

type failingStates struct{ automation.StateStore }

func (failingStates) States(context.Context, domain.MediaKind) (map[int64]domain.SearchState, error) {
	return nil, errors.New("database is locked")
}

func TestBacklogSearchesDueEpisodesOnceBySeason(t *testing.T) {
	e := newEnv(t)
	e.add(t, false)
	if ids := e.svc.Index().IDs(); len(ids) != 5 {
		t.Fatalf("wanted ids %v", ids)
	}
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	got := e.ix.texts()
	slices.Sort(got)
	// season 1 as a season (no pack found: its episodes follow), S02E01 alone
	want := []string{"Example Show S01", "Example Show S01E01", "Example Show S01E02", "Example Show S01E03",
		"Example Show S01E04", "Example Show S02E01"}
	if !slices.Equal(got, want) {
		t.Fatalf("backlog searches %q", got)
	}
	if err := e.svc.Backlog(ctx); err != nil || len(e.ix.texts()) != len(want) {
		t.Fatalf("searched again before the retry wait: %q %v", e.ix.texts(), err)
	}
}

func TestBacklogIdleWhenDisabledOrStatelessAndReportsStoreErrors(t *testing.T) {
	e := newEnv(t)
	e.add(t, false)
	e.mode = domain.ModeDisabled
	e.svc.d.Searches = failingStates{} // a disabled kind does not even read its states
	if err := e.svc.Backlog(ctx); err != nil || len(e.ix.texts()) != 0 {
		t.Fatalf("disabled: %v %q", err, e.ix.texts())
	}
	e.mode = domain.ModeActive
	e.svc.d.Searches = nil
	if err := e.svc.Backlog(ctx); err != nil || len(e.ix.texts()) != 0 {
		t.Fatalf("no state store: %v %q", err, e.ix.texts())
	}
	e.svc.d.Searches = failingStates{}
	if err := e.svc.Backlog(ctx); err == nil || len(e.ix.texts()) != 0 {
		t.Fatalf("store error: %v %q", err, e.ix.texts())
	}
}
