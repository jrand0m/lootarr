// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
)

func TestRosterPlacesEveryChosenIndexerOnce(t *testing.T) {
	configured := []indexers.Row{
		{Key: "fast", Name: "Fast", Enabled: true, Running: true},
		{Key: "off", Name: "Off", Enabled: false},
		{Key: "stopped", Name: "Stopped", Enabled: true, Running: false},
		{Key: "blocked", Name: "Blocked", Enabled: true, Running: true,
			Health: &domain.IntegrationHealth{LastErrorMessage: "the API key was refused"}},
		{Key: "slow", Name: "Slow", Enabled: true, Running: true},
	}
	usable := []automation.Indexer{{Key: "fast"}, {Key: "slow"}, {Key: "peer"}}
	r := NewRoster(configured, usable, nil)
	if keys(r.Ask) != "fast,slow,peer" {
		t.Fatalf("asked %s", keys(r.Ask))
	}
	want := []Outcome{
		{Source: "off", Name: "Off", State: StateSkipped, Reason: ReasonDisabled, Final: true},
		{Source: "stopped", Name: "Stopped", State: StateSkipped, Reason: ReasonUnavailable, Final: true},
		{Source: "blocked", Name: "Blocked", State: StateSkipped, Reason: ReasonUnavailable, Message: "the API key was refused", Final: true},
	}
	if !reflect.DeepEqual(r.Done, want) {
		t.Fatalf("%+v", r.Done)
	}
	if r.Name("fast") != "Fast" || r.Name("peer") != "peer" || r.Len() != 6 {
		t.Fatalf("names %q %q, %d indexers", r.Name("fast"), r.Name("peer"), r.Len())
	}
	r = NewRoster(configured, usable, []domain.ObjectKey{"slow", "off"})
	if keys(r.Ask) != "slow" || len(r.Done) != 1 || r.Done[0].Source != "off" || r.Len() != 2 {
		t.Fatalf("an indexer left out of the choice is absent: %s %+v", keys(r.Ask), r.Done)
	}
	if r := NewRoster(nil, nil, nil); r.Len() != 0 {
		t.Fatal(r)
	}
}

func keys(ixs []automation.Indexer) string {
	var s string
	for i, ix := range ixs {
		if i > 0 {
			s += ","
		}
		s += string(ix.Key)
	}
	return s
}
