// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package storage

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Timing of the watch.
const (
	// CheckEvery is the watch's cadence.
	CheckEvery = 30 * time.Second
	// Settle is the least time between the first bad check and the verdict
	// that the folder is away.
	Settle = CheckEvery / 2
	// HoldOff is how long a returned folder must stay good.
	HoldOff = 2 * time.Minute
	// MaxHoldOff caps the hold-off of a folder that comes and goes.
	MaxHoldOff = 30 * time.Minute
	// FlapWindow: a loss this soon after a return doubles the hold-off.
	FlapWindow = time.Hour
)

// Phase is where a watched folder stands.
type Phase string

const (
	Ready     Phase = "ready"
	Doubtful  Phase = "doubtful"  // one bad check: work waits, nothing is paused yet
	Away      Phase = "away"      // downloads are paused
	Returning Phase = "returning" // good again, not yet for the hold-off
)

// Folder is a watched folder with what the watch remembers about it.
type Folder struct {
	Path       string
	Clients    []domain.ObjectKey // download clients that save there
	Phase      Phase
	Reason     string    // plain words, "" when ready
	Mount      string    // the mount point it was last good on; "" = never good
	Since      time.Time // start of the current trouble
	GoodSince  time.Time // first good check of the current hold-off
	ReturnedAt time.Time // when the last outage ended
	Flaps      int       // losses in a row, each soon after a return
}

// Waiting reports whether work on the folder waits.
func (f Folder) Waiting() bool { return f.Phase != Ready && f.Phase != "" }

// Lost reports whether the folder's downloads are to be paused.
func (f Folder) Lost() bool { return f.Phase == Away || f.Phase == Returning }

// Reading is one look at a folder.
type Reading struct {
	Err    error  // the look failed
	Mount  string // mount point the folder is on
	Empty  bool   // nothing visible in it
	Found  int    // how many of the sample files are there
	Marker bool   // the user marked it as the right folder
}

// Finding is what a reading means for a folder.
type Finding string

const (
	Good    Finding = "good"
	Doubt   Finding = "doubt"   // it may be a hiccup
	Gone    Finding = "gone"    // it is certainly not the folder lootarr knows
	Unknown Finding = "unknown" // a folder that was never there: nothing to wait for
)

// Judge says what a reading means: known is the folder as remembered, and
// expected how many files lootarr has on record in it.
func Judge(known Folder, r Reading, expected int) (Finding, string) {
	switch {
	case r.Err != nil:
		return judgeError(known, r.Err, expected)
	case r.Marker, r.Found > 0:
		return Good, ""
	case r.Empty && expected > 0:
		return Gone, "is empty, although lootarr has files on record there"
	case above(r.Mount, known.Mount):
		return Gone, "is not mounted: the disk usually at " + known.Mount + " is not there"
	}
	return Good, ""
}

func judgeError(known Folder, err error, expected int) (Finding, string) {
	switch {
	case errors.Is(err, diskcall.ErrNoAnswer):
		return Doubt, "does not answer"
	case errors.Is(err, fs.ErrPermission):
		return Good, "" // it is there; the root folder check reports access
	case !missing(err):
		return Doubt, "cannot be read (" + cause(err) + ")"
	case known.Mount == "" && expected == 0 && !known.Waiting():
		return Unknown, ""
	}
	return Gone, "is missing"
}

func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, diskcall.ErrNotDir)
}

// cause is the system's own words, without the path the message names anyway.
func cause(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// above reports whether mount point a is a parent of b: the disk mounted at
// b is gone and the folder now lies on the disk below it.
func above(a, b string) bool { return a != "" && b != "" && a != b && Within(a, b) }

// Within reports whether path is dir or lies below it.
func Within(dir, path string) bool {
	dir, path = filepath.Clean(dir), filepath.Clean(path)
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// Next moves a folder on by one finding.
func Next(f Folder, what Finding, reason string, now time.Time) Folder {
	switch {
	case what == Unknown:
		return Folder{Path: f.Path, Clients: f.Clients, Phase: Ready}
	case what == Good:
		return better(f, now)
	}
	return worse(f, what, reason, now)
}

func better(f Folder, now time.Time) Folder {
	switch f.Phase {
	case Away:
		f.Phase, f.GoodSince = Returning, now
		return f
	case Returning:
		if now.Sub(f.GoodSince) < holdOff(f.Flaps) {
			return f
		}
		f.ReturnedAt = now
	}
	f.Phase, f.Reason, f.Since, f.GoodSince = Ready, "", time.Time{}, time.Time{}
	return f
}

func worse(f Folder, what Finding, reason string, now time.Time) Folder {
	f.Reason, f.GoodSince = reason, time.Time{}
	if !f.Waiting() {
		f.Phase, f.Since = Doubtful, now
	}
	if f.Phase == Doubtful {
		if what == Doubt && now.Sub(f.Since) < Settle {
			return f
		}
		f.Flaps = flaps(f, now)
	}
	f.Phase = Away
	return f
}

func flaps(f Folder, now time.Time) int {
	if f.ReturnedAt.IsZero() || now.Sub(f.ReturnedAt) > FlapWindow {
		return 0
	}
	return f.Flaps + 1
}

func holdOff(flaps int) time.Duration {
	return min(HoldOff<<min(flaps, 10), MaxHoldOff)
}

// Restarted is a remembered folder at the start of lootarr: a hold-off that
// was running starts over.
func (f Folder) Restarted() Folder {
	if f.Phase == Returning {
		f.Phase, f.GoodSince = Away, time.Time{}
	}
	return f
}
