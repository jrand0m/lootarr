// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"cmp"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// DownloadView is what the rules need of one lootarr download of a torrent.
type DownloadView struct {
	ID         int64
	State      domain.DownloadState
	Held       bool
	KindActive bool // the media kind is active (not shadow or disabled)
	GrabbedAt  time.Time
	Items      []domain.ItemRef
}

// ClientSettings are a download client's lifecycle settings.
type ClientSettings struct {
	Supported       bool // the client reports magnets, seed phases and metadata
	AutoRemove      bool
	RemoveRedundant bool                        // repeat downloads the library does not need are removed too
	KeepSeeding     []string                    // categories never removed
	SeedQueueLimit  time.Duration               // resolved; 0 = a queued torrent never counts as stopped
	KindCategories  map[string]domain.MediaKind // the client category lootarr files each media kind under
	SeedRules       []SeedRule                  // trackers' minimum seeding
}

// Record is the archive's row of a torrent.
type Record struct {
	ID                                         int64
	Client, InfoHash, Name, Category, SavePath string
	Size                                       int64
	Phase                                      Phase
	CompletedOn                                *time.Time
	Private                                    bool
	Trackers                                   []string // origins
	Ratio                                      float64
	SeedingTime                                time.Duration
}

// Torrent is an archived torrent with what the rules need to judge it.
type Torrent struct {
	Record
	Downloads []DownloadView // every lootarr download of this hash on this client; empty = not grabbed
	Verdict   Verdict
	Files     []FileVerdict
	Outdone   bool // every linked item has a library file imported from a download grabbed later
}

// Action is what the regular sync does with a torrent.
type Action string

const (
	ActLeave          Action = "leave"
	ActCheck          Action = "check" // the removal waits for the identity check
	ActRemoveImported Action = "remove-imported"
	ActRemoveGivenUp  Action = "remove-given-up"
)

// Causes of a removal, as history records them.
const (
	CauseImportedStopped  = "imported_stopped"
	CauseSeedQueueExpired = "seed_queue_expired"
	CauseGivenUp          = "given_up"
	CauseCleanup          = "cleanup"
	CauseRedundant        = "redundant"
)

// Decision is the regular sync's verdict on one torrent; Reason is shown to
// the owner.
type Decision struct {
	Action        Action
	Cause, Reason string
}

// leaveRule leaves a torrent where it is, with the reason, when it applies.
type leaveRule struct {
	applies func(Torrent, ClientSettings) bool
	reason  string
}

// Rules shared by every automatic removal.
var (
	unsupported  = leaveRule{func(_ Torrent, s ClientSettings) bool { return !s.Supported }, "the client cannot report torrents"}
	autoOff      = leaveRule{func(_ Torrent, s ClientSettings) bool { return !s.AutoRemove }, "automatic removal is off"}
	keepSeeding  = leaveRule{keptSeeding, "kept seeding"}
	onHold       = leaveRule{func(t Torrent, _ ClientSettings) bool { return held(t) }, "on hold"}
	kindDisabled = leaveRule{func(t Torrent, _ ClientSettings) bool {
		return slices.ContainsFunc(t.Downloads, kindInactive)
	}, "media kind not active"}
)

// leaveRules guard the regular sync, in order: the first that applies
// leaves the torrent where it is.
var leaveRules = []leaveRule{
	unsupported, autoOff, keepSeeding,
	{func(t Torrent, _ ClientSettings) bool { return len(t.Downloads) == 0 }, "not grabbed by lootarr"},
	onHold, kindDisabled,
	{func(t Torrent, _ ClientSettings) bool {
		return slices.ContainsFunc(t.Downloads, inState(domain.StateRemoved))
	}, "removed by lootarr; only the cleanup removes it"},
}

// firstLeave is the reason of the first rule that applies, or "".
func firstLeave(rules []leaveRule, t Torrent, s ClientSettings) string {
	for _, r := range rules {
		if r.applies(t, s) {
			return r.reason
		}
	}
	return ""
}

// waitReasons say why a finished, imported torrent still waits.
var waitReasons = map[Phase]string{
	PhaseSeeding:    "still seeding",
	PhaseSeedQueued: "waiting for a seeding slot",
}

// Decide applies the regular sync's rules to one torrent. A torrent lootarr
// gave up on is removed with every file the library does not share; an
// imported one once its client has stopped it, or once it has waited in the
// seeding queue for the seeding limit, and only when the library holds its
// media. Until the identity check has a verdict the removal waits (check).
func Decide(t Torrent, s ClientSettings, now time.Time) Decision {
	if reason := firstLeave(leaveRules, t, s); reason != "" {
		return leave(reason)
	}
	if every(t.Downloads, domain.StateFailed) {
		return checkFirst(t.Verdict, Decision{Action: ActRemoveGivenUp, Cause: CauseGivenUp, Reason: "lootarr gave up on this download"})
	}
	if reason := importWait(t.Downloads); reason != "" {
		return leave(reason)
	}
	d, done := finished(t.Record, s, now)
	if !done {
		return d
	}
	if !pending(t.Verdict) && t.Verdict != VerdictInLibrary {
		return leave(keepReasons[t.Verdict])
	}
	return checkFirst(t.Verdict, d)
}

func leave(reason string) Decision { return Decision{Action: ActLeave, Reason: reason} }

// checkFirst turns a removal into a check while the verdict is not known.
func checkFirst(v Verdict, d Decision) Decision {
	if pending(v) {
		d.Action = ActCheck
	}
	return d
}

// importWait says why a grabbed torrent is not fully imported yet; "" when
// every download is imported.
func importWait(ds []DownloadView) string {
	switch {
	case every(ds, domain.StateImported):
		return ""
	case slices.ContainsFunc(ds, inState(domain.StateImportBlocked)):
		return "not fully imported"
	}
	return "not imported yet"
}

// finished reports an imported torrent the client is done with: stopped, or
// finished and waiting in the seeding queue for at least the seeding limit.
// When it is not, the decision leaves it with the reason.
func finished(r Record, s ClientSettings, now time.Time) (Decision, bool) {
	switch {
	case r.Phase == PhaseStopped:
		return Decision{Action: ActRemoveImported, Cause: CauseImportedStopped, Reason: "imported and stopped"}, true
	case r.Phase == PhaseSeedQueued && s.SeedQueueLimit > 0 && r.CompletedOn != nil && now.Sub(*r.CompletedOn) >= s.SeedQueueLimit:
		return Decision{
			Action: ActRemoveImported, Cause: CauseSeedQueueExpired,
			Reason: "imported, waited in the seeding queue longer than the seeding limit",
		}, true
	}
	return leave(cmp.Or(waitReasons[r.Phase], "not finished in the client")), false
}

func keptSeeding(t Torrent, s ClientSettings) bool { return slices.Contains(s.KeepSeeding, t.Category) }

func held(t Torrent) bool {
	return slices.ContainsFunc(t.Downloads, func(d DownloadView) bool { return d.Held })
}

func kindInactive(d DownloadView) bool { return !d.KindActive }

func inState(st domain.DownloadState) func(DownloadView) bool {
	return func(d DownloadView) bool { return d.State == st }
}

// every reports downloads that are all in st.
func every(ds []DownloadView, st domain.DownloadState) bool {
	return !slices.ContainsFunc(ds, func(d DownloadView) bool { return d.State != st })
}
