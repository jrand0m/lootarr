// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Cand is a release a rescue search found, with its level and the key tried
// releases are remembered by.
type Cand struct {
	automation.Decided
	Level Level
	Key   string
}

// KeyOf identifies a release across searches: its info hash, else its title.
func KeyOf(rel domain.Release) string {
	if rel.InfoHash != "" {
		return strings.ToLower(rel.InfoHash)
	}
	return "title:" + strings.ToLower(rel.Title)
}

// Cands are the decided releases of a kind that were not tried yet.
func Cands(kind domain.MediaKind, ds []automation.Decided, tried []string) []Cand {
	var out []Cand
	for _, d := range ds {
		c := Cand{Decided: d, Level: LevelOf(kind, d.Decision), Key: KeyOf(d.Release)}
		if !slices.Contains(tried, c.Key) {
			out = append(out, c)
		}
	}
	return out
}

// Rules a rescue sets aside: a racing group keeps other downloads of the item
// queued on purpose, and a step-3 pick takes a quality the profile does not
// allow on the owner's word.
const (
	ruleQuality     = "quality.not_allowed"
	ruleInQueue     = "queue.in_queue"
	ruleQueueBetter = "queue.equal_or_better"
)

// only reports that every reason of a decision is one of rules.
func only(d domain.Decision, rules ...string) bool {
	for _, r := range d.Reasons {
		if !slices.Contains(rules, r.RuleID) {
			return false
		}
	}
	return true
}

// usable: accepted, or held back only by downloads already queued.
func usable(d domain.Decision) bool { return only(d, ruleInQueue, ruleQueueBetter) }

// Covers reports that refs include every link.
func Covers(links, refs []domain.ItemRef) bool {
	for _, l := range links {
		if !slices.Contains(refs, l) {
			return false
		}
	}
	return len(links) > 0
}

// SameShape reports a release of the same shape as the download it would
// replace, covering every item the download links: a movie, album or
// episode for the same one, a pack for a season or multi-season pack.
func SameShape(u Unit, links, refs []domain.ItemRef) bool {
	if !Covers(links, refs) {
		return false
	}
	if u.Kind == domain.KindTV && u.EpisodeID == 0 {
		return len(refs) > 1
	}
	return len(refs) == len(links)
}

// MoreSeeders picks the step-2 replacement: a usable release of the same
// shape at the current level or better, with at least one seeder and more
// than best; the most seeders win, ties by the usual rank.
func MoreSeeders(cands []Cand, u Unit, links []domain.ItemRef, cur Level, best int) (Cand, bool) {
	var pick Cand
	for _, c := range cands {
		ok := usable(c.Decision) && SameShape(u, links, c.Decision.ItemRefs) && c.Level.Rank >= cur.Rank &&
			c.Release.Seeders > max(best, 0)
		if ok && better(c, pick) {
			pick = c
		}
	}
	return pick, pick.Release.Seeders > 0
}

// better: more seeders, then the higher rank; a full tie keeps b.
func better(a, b Cand) bool {
	return cmp.Or(cmp.Compare(a.Release.Seeders, b.Release.Seeders), cmp.Compare(a.Decision.RankKey, b.Decision.RankKey)) > 0
}

// Option is a lower quality level on offer with its best-seeded release.
type Option struct {
	Level   Level `json:"level"`
	Seeders int   `json:"seeders"`
	Cand    Cand  `json:"-"`
}

// MaxOptions is how many lower levels the question offers.
const MaxOptions = 4

// Lower lists the step-3 options: per level below the current one, the
// best-seeded release of the same shape whose only rejections are its
// quality or the queue, best level first, at most MaxOptions.
func Lower(cands []Cand, u Unit, links []domain.ItemRef, cur Level) []Option {
	best := map[int]Cand{}
	for _, c := range cands {
		ok := only(c.Decision, ruleQuality, ruleInQueue, ruleQueueBetter) && SameShape(u, links, c.Decision.ItemRefs) &&
			c.Level.Rank < cur.Rank && c.Release.Seeders > 0
		if b, seen := best[c.Level.Rank]; ok && (!seen || better(c, b)) {
			best[c.Level.Rank] = c
		}
	}
	var out []Option
	for _, c := range best {
		out = append(out, Option{Level: c.Level, Seeders: c.Release.Seeders, Cand: c})
	}
	slices.SortFunc(out, func(a, b Option) int { return cmp.Compare(b.Level.Rank, a.Level.Rank) })
	return out[:min(len(out), MaxOptions)]
}

// GrabMode says whether a listed release may be grabbed by hand.
type GrabMode string

// Grab modes.
const (
	GrabAllowed GrabMode = "allowed"
	GrabConfirm GrabMode = "confirm"
	GrabNever   GrabMode = "never"
)

// ModeOf is how a decided release may be grabbed from the list.
func ModeOf(d domain.Decision) GrabMode {
	if usable(d) || d.Override == domain.OverrideAllowed || d.Override == "" {
		return GrabAllowed
	}
	return GrabMode(d.Override)
}

// Line is one release of the step-4 list.
type Line struct {
	ReleaseID   string   `json:"releaseId"`
	Title       string   `json:"title"`
	Quality     string   `json:"quality"`
	Level       string   `json:"level"`
	Size        int64    `json:"size"`
	Seeders     int      `json:"seeders"`
	Indexer     string   `json:"indexer"`
	AgeDays     int      `json:"ageDays"`
	Accepted    bool     `json:"accepted"`
	Reason      string   `json:"reason,omitempty"`
	MoreReasons int      `json:"moreReasons"`
	Grab        GrabMode `json:"grab"`
	CoversAll   bool     `json:"coversAll"`
}

// Limits of the list.
const (
	MaxLines = 50
	PageSize = 5
	MaxTitle = 120
)

// Others builds the step-4 list: releases that may be grabbed first, then
// by seeders, most first; at most MaxLines.
func Others(cands []Cand, links []domain.ItemRef, now time.Time) []Line {
	out := make([]Line, 0, len(cands))
	for _, c := range cands {
		out = append(out, lineOf(c, links, now))
	}
	slices.SortStableFunc(out, func(a, b Line) int {
		return cmp.Or(cmp.Compare(modeRank[a.Grab], modeRank[b.Grab]), cmp.Compare(b.Seeders, a.Seeders))
	})
	return out[:min(len(out), MaxLines)]
}

// modeRank puts releases that may not be grabbed last.
var modeRank = map[GrabMode]int{GrabNever: 1}

func lineOf(c Cand, links []domain.ItemRef, now time.Time) Line {
	rel, d := c.Release, c.Decision
	l := Line{ReleaseID: rel.ID, Title: cut(rel.Title, MaxTitle), Quality: d.Quality, Level: c.Level.Name, Size: rel.Size,
		Seeders: rel.Seeders, AgeDays: ageDays(rel.PublishedAt, now), Accepted: d.Accepted, Grab: ModeOf(d),
		CoversAll: Covers(links, d.ItemRefs)}
	if len(rel.Indexers) > 0 {
		l.Indexer = string(rel.Indexers[0].Key)
	}
	if len(d.Reasons) > 0 {
		l.Reason, l.MoreReasons = cmp.Or(d.Reasons[0].Summary, d.Reasons[0].Message), len(d.Reasons)-1
	}
	return l
}

func ageDays(at, now time.Time) int {
	if at.IsZero() {
		return 0
	}
	return int(now.Sub(at) / (24 * time.Hour))
}

// cut shortens s to at most n characters, ending in an ellipsis.
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Page is one page of lines (1-based; out of range clamps) and the page
// count.
func Page(lines []Line, page int) ([]Line, int, int) {
	pages := max((len(lines)+PageSize-1)/PageSize, 1)
	page = min(max(page, 1), pages)
	from := (page - 1) * PageSize
	return lines[from:min(from+PageSize, len(lines))], page, pages
}
