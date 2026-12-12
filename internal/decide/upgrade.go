// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Candidate is a release considered as a replacement for the current file.
type Candidate struct {
	Quality     QualityID
	FormatScore int
	Group       string
	Revision    int
	Proper      bool // PROPER may come from any group; REPACK/version only from the same group
}

// IsUpgrade decides whether a release upgrades the current file: true only when upgrades are on
// and the owner chose to replace the current file, or the candidate is a
// qualifying proper/repack of the same quality, or the current file has not
// met both cutoffs and the candidate is better by quality rank or by at least
// the minimum score increment. A current file above the profile (a 4K file
// under a 1080p profile) is never replaced unless chosen. The string says why not.
func IsUpgrade(p QualityProfile, cur CurrentFile, cand Candidate) (bool, string) {
	s := p.Spec()
	candRank, ok := p.Rank(cand.Quality)
	if decided, up, why := profileGate(p, cur, cand, ok); decided {
		return up, why
	}
	curRank := currentRank(p, cur)
	if candRank == curRank && isQualifyingRevision(cur, cand) {
		return true, ""
	}
	if cutoffsMet(p, curRank, cur.FormatScore) {
		return false, "current file already meets the quality and score cutoffs"
	}
	if candRank > curRank || (candRank == curRank && cand.FormatScore-cur.FormatScore >= s.MinUpgradeIncrement) {
		return true, ""
	}
	return false, fmt.Sprintf("%s score %d is not better than current %s score %d",
		cand.Quality, cand.FormatScore, cur.Quality, cur.FormatScore)
}

// profileGate settles what the profile alone decides: a candidate it does
// not allow, upgrades off, a file the owner chose to replace, a file above
// the profile. decided is false when the ranks and scores must decide.
func profileGate(p QualityProfile, cur CurrentFile, cand Candidate, allowed bool) (decided, up bool, why string) {
	switch {
	case !allowed:
		return true, false, fmt.Sprintf("%s is not allowed", cand.Quality)
	case !p.Spec().Upgrades:
		return true, false, "upgrades are off in this profile"
	case cur.Replace:
		return true, true, ""
	case p.Beyond(cur.Quality):
		return true, false, fmt.Sprintf("current %s is above this profile; it is replaced only when you choose to replace files over your limits", cur.Quality)
	}
	return false, false, ""
}

// currentRank is -1 for a file below the profile: any allowed quality beats it.
func currentRank(p QualityProfile, cur CurrentFile) int {
	if r, ok := p.Rank(cur.Quality); ok {
		return r
	}
	return -1
}

func cutoffsMet(p QualityProfile, curRank, curScore int) bool {
	cutRank, _ := p.Rank(p.spec.Cutoff)
	return curRank >= cutRank && curScore >= p.spec.CutoffFormatScore
}

func isQualifyingRevision(cur CurrentFile, cand Candidate) bool {
	if cand.Revision <= max(cur.Revision, 1) {
		return false
	}
	return cand.Proper || strings.EqualFold(cand.Group, cur.Group)
}

// Covers reports whether the current file makes a release unneeded, by
// the item's quality profile alone (never by raw resolution or bitrate): the
// release's quality is not one the profile allows, it is larger than the
// profile allows (oversized), or the profile would not take it as an
// upgrade of the current file (cutoffs met, upgrades off, not better). A
// current file outside the profile covers nothing: whether to replace it is
// another rule's call. An upgrade is not covered either. The string says why.
func Covers(p QualityProfile, cur CurrentFile, cand Candidate, oversized bool) (bool, string) {
	if currentRank(p, cur) < 0 {
		return false, fmt.Sprintf("the library's %s is outside the profile; replacing it is a separate decision", cur.Quality)
	}
	if _, ok := p.Rank(cand.Quality); !ok {
		return true, fmt.Sprintf("%s is not allowed by the profile", cand.Quality)
	}
	if oversized {
		return true, fmt.Sprintf("%s is larger than the profile allows", cand.Quality)
	}
	up, why := IsUpgrade(p, cur, cand)
	if up {
		return false, fmt.Sprintf("%s upgrades the library's %s", cand.Quality, cur.Quality)
	}
	return true, fmt.Sprintf("the profile keeps the library's %s over %s: %s", cur.Quality, cand.Quality, why)
}

// TooLarge reports a size above the bounds' maximum.
func (b SizeBounds) TooLarge(size int64) bool { return size > b.Max }

// Oversized reports a release too large for the profile, as the release
// decision judges it.
func (p QualityProfile) Oversized(defs Definitions, id QualityID, kind domain.MediaKind, runtime int, size int64) bool {
	return p.Bounds(defs, id, kind, runtime).TooLarge(size)
}
