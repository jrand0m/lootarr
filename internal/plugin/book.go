// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import (
	"context"
	"time"
)

// ── book metadata ────────────────────────────────────────────────────────────

// BookAuthorRecord is an author as a book metadata provider reports it.
type BookAuthorRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortName  string `json:"sortName,omitempty"`
	Bio       string `json:"bio,omitempty"`
	BirthYear int    `json:"birthYear,omitempty"`
	DeathYear int    `json:"deathYear,omitempty"`
	PhotoID   string `json:"photoId,omitempty"`
	WorkCount int    `json:"workCount,omitempty"`
	TopWork   string `json:"topWork,omitempty"`
}

// BookWorkRecord is one work (a book whatever its editions).
type BookWorkRecord struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Subtitle       string     `json:"subtitle,omitempty"`
	AuthorIDs      []string   `json:"authorIds,omitempty"`
	AuthorNames    []string   `json:"authorNames,omitempty"`
	FirstYear      int        `json:"firstYear,omitempty"`
	FirstPublished *time.Time `json:"firstPublished,omitempty"`
	Series         string     `json:"series,omitempty"`
	SeriesPosition string     `json:"seriesPosition,omitempty"`
	Subjects       []string   `json:"subjects,omitempty"`
	Languages      []string   `json:"languages,omitempty"`
	PagesMedian    int        `json:"pagesMedian,omitempty"`
	EditionCount   int        `json:"editionCount,omitempty"`
	CoverID        string     `json:"coverId,omitempty"`
}

// BookEditionRecord is one published form of a work.
type BookEditionRecord struct {
	ID          string     `json:"id"`
	WorkID      string     `json:"workId"`
	Title       string     `json:"title,omitempty"`
	ISBN10      []string   `json:"isbn10,omitempty"`
	ISBN13      []string   `json:"isbn13,omitempty"`
	ASIN        string     `json:"asin,omitempty"`
	Format      string     `json:"format,omitempty"` // ebook | audiobook | "" (print or unknown)
	Languages   []string   `json:"languages,omitempty"`
	Publishers  []string   `json:"publishers,omitempty"`
	Published   *time.Time `json:"published,omitempty"`
	Pages       int        `json:"pages,omitempty"`
	DurationSec int        `json:"durationSec,omitempty"`
	Narrators   []string   `json:"narrators,omitempty"`
}

// BookQuery searches works by free text, or by title, author and ISBN.
type BookQuery struct {
	Text, Title, Author, ISBN string
	Limit                     int
}

// BookMetadata serves book lookups (Open Library first).
type BookMetadata interface {
	Tester
	SearchAuthors(ctx context.Context, name string) ([]BookAuthorRecord, error)
	SearchWorks(ctx context.Context, q BookQuery) ([]BookWorkRecord, error)
	Author(ctx context.Context, id string) (BookAuthorRecord, error)
	// AuthorWorks pages an author's works; next is "" after the last page.
	AuthorWorks(ctx context.Context, id, cursor string) (works []BookWorkRecord, next string, err error)
	Work(ctx context.Context, id string) (BookWorkRecord, error)
	Editions(ctx context.Context, workID string, limit int) ([]BookEditionRecord, error)
	// EditionByISBN answers ErrNotFound for an unknown ISBN.
	EditionByISBN(ctx context.Context, isbn string) (BookEditionRecord, BookWorkRecord, error)
	CoverURL(coverID string) string
}
