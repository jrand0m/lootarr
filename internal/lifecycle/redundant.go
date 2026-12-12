// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Repeat downloads: a finished torrent whose every item the library already
// holds at the same or a better quality is not needed. One lootarr grabbed
// is a repeat once the import skipped it; one it did not grab (the old
// apps') qualifies by its name. It leaves its client after its tracker's
// minimum seeding, with every file the library does not share.

// ActRemoveRedundant removes a repeat download.
const ActRemoveRedundant Action = "remove-redundant"

// CoverState says whether the library already holds what a torrent carries.
type CoverState string

const (
	CoverCovered    CoverState = "covered"     // every item is in the library, as good or better
	CoverNotCovered CoverState = "not-covered" // an item is missing or the release is better
	CoverUnmatched  CoverState = "unmatched"   // the name names no library item
	CoverAmbiguous  CoverState = "ambiguous"   // the name names several
)

// Coverage is the library's answer for one torrent: the items it carries
// and why it is or is not needed.
type Coverage struct {
	State CoverState
	Items []string // item names, for the reason
	Why   string
}

// SeedRule is a tracker's minimum seeding (a host and its sub-domains).
type SeedRule struct {
	Tracker string
	Time    time.Duration
	Ratio   float64
}

// RepeatGroup is where the report lists a candidate.
type RepeatGroup string

const (
	RepeatRemove  RepeatGroup = "remove"           // goes at the next sync
	RepeatWaiting RepeatGroup = "waiting"          // covered; its seeding is not done
	RepeatAssign  RepeatGroup = "needs-assignment" // its name matches no item, or several
	RepeatKept    RepeatGroup = "kept"             // the library does not cover it
)

// redundantRules guard the repeat removal, in order.
var redundantRules = []leaveRule{
	unsupported, autoOff,
	{func(_ Torrent, s ClientSettings) bool { return !s.RemoveRedundant }, "repeat removal is off"},
	keepSeeding,
	{func(t Torrent, s ClientSettings) bool { return s.KindCategories[t.Category] == "" }, "not in a media category of lootarr"},
	onHold, kindDisabled,
	{func(t Torrent, _ ClientSettings) bool { return !t.Phase.Finished() }, "not finished in the client"},
	{func(t Torrent, _ ClientSettings) bool {
		return slices.ContainsFunc(t.Downloads, func(d DownloadView) bool { return d.State != domain.StateImportBlocked })
	}, "not skipped by the import"},
}

// RedundantCandidate says whether a torrent may be a repeat download: a
// finished torrent in a media category whose downloads (if any) the import
// skipped. It answers check with the media kind of the category, or leave
// with the reason.
func RedundantCandidate(t Torrent, s ClientSettings) (Decision, domain.MediaKind) {
	if reason := firstLeave(redundantRules, t, s); reason != "" {
		return leave(reason), ""
	}
	return Decision{Action: ActCheck, Cause: CauseRedundant}, s.KindCategories[t.Category]
}

// RedundantVerdict decides a candidate with the library's coverage: a
// covered torrent whose seeding obligation is met is removed; anything else
// stays with the reason.
func RedundantVerdict(t Torrent, cov Coverage, s ClientSettings) Decision {
	if cov.State != CoverCovered {
		return leave(cov.Why)
	}
	if due, why := SeedDue(t.Record, s.SeedRules); !due {
		return leave(why)
	}
	return Decision{Action: ActRemoveRedundant, Cause: CauseRedundant,
		Reason: "repeat download of " + strings.Join(cov.Items, ", ") + ": " + cov.Why}
}

// RepeatGroupOf places a verdict in the report.
func RepeatGroupOf(d Decision, cov Coverage) RepeatGroup {
	switch {
	case d.Action == ActRemoveRedundant:
		return RepeatRemove
	case cov.State == CoverCovered:
		return RepeatWaiting
	case cov.State == CoverUnmatched || cov.State == CoverAmbiguous:
		return RepeatAssign
	}
	return RepeatKept
}

// SeedDue says whether a torrent has seeded enough to go: its tracker's
// rule when one matches; a private torrent without one once its client
// stopped it; a public one at once.
func SeedDue(r Record, rules []SeedRule) (bool, string) {
	if rule, ok := seedRuleFor(r.Trackers, rules); ok {
		return ruleMet(r, rule)
	}
	if r.Private && r.Phase != PhaseStopped {
		return false, "private torrent: waiting for its client to stop seeding it"
	}
	return true, ""
}

// seedRuleFor is the first rule whose host is a tracker's host or a parent
// domain of it.
func seedRuleFor(trackers []string, rules []SeedRule) (SeedRule, bool) {
	for _, rule := range rules {
		if slices.ContainsFunc(trackers, func(tr string) bool { return hostMatches(tr, rule.Tracker) }) {
			return rule, true
		}
	}
	return SeedRule{}, false
}

func hostMatches(tracker, host string) bool {
	u, err := url.Parse(tracker)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == host || strings.HasSuffix(h, "."+host)
}

// ruleMet: either set threshold reached is enough; a rule with neither asks
// for nothing.
func ruleMet(r Record, rule SeedRule) (bool, string) {
	timeSet, ratioSet := rule.Time > 0, rule.Ratio > 0
	if (!timeSet && !ratioSet) || (timeSet && r.SeedingTime >= rule.Time) || (ratioSet && r.Ratio >= rule.Ratio) {
		return true, ""
	}
	var parts []string
	if timeSet {
		parts = append(parts, fmt.Sprintf("seeded %s of %s", r.SeedingTime, rule.Time))
	}
	if ratioSet {
		parts = append(parts, fmt.Sprintf("ratio %.2f of %.2f", r.Ratio, rule.Ratio))
	}
	return false, "seeding obligation of " + rule.Tracker + ": " + strings.Join(parts, ", ")
}

// Spare keeps the planned deletions that another torrent still uses (by
// path relative to the save path): they move to Kept, and the client no
// longer deletes the files itself.
func Spare(d Disposal, inUse func(rel string) bool) Disposal {
	if d.Mode == ModeKeep {
		return d
	}
	var del []FileVerdict
	for _, f := range d.Delete {
		if inUse(f.Path) {
			d.Kept = append(d.Kept, f)
			continue
		}
		del = append(del, f)
	}
	d.Delete = del
	d.Mode = modeOf(d, d.Mode != ModeClientDeletes)
	return d
}
