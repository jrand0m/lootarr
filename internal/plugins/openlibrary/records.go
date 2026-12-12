// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package openlibrary

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
)

type authorSearchDoc struct {
	Docs []struct {
		Key       string `json:"key"`
		Name      string `json:"name"`
		BirthDate string `json:"birth_date"`
		DeathDate string `json:"death_date"`
		TopWork   string `json:"top_work"`
		WorkCount int    `json:"work_count"`
	} `json:"docs"`
}

type workSearchDoc struct {
	Docs []struct {
		Key          string   `json:"key"`
		Title        string   `json:"title"`
		Subtitle     string   `json:"subtitle"`
		AuthorKey    []string `json:"author_key"`
		AuthorName   []string `json:"author_name"`
		FirstYear    int      `json:"first_publish_year"`
		Language     []string `json:"language"`
		PagesMedian  int      `json:"number_of_pages_median"`
		EditionCount int      `json:"edition_count"`
		Cover        int      `json:"cover_i"`
		Subject      []string `json:"subject"`
	} `json:"docs"`
}

// text is a field Open Library writes either as a string or as {"value": …}.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = text(s)
		return nil
	}
	var v struct {
		Value string `json:"value"`
	}
	err := json.Unmarshal(b, &v)
	*t = text(v.Value)
	return err
}

type keyRef struct {
	Key string `json:"key"`
}

type authorDoc struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	PersonalName string `json:"personal_name"`
	BirthDate    string `json:"birth_date"`
	DeathDate    string `json:"death_date"`
	Bio          text   `json:"bio"`
	Photos       []int  `json:"photos"`
}

type workDoc struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	FirstDate string `json:"first_publish_date"`
	Authors   []struct {
		Author keyRef `json:"author"`
	} `json:"authors"`
	Subjects []string `json:"subjects"`
	Covers   []int    `json:"covers"`
	Series   []string `json:"series"`
}

type worksPage struct {
	Size    int       `json:"size"`
	Entries []workDoc `json:"entries"`
}

type editionDoc struct {
	Key            string   `json:"key"`
	Works          []keyRef `json:"works"`
	Title          string   `json:"title"`
	ISBN10         []string `json:"isbn_10"`
	ISBN13         []string `json:"isbn_13"`
	PhysicalFormat string   `json:"physical_format"`
	Identifiers    struct {
		Amazon []string `json:"amazon"`
	} `json:"identifiers"`
	Languages    []keyRef `json:"languages"`
	Publishers   []string `json:"publishers"`
	PublishDate  string   `json:"publish_date"`
	Pages        int      `json:"number_of_pages"`
	Contributors []struct {
		Role string `json:"role"`
		Name string `json:"name"`
	} `json:"contributors"`
}

type editionsPage struct {
	Entries []editionDoc `json:"entries"`
}

// id is the last path segment of an Open Library key ("/works/OL1W" → "OL1W").
func id(key string) string { return key[strings.LastIndex(key, "/")+1:] }

func cover(ids []int) string {
	if len(ids) == 0 || ids[0] <= 0 {
		return ""
	}
	return strconv.Itoa(ids[0])
}

func (d authorDoc) record() plugin.BookAuthorRecord {
	rec := plugin.BookAuthorRecord{ID: id(d.Key), Name: d.Name, SortName: d.PersonalName, Bio: string(d.Bio),
		BirthYear: year(d.BirthDate), DeathYear: year(d.DeathDate), PhotoID: cover(d.Photos)}
	if rec.SortName == "" {
		rec.SortName = d.Name
	}
	return rec
}

func (d workDoc) record() plugin.BookWorkRecord {
	rec := plugin.BookWorkRecord{ID: id(d.Key), Title: d.Title, Subtitle: d.Subtitle, FirstPublished: Date(d.FirstDate),
		Subjects: d.Subjects, CoverID: cover(d.Covers)}
	rec.FirstYear = year(d.FirstDate)
	for _, a := range d.Authors {
		rec.AuthorIDs = append(rec.AuthorIDs, id(a.Author.Key))
	}
	if len(d.Series) > 0 {
		rec.Series, rec.SeriesPosition = series(d.Series[0])
	}
	return rec
}

var seriesPos = regexp.MustCompile(`^(.*?)\s*(?:#|;|,\s*(?:book|vol\.?|volume)\s*)\s*([0-9]+(?:\.[0-9]+)?)\s*$`)

// series splits "Name #2" (or "Name ; 2", "Name, book 2") into name and position.
func series(s string) (string, string) {
	if m := seriesPos.FindStringSubmatch(s); m != nil {
		return m[1], m[2]
	}
	return strings.TrimSpace(s), ""
}

func (d editionDoc) record() plugin.BookEditionRecord {
	rec := plugin.BookEditionRecord{ID: id(d.Key), Title: d.Title, ISBN10: d.ISBN10, ISBN13: d.ISBN13,
		Format: FormatOf(d.PhysicalFormat), Publishers: d.Publishers, Published: Date(d.PublishDate), Pages: d.Pages}
	if len(d.Works) > 0 {
		rec.WorkID = id(d.Works[0].Key)
	}
	if len(d.Identifiers.Amazon) > 0 {
		rec.ASIN = d.Identifiers.Amazon[0]
	}
	for _, l := range d.Languages {
		rec.Languages = append(rec.Languages, id(l.Key))
	}
	for _, c := range d.Contributors {
		if strings.Contains(strings.ToLower(c.Role), "narrat") {
			rec.Narrators = append(rec.Narrators, c.Name)
		}
	}
	return rec
}

// FormatOf maps an edition's physical format text to ebook, audiobook or "".
func FormatOf(physical string) string {
	p := strings.ToLower(physical)
	switch {
	case containsAny(p, "audio", "mp3", "cd"):
		return "audiobook"
	case containsAny(p, "ebook", "e-book", "electronic", "epub", "kindle"):
		return "ebook"
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

var yearRe = regexp.MustCompile(`\b(1[0-9]{3}|20[0-9]{2})\b`)

func year(s string) int {
	n, _ := strconv.Atoi(yearRe.FindString(s))
	return n
}

var dateLayouts = []string{time.DateOnly, "January 2, 2006", "Jan 2, 2006", "2 January 2006", "January 2006", "2006-01"}

// Date reads Open Library's free-text dates as the earliest day they can
// mean; a bare year anywhere in the text counts. nil when there is none.
func Date(s string) *time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	if y := year(s); y > 0 {
		t := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
		return &t
	}
	return nil
}

// SearchAuthors searches authors by name.
func (c *Client) SearchAuthors(ctx context.Context, name string) ([]plugin.BookAuthorRecord, error) {
	var doc authorSearchDoc
	if err := c.getJSON(ctx, "/search/authors.json", url.Values{"q": {name}, "limit": {strconv.Itoa(searchLimit)}}, &doc); err != nil {
		return nil, err
	}
	out := make([]plugin.BookAuthorRecord, len(doc.Docs))
	for i, d := range doc.Docs {
		out[i] = plugin.BookAuthorRecord{ID: id(d.Key), Name: d.Name, BirthYear: year(d.BirthDate), DeathYear: year(d.DeathDate),
			TopWork: d.TopWork, WorkCount: d.WorkCount}
	}
	return out, nil
}

const workFields = "key,title,subtitle,author_key,author_name,first_publish_year,language,number_of_pages_median,edition_count,cover_i,subject"

// SearchWorks searches works by free text, or by title, author and ISBN.
func (c *Client) SearchWorks(ctx context.Context, q plugin.BookQuery) ([]plugin.BookWorkRecord, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	vals := url.Values{"fields": {workFields}, "limit": {strconv.Itoa(limit)}}
	for k, v := range map[string]string{"q": q.Text, "title": q.Title, "author": q.Author, "isbn": q.ISBN} {
		if v != "" {
			vals.Set(k, v)
		}
	}
	var doc workSearchDoc
	if err := c.getJSON(ctx, "/search.json", vals, &doc); err != nil {
		return nil, err
	}
	out := make([]plugin.BookWorkRecord, len(doc.Docs))
	for i, d := range doc.Docs {
		out[i] = plugin.BookWorkRecord{ID: id(d.Key), Title: d.Title, Subtitle: d.Subtitle, AuthorIDs: d.AuthorKey,
			AuthorNames: d.AuthorName, FirstYear: d.FirstYear, Languages: d.Language, PagesMedian: d.PagesMedian,
			EditionCount: d.EditionCount, CoverID: cover([]int{d.Cover}), Subjects: d.Subject}
	}
	return out, nil
}

// Author returns one author.
func (c *Client) Author(ctx context.Context, authorID string) (plugin.BookAuthorRecord, error) {
	return getRecord[authorDoc](ctx, c, "/authors/"+url.PathEscape(authorID)+".json")
}

// getRecord reads one document at path and answers its record.
func getRecord[D interface{ record() R }, R any](ctx context.Context, c *Client, path string) (R, error) {
	var doc D
	if err := c.getJSON(ctx, path, nil, &doc); err != nil {
		var zero R
		return zero, err
	}
	return doc.record(), nil
}

// AuthorWorks returns one page of an author's works. The cursor carries the
// next offset and the pages served so far; it is "" after the size the
// service reports or after the page cap.
func (c *Client) AuthorWorks(ctx context.Context, authorID, cursor string) ([]plugin.BookWorkRecord, string, error) {
	off, pages, _ := strings.Cut(cursor, ".")
	offset, _ := strconv.Atoi(off)
	served, _ := strconv.Atoi(pages)
	var page worksPage
	q := url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}}
	if err := c.getJSON(ctx, "/authors/"+url.PathEscape(authorID)+"/works.json", q, &page); err != nil {
		return nil, "", err
	}
	out := make([]plugin.BookWorkRecord, len(page.Entries))
	for i, d := range page.Entries {
		out[i] = d.record()
	}
	next, served := offset+len(out), served+1
	if len(out) == 0 || next >= page.Size || served >= maxPages {
		return out, "", nil
	}
	return out, strconv.Itoa(next) + "." + strconv.Itoa(served), nil
}

// Work returns one work.
func (c *Client) Work(ctx context.Context, workID string) (plugin.BookWorkRecord, error) {
	return getRecord[workDoc](ctx, c, "/works/"+url.PathEscape(workID)+".json")
}

// Editions returns up to limit (at most 200) editions of a work.
func (c *Client) Editions(ctx context.Context, workID string, limit int) ([]plugin.BookEditionRecord, error) {
	limit = min(max(limit, 1), maxEditions)
	var page editionsPage
	q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {"0"}}
	if err := c.getJSON(ctx, "/works/"+url.PathEscape(workID)+"/editions.json", q, &page); err != nil {
		return nil, err
	}
	out := make([]plugin.BookEditionRecord, 0, len(page.Entries))
	for _, d := range page.Entries[:min(len(page.Entries), limit)] {
		out = append(out, d.record())
	}
	return out, nil
}

// EditionByISBN returns the edition with an ISBN and its work; an unknown
// ISBN answers plugin.ErrNotFound.
func (c *Client) EditionByISBN(ctx context.Context, isbn string) (plugin.BookEditionRecord, plugin.BookWorkRecord, error) {
	var doc editionDoc
	if err := c.getJSON(ctx, "/isbn/"+url.PathEscape(isbn)+".json", nil, &doc); err != nil {
		return plugin.BookEditionRecord{}, plugin.BookWorkRecord{}, err
	}
	ed := doc.record()
	if ed.WorkID == "" {
		return ed, plugin.BookWorkRecord{}, plugin.Errorf(plugin.ClassParse, "openlibrary edition %s names no work", ed.ID)
	}
	work, err := c.Work(ctx, ed.WorkID)
	return ed, work, err
}
