// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
)

// IndexKey is the normalised author + title key the wanted index files a
// unit under.
func IndexKey(author, title string) string {
	return movies.Normalize(author) + "|" + movies.Normalize(title)
}

// IndexKeys are every key a release can name a work by: its editions'
// ISBNs, its Open Library ids and the author + title key.
func IndexKeys(a domain.Author, w domain.Work, eds []domain.Edition) []string {
	keys := []string{IndexKey(a.Name, w.Title)}
	if w.OLID != "" {
		keys = append(keys, w.OLID)
	}
	for _, e := range eds {
		for _, k := range []string{e.ISBN13, e.ISBN10, e.OLID} {
			if k != "" && !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// Matches reports whether a parsed book release names this work: an ISBN
// of one of its editions, or the author's name and the work's title (or
// its series-qualified title), each the same or nearly so.
func Matches(a domain.Author, w domain.Work, eds []domain.Edition, b parse.BookRelease) bool {
	if b.ISBN.Known && slices.ContainsFunc(eds, func(e domain.Edition) bool { return e.ISBN13 == b.ISBN.Value || e.ISBN10 == b.ISBN.Value }) {
		return true
	}
	return music.SameName(b.Author, a.Name) && slices.ContainsFunc(Titles(w), func(t string) bool { return music.SameName(b.Title, t) })
}

// Titles are the names a work is released under: its title and, in a
// series, the title qualified by series and position.
func Titles(w domain.Work) []string {
	if w.Series == "" {
		return []string{w.Title}
	}
	series := w.Series
	if w.SeriesPosition != "" {
		series += " " + w.SeriesPosition
	}
	return []string{w.Title, series + " - " + w.Title}
}

// UnitRequest searches one unit by author, title and year; the text form
// ("Author Title") serves indexers without book search, and the ISBN of an
// edition in the unit's format is sent where indexers take it.
func UnitRequest(a domain.Author, w domain.Work, u domain.BookUnit, eds []domain.Edition, origin domain.SearchOrigin) domain.SearchRequest {
	author, title := music.QueryText(a.Name), music.QueryText(w.Title)
	ids := map[string]string{"author": author, "title": title}
	for _, e := range eds {
		if e.Format == u.Format && e.ISBN13 != "" {
			ids["isbn"] = e.ISBN13
			break
		}
	}
	return domain.SearchRequest{Kind: domain.KindBook, Mode: domain.SearchBook, Text: strings.TrimSpace(author + " " + title),
		Titles: Titles(w), Year: w.FirstYear, IDs: ids, Origin: origin, ItemRefs: []domain.ItemRef{u.Ref()}}
}

// Target is a unit with what the decision needs about it.
type Target struct {
	Author    domain.Author
	Work      domain.Work
	Unit      domain.BookUnit
	Editions  []domain.Edition
	Current   *decide.CurrentFile
	Context   decide.Context
	Published bool // the work has come out
}

// Minutes is an audiobook unit's length from its editions (0 = unknown, the
// kind default applies).
func Minutes(t Target) int {
	for _, e := range t.Editions {
		if e.Format == t.Unit.Format && e.DurationSec > 0 {
			return (e.DurationSec + 59) / 60
		}
	}
	return 0
}

// Decide runs the shared engine for a unit and adds the book rules: the
// release must name this work, be in the unit's format, and a known file
// list must hold a file of that format; a collection is grabbed for one
// work only when the owner overrides.
func Decide(t Target, profile decide.QualityProfile, rel domain.Release) domain.Decision {
	item := decide.Item{Ref: t.Unit.Ref(), Monitored: t.Author.Monitored && t.Unit.Monitored && t.Unit.Wanted, Available: t.Published,
		RuntimeMinutes: Minutes(t), Current: t.Current, Profile: profile}
	d := decide.Decide(decide.Input{Release: rel, Parsed: parse.ParseRelease(rel.Title), Item: item, Context: t.Context})
	b := parse.ParseBook(rel.Title)
	for _, why := range []*domain.Reason{mismatch(t, b), wrongFormat(t.Unit.Format, b, rel.Categories), collection(t.Work, b),
		noFiles(t.Unit.Format, rel.FileList)} {
		if why != nil {
			d.Reasons = append(d.Reasons, *why)
		}
	}
	d.Accepted, d.Override = len(d.Reasons) == 0, domain.OverrideFor(d.Reasons)
	return d
}

func mismatch(t Target, b parse.BookRelease) *domain.Reason {
	if Matches(t.Author, t.Work, t.Editions, b) {
		return nil
	}
	return &domain.Reason{RuleID: "book.mismatch", Category: domain.ReasonPermanent, Summary: "Different book",
		Message: "release does not match " + t.Author.Name + " - " + t.Work.Title, Values: map[string]any{"author": b.Author, "title": b.Title}}
}

// ReleaseFormat is the format a release states by its title or, failing
// that, its categories (3030 audiobooks, 7000s books); ok is false when
// neither says.
func ReleaseFormat(b parse.BookRelease, categories []int) (domain.BookFormat, bool) {
	if b.Family.Known {
		return domain.BookFormat(b.Family.Value), true
	}
	for _, c := range categories {
		switch {
		case c == 3030:
			return domain.FormatAudiobook, true
		case c >= 7000 && c < 8000:
			return domain.FormatEbook, true
		}
	}
	return "", false
}

func wrongFormat(want domain.BookFormat, b parse.BookRelease, categories []int) *domain.Reason {
	got, ok := ReleaseFormat(b, categories)
	if !ok || got == want {
		return nil
	}
	return &domain.Reason{RuleID: "book.format", Category: domain.ReasonPermanent, Summary: "An " + string(got) + " release",
		Message: "the release is an " + string(got) + " and this is the " + string(want), Values: map[string]any{"format": got}}
}

func collection(w domain.Work, b parse.BookRelease) *domain.Reason {
	if !b.Collection || w.Collection {
		return nil
	}
	return &domain.Reason{RuleID: "book.collection", Category: domain.ReasonPreference, Summary: "A collection",
		Message: "the release gathers more than this book"}
}

// formatExts are the files a payload of each format is made of.
var formatExts = map[domain.BookFormat][]string{
	domain.FormatEbook:     {".epub", ".azw3", ".azw", ".mobi", ".pdf"},
	domain.FormatAudiobook: {".m4b", ".m4a", ".mp3", ".flac", ".aac", ".ogg", ".opus"},
}

// IsFormat reports whether a file name is a file of the format.
func IsFormat(name string, f domain.BookFormat) bool {
	return slices.Contains(formatExts[f], strings.ToLower(filepath.Ext(name)))
}

func noFiles(f domain.BookFormat, files []string) *domain.Reason {
	if len(files) == 0 || slices.ContainsFunc(files, func(n string) bool { return IsFormat(n, f) }) {
		return nil
	}
	return &domain.Reason{RuleID: "book.no-files", Category: domain.ReasonSafety, Summary: "No " + string(f) + " files inside",
		Message: "the release holds no " + string(f) + " files", Values: map[string]any{"files": files}}
}

// namedWorks are the live works whose title the release text holds.
func namedWorks(works []domain.Work, text string) map[int64]bool {
	named := map[int64]bool{}
	for _, w := range works {
		key := movies.Normalize(w.Title)
		named[w.ID] = w.AliasOf == 0 && key != "" && strings.Contains(text, key)
	}
	return named
}

// OmnibusUnits are the wanted units of one format of the author's works a
// collection release names by title, so one grab can fill each of them.
func OmnibusUnits(a domain.Author, works []domain.Work, units []domain.BookUnit, f domain.BookFormat, b parse.BookRelease) []domain.BookUnit {
	if !b.Collection || !music.SameName(b.Author, a.Name) {
		return nil
	}
	named := namedWorks(works, movies.Normalize(b.Title))
	var out []domain.BookUnit
	for _, u := range units {
		if u.Format == f && u.Wanted && named[u.WorkID] {
			out = append(out, u)
		}
	}
	return out
}
