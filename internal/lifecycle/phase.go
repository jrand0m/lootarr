// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Phase is where a torrent stands in its client, as the archive records it.
type Phase string

const (
	PhaseDownloading    Phase = "downloading"
	PhaseQueuedDownload Phase = "queued-download"
	PhaseStalled        Phase = "stalled"
	PhaseNoMetadata     Phase = "no-metadata"
	PhaseError          Phase = "error"
	PhaseMissingFiles   Phase = "missing-files"
	PhaseSeeding        Phase = "seeding"
	PhaseSeedQueued     Phase = "seed-queued"
	PhaseStopped        Phase = "stopped"
	PhaseGone           Phase = "gone" // the client no longer lists it
)

var (
	faultPhases = map[plugin.Fault]Phase{
		plugin.FaultError:        PhaseError,
		plugin.FaultMissingFiles: PhaseMissingFiles,
	}
	seedPhases = map[plugin.SeedPhase]Phase{
		plugin.SeedActive:  PhaseSeeding,
		plugin.SeedQueued:  PhaseSeedQueued,
		plugin.SeedStopped: PhaseStopped,
	}
	statePhases = map[domain.DownloadState]Phase{
		domain.StateStalled: PhaseStalled,
		domain.StateQueued:  PhaseQueuedDownload,
	}
)

// PhaseOf reads a snapshot's phase: a fault the client reports comes first,
// then the seed phase of a finished torrent, then a magnet still waiting
// for its metadata, then the download state.
func PhaseOf(s plugin.Snapshot) Phase {
	if p, ok := faultPhases[s.Fault]; ok {
		return p
	}
	if p, ok := seedPhases[s.SeedPhase]; ok {
		return p
	}
	if s.NoMetadata {
		return PhaseNoMetadata
	}
	if p, ok := statePhases[s.State]; ok {
		return p
	}
	return PhaseDownloading
}

// Finished reports a torrent the client has finished downloading.
func (p Phase) Finished() bool {
	switch p {
	case PhaseSeeding, PhaseSeedQueued, PhaseStopped:
		return true
	}
	return false
}

// Stuck reports a torrent that does not progress without help.
func (p Phase) Stuck() bool {
	switch p {
	case PhaseStalled, PhaseNoMetadata, PhaseError, PhaseMissingFiles:
		return true
	}
	return false
}
