// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/plugin"
)

var (
	collectionTitle   = regexp.MustCompile(`(?i)\b(omnibus|box ?set|collected|complete works|books? \d+ ?(-|to|–) ?\d+)\b`)
	collectionSubject = regexp.MustCompile(`(?i)\b(collections?|antholog(y|ies))\b`)
	leadingArticle    = regexp.MustCompile(`(?i)^(the|a|an)\s+`)
)

// IsCollection reports whether a provider work gathers other works: its
// subjects say collection or anthology, or its title names an omnibus, a box
// set, collected or complete works, or a range of numbered books.
func IsCollection(r plugin.BookWorkRecord) bool {
	return collectionTitle.MatchString(r.Title) || slices.ContainsFunc(r.Subjects, collectionSubject.MatchString)
}

// SortTitle drops a leading article.
func SortTitle(title string) string {
	return leadingArticle.ReplaceAllString(strings.TrimSpace(title), "")
}

// Merged is one provider work to write; New is true when the library has
// no row for its Open Library id yet.
type Merged struct {
	Work domain.Work
	New  bool
}

// MergeWorks turns an author's provider works into the rows to write: one
// per Open Library id, a later entry whose title matches an earlier one (a
// duplicate or translation entry) folded away, the author's own id left out
// of the co-authors. Local works and aliases are never in the answer, so a
// write never touches them; an alias's id updates its row and is never
// created again.
func MergeWorks(authorOLID string, existing []domain.Work, recs []plugin.BookWorkRecord) []Merged {
	known, titles := map[string]bool{}, map[string]string{}
	for _, w := range existing {
		known[w.OLID] = w.OLID != ""
		if w.OLID != "" && w.AliasOf == 0 {
			titles[movies.Normalize(w.Title)] = w.OLID
		}
	}
	var out []Merged
	seen := map[string]bool{}
	for _, r := range recs {
		key := movies.Normalize(r.Title)
		if owner, dup := titles[key]; seen[r.ID] || (dup && owner != r.ID) {
			continue
		}
		seen[r.ID], titles[key] = true, r.ID
		out = append(out, Merged{Work: WorkOf(authorOLID, r), New: !known[r.ID]})
	}
	return out
}

// WorkOf turns a provider work into a library work.
func WorkOf(authorOLID string, r plugin.BookWorkRecord) domain.Work {
	others := slices.DeleteFunc(slices.Clone(r.AuthorIDs), func(id string) bool { return id == authorOLID })
	return domain.Work{OLID: r.ID, Title: r.Title, SortTitle: SortTitle(r.Title), FirstYear: r.FirstYear, PublishDate: r.FirstPublished,
		Series: r.Series, SeriesPosition: r.SeriesPosition, Collection: IsCollection(r), Languages: r.Languages, Pages: r.PagesMedian,
		CoverID: r.CoverID, OtherAuthors: others}
}

// OrderWorks sorts works by first year, unknown years last, then sort title.
func OrderWorks(ws []domain.Work) {
	slices.SortStableFunc(ws, func(a, b domain.Work) int {
		if (a.FirstYear == 0) != (b.FirstYear == 0) {
			return boolCmp(a.FirstYear == 0)
		}
		if a.FirstYear != b.FirstYear {
			return a.FirstYear - b.FirstYear
		}
		return strings.Compare(a.SortTitle, b.SortTitle)
	})
}

func boolCmp(first bool) int {
	if first {
		return 1
	}
	return -1
}

// IsPublished reports whether a work is out by now; a work without a date
// is old enough to have none.
func IsPublished(w domain.Work, now time.Time) bool {
	return w.PublishDate == nil || !w.PublishDate.After(now)
}

// ApplyMonitor is the one-time monitoring choice at add: all and future go
// through the metadata profile, selected names the works itself whatever
// the profile, none monitors nothing.
func ApplyMonitor(mode domain.BookMonitor, p domain.BookMetadataProfile, w domain.Work, selected map[string]bool, now time.Time) bool {
	switch mode {
	case domain.BookMonitorAll:
		return p.Allows(w)
	case domain.BookMonitorFuture:
		return p.Allows(w) && !IsPublished(w, now)
	case domain.BookMonitorSelected:
		return selected[w.OLID]
	}
	return false
}

// NewWorkMonitored says whether a work that appears on a refresh is
// monitored: all through the metadata profile, new only when it comes out
// after the author was added, none never.
func NewWorkMonitored(mode domain.NewWorksMode, p domain.BookMetadataProfile, w domain.Work, added time.Time) bool {
	switch mode {
	case domain.NewWorksAll:
		return p.Allows(w)
	case domain.NewWorksNew:
		return p.Allows(w) && w.PublishDate != nil && w.PublishDate.After(added)
	}
	return false
}

// UnitsFor are the wanted units of a work in the chosen formats.
func UnitsFor(formats []domain.BookFormat, monitored bool) []domain.BookUnit {
	out := make([]domain.BookUnit, len(formats))
	for i, f := range formats {
		out[i] = domain.BookUnit{Format: f, Wanted: true, Monitored: monitored}
	}
	return out
}

// PublishedUnits are the ids of monitored, wanted units whose work has a
// publish date that has passed.
func PublishedUnits(works []domain.Work, units []domain.BookUnit, now time.Time) []int64 {
	dated := map[int64]bool{}
	for _, w := range works {
		dated[w.ID] = w.PublishDate != nil && IsPublished(w, now)
	}
	var out []int64
	for _, u := range units {
		if u.Monitored && u.Wanted && dated[u.WorkID] {
			out = append(out, u.ID)
		}
	}
	return out
}
