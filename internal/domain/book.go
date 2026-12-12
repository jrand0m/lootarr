// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"fmt"
	"slices"
	"time"
)

// Item reference variants of the book kind. A wanted unit (a work in one
// format) carries its format as the variant.
const (
	VariantAuthor = "author"
	VariantWork   = "work"
)

// BookFormat is the wanted dimension of a work: an ebook or an audiobook.
type BookFormat string

const (
	FormatEbook     BookFormat = "ebook"
	FormatAudiobook BookFormat = "audiobook"
)

// BookFormats lists every format in display order.
var BookFormats = []BookFormat{FormatEbook, FormatAudiobook}

// ParseBookFormat validates outside input.
func ParseBookFormat(s string) (BookFormat, error) {
	if f := BookFormat(s); slices.Contains(BookFormats, f) {
		return f, nil
	}
	return "", fmt.Errorf("format %q must be ebook or audiobook", s)
}

// NewWorksMode says which works that appear on a refresh are monitored.
type NewWorksMode = MonitorNewItems

const (
	NewWorksAll  = MonitorNewItemsAll
	NewWorksNew  = MonitorNewItemsNew
	NewWorksNone = MonitorNewItemsNone
)

// ParseNewWorksMode validates outside input; "" means all.
func ParseNewWorksMode(s string) (NewWorksMode, error) { return ParseMonitorNewItems(s) }

// BookMonitor is the one-time monitoring choice when an author is added.
type BookMonitor string

const (
	BookMonitorAll      BookMonitor = "all"
	BookMonitorFuture   BookMonitor = "future"
	BookMonitorNone     BookMonitor = "none"
	BookMonitorSelected BookMonitor = "selected"
)

// ParseBookMonitor validates outside input; "" means all.
func ParseBookMonitor(s string) (BookMonitor, error) {
	switch m := BookMonitor(s); m {
	case "":
		return BookMonitorAll, nil
	case BookMonitorAll, BookMonitorFuture, BookMonitorNone, BookMonitorSelected:
		return m, nil
	}
	return "", fmt.Errorf("monitor %q must be all, future, none or selected", s)
}

// Author is a followed book author.
type Author struct {
	ID               int64        `json:"id"`
	OLID             string       `json:"olId"`
	Name             string       `json:"name"`
	SortName         string       `json:"sortName"`
	RootFolder       string       `json:"rootFolder"`
	Path             string       `json:"path"`
	EbookProfile     string       `json:"ebookProfile"`
	AudiobookProfile string       `json:"audiobookProfile"`
	MetadataProfile  string       `json:"metadataProfile"`
	NewWorks         NewWorksMode `json:"newWorks"`
	Monitored        bool         `json:"monitored"`
	Tags             []string     `json:"tags"`
	AddedAt          time.Time    `json:"addedAt"`
	RefreshedAt      time.Time    `json:"refreshedAt"`
	NextRefresh      time.Time    `json:"nextRefresh"`
}

// Ref is the author-level item reference.
func (a Author) Ref() ItemRef { return ItemRef{Kind: KindBook, ID: a.ID, Variant: VariantAuthor} }

// EventItem snapshots the author for an event envelope.
func (a Author) EventItem() EventItem { return EventItem{Ref: a.Ref(), Title: a.Name, Tags: a.Tags} }

// ProfileFor names the author's quality profile of one format.
func (a Author) ProfileFor(f BookFormat) string {
	switch f {
	case FormatAudiobook:
		return a.AudiobookProfile
	default:
		return a.EbookProfile
	}
}

// Work is one book of an author, whatever its editions.
type Work struct {
	ID                int64      `json:"id"`
	AuthorID          int64      `json:"authorId"`
	OLID              string     `json:"olId"`
	Local             bool       `json:"local"`
	Title             string     `json:"title"`
	SortTitle         string     `json:"sortTitle"`
	FirstYear         int        `json:"firstYear"`
	PublishDate       *time.Time `json:"publishDate"`
	Series            string     `json:"series"`
	SeriesPosition    string     `json:"seriesPosition"`
	Collection        bool       `json:"collection"`
	Languages         []string   `json:"languages"`
	Pages             int        `json:"pages"`
	CoverID           string     `json:"coverId"`
	OtherAuthors      []string   `json:"otherAuthors"`
	AliasOf           int64      `json:"aliasOf,omitempty"`
	EditionsFetchedAt time.Time  `json:"editionsFetchedAt"`
}

// Ref is the work-level item reference.
func (w Work) Ref() ItemRef { return ItemRef{Kind: KindBook, ID: w.ID, Variant: VariantWork} }

// EventItem snapshots the work for an event envelope, named after its author.
func (w Work) EventItem(author string) EventItem { return namedAfter(w.Ref(), author, w.Title) }

// BookUnit is the wanted unit of the book kind: one work in one format.
type BookUnit struct {
	ID                 int64      `json:"id"`
	WorkID             int64      `json:"workId"`
	Format             BookFormat `json:"format"`
	Wanted             bool       `json:"wanted"`
	Monitored          bool       `json:"monitored"`
	Pin                PinReason  `json:"pinReason,omitempty"`
	EditionID          int64      `json:"editionId,omitempty"`
	AvailablePublished bool       `json:"availablePublished"`
}

// Ref is the unit's item reference; library files of books point at units.
func (u BookUnit) Ref() ItemRef { return ItemRef{Kind: KindBook, ID: u.ID, Variant: string(u.Format)} }

// Pinned reports whether profile changes leave the unit alone.
func (u BookUnit) Pinned() bool { return u.Pin != PinNone }

// Edition is one published form of a work.
type Edition struct {
	ID          int64      `json:"id"`
	WorkID      int64      `json:"workId"`
	OLID        string     `json:"olId"`
	Local       bool       `json:"local"`
	ISBN10      string     `json:"isbn10,omitempty"`
	ISBN13      string     `json:"isbn13,omitempty"`
	ASIN        string     `json:"asin,omitempty"`
	Format      BookFormat `json:"format"` // "" = print or unknown
	Language    string     `json:"language,omitempty"`
	Publisher   string     `json:"publisher,omitempty"`
	PublishDate *time.Time `json:"publishDate,omitempty"`
	Pages       int        `json:"pages,omitempty"`
	DurationSec int        `json:"durationSec,omitempty"`
	Narrator    string     `json:"narrator,omitempty"`
}

// BookFile links a library file to the unit it belongs to.
type BookFile struct {
	FileID    int64 `json:"fileId"`
	UnitID    int64 `json:"unitId"`
	EditionID int64 `json:"editionId,omitempty"`
	Part      int   `json:"part"` // 0 = single file
}

// MetadataProfileNone is the built-in profile that monitors nothing on its own.
const MetadataProfileNone = "none"

// BookMetadataProfile filters which works are monitored automatically.
type BookMetadataProfile struct {
	Key                string   `json:"key"`
	Name               string   `json:"name"`
	MinPages           int      `json:"minPages"`
	Languages          []string `json:"languages"`
	ExcludeCollections bool     `json:"excludeCollections"`
	Builtin            bool     `json:"builtin"`
}

// Allows reports whether the profile monitors a work by itself. Unknown page
// counts and languages pass; the none profile allows nothing.
func (p BookMetadataProfile) Allows(w Work) bool {
	switch {
	case p.Key == MetadataProfileNone:
		return false
	case p.ExcludeCollections && w.Collection:
		return false
	case w.Pages > 0 && w.Pages < p.MinPages:
		return false
	}
	return len(p.Languages) == 0 || len(w.Languages) == 0 ||
		slices.ContainsFunc(w.Languages, func(l string) bool { return slices.Contains(p.Languages, l) })
}
