// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestPhaseOf(t *testing.T) {
	for _, tc := range []struct {
		name string
		snap plugin.Snapshot
		want lifecycle.Phase
	}{
		{"downloading", plugin.Snapshot{State: domain.StateDownloading}, lifecycle.PhaseDownloading},
		{"completed without seed phase", plugin.Snapshot{State: domain.StateCompleted}, lifecycle.PhaseDownloading},
		{"empty state", plugin.Snapshot{}, lifecycle.PhaseDownloading},
		{"queued download", plugin.Snapshot{State: domain.StateQueued}, lifecycle.PhaseQueuedDownload},
		{"stalled", plugin.Snapshot{State: domain.StateStalled}, lifecycle.PhaseStalled},
		{"no metadata over stalled", plugin.Snapshot{State: domain.StateStalled, NoMetadata: true}, lifecycle.PhaseNoMetadata},
		{"no metadata over queued", plugin.Snapshot{State: domain.StateQueued, NoMetadata: true}, lifecycle.PhaseNoMetadata},
		{"seeding", plugin.Snapshot{State: domain.StateCompleted, SeedPhase: plugin.SeedActive}, lifecycle.PhaseSeeding},
		{"seed queued", plugin.Snapshot{SeedPhase: plugin.SeedQueued}, lifecycle.PhaseSeedQueued},
		{"stopped", plugin.Snapshot{SeedPhase: plugin.SeedStopped}, lifecycle.PhaseStopped},
		{"seed phase over no metadata", plugin.Snapshot{SeedPhase: plugin.SeedStopped, NoMetadata: true}, lifecycle.PhaseStopped},
		{"seed phase over state", plugin.Snapshot{State: domain.StateStalled, SeedPhase: plugin.SeedActive}, lifecycle.PhaseSeeding},
		{"error", plugin.Snapshot{Fault: plugin.FaultError}, lifecycle.PhaseError},
		{"missing files", plugin.Snapshot{Fault: plugin.FaultMissingFiles}, lifecycle.PhaseMissingFiles},
		{"fault over seed phase", plugin.Snapshot{Fault: plugin.FaultError, SeedPhase: plugin.SeedStopped}, lifecycle.PhaseError},
		{"missing files over seed phase", plugin.Snapshot{Fault: plugin.FaultMissingFiles, SeedPhase: plugin.SeedActive}, lifecycle.PhaseMissingFiles},
		{"fault over no metadata", plugin.Snapshot{Fault: plugin.FaultError, NoMetadata: true, State: domain.StateStalled}, lifecycle.PhaseError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lifecycle.PhaseOf(tc.snap); got != tc.want {
				t.Fatalf("PhaseOf = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPhaseFinishedAndStuck(t *testing.T) {
	for _, tc := range []struct {
		phase           lifecycle.Phase
		finished, stuck bool
	}{
		{lifecycle.PhaseDownloading, false, false},
		{lifecycle.PhaseQueuedDownload, false, false},
		{lifecycle.PhaseStalled, false, true},
		{lifecycle.PhaseNoMetadata, false, true},
		{lifecycle.PhaseError, false, true},
		{lifecycle.PhaseMissingFiles, false, true},
		{lifecycle.PhaseSeeding, true, false},
		{lifecycle.PhaseSeedQueued, true, false},
		{lifecycle.PhaseStopped, true, false},
		{lifecycle.PhaseGone, false, false},
		{"", false, false},
	} {
		if got := tc.phase.Finished(); got != tc.finished {
			t.Errorf("%q.Finished() = %v, want %v", tc.phase, got, tc.finished)
		}
		if got := tc.phase.Stuck(); got != tc.stuck {
			t.Errorf("%q.Stuck() = %v, want %v", tc.phase, got, tc.stuck)
		}
	}
}
