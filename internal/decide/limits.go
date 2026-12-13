// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import "github.com/jrand0m/lootarr/internal/domain"

// Ceilings are a profile's own per-item size limits in bytes: a movie, or
// one episode (a season pack is judged per episode). Zero means none; the
// kind's safety ceiling always applies on top.
type Ceilings struct{ Movie, Episode int64 }

// For returns the ceiling for items of a kind (0 when none).
func (c Ceilings) For(kind domain.MediaKind) int64 {
	return map[domain.MediaKind]int64{domain.KindMovie: c.Movie, domain.KindTV: c.Episode}[kind]
}

// CeilingsDoc is the document form of Ceilings, in GB (10^9 bytes).
type CeilingsDoc struct {
	Movie   float64 `json:"movie,omitempty"`
	Episode float64 `json:"episode,omitempty"`
}

// minCeilingGB is the smallest ceiling a profile may set.
const minCeilingGB = 0.1

// checkCeilings validates a ceilings document against the kind limits.
func checkCeilings(e *errs, d *CeilingsDoc) Ceilings {
	if d == nil {
		return Ceilings{}
	}
	return Ceilings{Movie: checkCeiling(e, "ceilings.movie", d.Movie, domain.KindMovie),
		Episode: checkCeiling(e, "ceilings.episode", d.Episode, domain.KindTV)}
}

func checkCeiling(e *errs, path string, v float64, kind domain.MediaKind) int64 {
	limit := float64(LimitsFor(kind).CeilingBytes) / gb
	if v != 0 && (v < minCeilingGB || v > limit) {
		e.add(path, "must be between %g and %g GB", minCeilingGB, limit)
		return 0
	}
	return int64(v * gb)
}

// doc turns ceilings back into their document (nil when none).
func (c Ceilings) doc() *CeilingsDoc {
	if c == (Ceilings{}) {
		return nil
	}
	return &CeilingsDoc{Movie: float64(c.Movie) / gb, Episode: float64(c.Episode) / gb}
}

// Ceiling is the profile's own size limit for one item of a kind.
func (p QualityProfile) Ceiling(kind domain.MediaKind) (int64, bool) {
	c := p.spec.Ceilings.For(kind)
	return c, c > 0
}

// OverCeiling reports whether one item of a kind (a movie, one episode) of
// this size is above the profile's own ceiling.
func (p QualityProfile) OverCeiling(kind domain.MediaKind, size int64) bool {
	c, ok := p.Ceiling(kind)
	return ok && size > c
}

// Allows reports whether the profile accepts a quality.
func (p QualityProfile) Allows(id QualityID) bool {
	_, ok := p.rank[id]
	return ok
}

// Beyond reports whether a quality lies above the profile: not allowed and
// higher on the video ladder than the profile's best quality (a 4K or remux
// file under a 1080p profile). Qualities below the profile are not beyond:
// an allowed release still upgrades them.
func (p QualityProfile) Beyond(id QualityID) bool {
	if p.spec.Kind == domain.KindMusic {
		return false
	}
	best := 0
	for allowed := range p.rank {
		best = max(best, byID[allowed].Rank)
	}
	return byID[id].Rank > best // an unknown id ranks 0, below every profile
}

// Why a library file is over a profile's limits.
const (
	LimitAbove = "above" // its quality lies above the profile
	LimitSize  = "size"  // it is larger than the profile's ceiling
)

// OverLimits says why a library file is over the profile's limits ("" when
// it is not): its quality lies above the profile, or it is larger than the
// profile's ceiling for its kind.
func (p QualityProfile) OverLimits(f domain.LibraryFile) string {
	switch {
	case p.Beyond(QualityID(f.Quality)):
		return LimitAbove
	case p.OverCeiling(f.Item.Kind, f.Size):
		return LimitSize
	}
	return ""
}

// CurrentOf is a library file as the decision engine sees it.
func CurrentOf(f domain.LibraryFile) CurrentFile {
	return CurrentFile{Quality: QualityID(f.Quality), FormatScore: f.FormatScore, Group: f.Group, Revision: f.Revision,
		Size: f.Size, Replace: f.Replace}
}

// Bounds is the size range the profile allows for a quality at an item's
// runtime (0 = the kind's default runtime), its own ceiling included: the
// one limit every size check shares with the release decision.
func (p QualityProfile) Bounds(defs Definitions, id QualityID, kind domain.MediaKind, runtime int) SizeBounds {
	ceiling, _ := p.Ceiling(kind)
	return boundsWithin(p.Definition(defs, id), kind, runtime, ceiling)
}

// boundsWithin applies a definition like Bounds, then the profile's own
// ceiling (0 = none) when it is lower than both the definition and the kind
// ceiling; Limit says that it decided.
func boundsWithin(def QualityDefinition, kind domain.MediaKind, runtime int, ceiling int64) SizeBounds {
	b := Bounds(def, kind, runtime)
	if ceiling > 0 && b.Max > ceiling {
		b.Max, b.Limit, b.Ceiling = ceiling, true, false
		b.Preferred = min(b.Preferred, b.Max)
	}
	return b
}

// limitNote is appended to a size reason when the profile's ceiling decided.
func limitNote(b SizeBounds) string {
	return map[bool]string{true: " (your limit)"}[b.Limit]
}
