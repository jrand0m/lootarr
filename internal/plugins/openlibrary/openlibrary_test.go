// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package openlibrary

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugin/conformance"
)

type fake struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []*http.Request
	busy int
}

func newFake(t *testing.T) *fake {
	f := &fake{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

var routes = map[string]string{
	"/search/authors.json":           "search_authors.json",
	"/search.json":                   "search_works.json",
	"/authors/OL100A.json":           "author.json",
	"/works/OL200W.json":             "work.json",
	"/works/OL200W/editions.json":    "editions.json",
	"/books/OL300M.json":             "isbn_edition.json",
	"/authors/OL100A/works.json?0":   "works_0.json",
	"/authors/OL100A/works.json?2":   "works_1.json",
	"/authors/OL100A/works.json?4":   "works_2.json",
	"/authors/OLBIGA/works.json?any": "",
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	busy := f.busy > 0
	f.busy--
	f.mu.Unlock()
	q := r.URL.Query()
	switch {
	case busy:
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	case q.Get("q") == "huge":
		_, _ = w.Write([]byte(`{"docs":[` + strings.Repeat(" ", maxJSON) + `]}`))
	case q.Get("q") == "garbage":
		_, _ = w.Write([]byte(`{`))
	case r.URL.Path == "/isbn/9780306406157.json":
		http.Redirect(w, r, "/books/OL300M.json", http.StatusFound)
	case r.URL.Path == "/authors/OLBIGA/works.json":
		_, _ = w.Write([]byte(`{"size": 1000000, "entries": [{"key": "/works/OL1W", "title": "Again"}]}`))
	case strings.HasSuffix(r.URL.Path, "/works.json"):
		serveFile(w, routes[r.URL.Path+"?"+q.Get("offset")])
	default:
		serveFile(w, routes[r.URL.Path])
	}
}

func serveFile(w http.ResponseWriter, name string) {
	body, err := os.ReadFile("testdata/" + name)
	if name == "" || err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write(body)
}

func (f *fake) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.reqs) }

func (f *fake) last() *http.Request { f.mu.Lock(); defer f.mu.Unlock(); return f.reqs[len(f.reqs)-1] }

func newClient(t *testing.T, base string, rate float64) *Client {
	t.Helper()
	p, err := New(plugin.Instance{Key: "ol", Settings: plugin.Settings{"baseUrl": base, "requestsPerSecond": rate,
		"contact": "ops@example.invalid", "coversUrl": "https://covers.example"}, Env: conformance.Env(http.DefaultClient)})
	if err != nil {
		t.Fatal(err)
	}
	return p.(*Client)
}

func TestManifestAndErrorMapping(t *testing.T) {
	reg, ok := plugin.Default.Get(ID)
	if !ok {
		t.Fatal("openlibrary not registered")
	}
	conformance.Manifest(t, reg.Manifest, plugin.KindMetadata)
	if reg.Manifest.Capabilities[0] != "books" {
		t.Fatalf("capabilities %v", reg.Manifest.Capabilities)
	}
	keys := map[string]any{}
	for _, f := range reg.Manifest.Settings {
		keys[f.Key] = f.Default
	}
	if keys["baseUrl"] != defaultBase || keys["coversUrl"] != defaultCovers || keys["requestsPerSecond"] != 1 || keys["refreshDays"] != 30 || keys["contact"] != defaultContact {
		t.Fatalf("settings %v", keys)
	}
	conformance.ErrorMapping(t, func(url string) plugin.Tester { return newClient(t, url, 50) },
		conformance.ErrorCase{Name: "garbage", Want: plugin.ClassParse, Handler: func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("{"))
		}})
}

func TestConformance(t *testing.T) {
	f := newFake(t)
	conformance.BookMetadata(t, newClient(t, f.srv.URL, 1000), conformance.BookCase{Author: "Ada Quill",
		ISBN: "9780306406157", UnknownISBN: "9780000000002"})
}

func TestSettings(t *testing.T) {
	if _, err := New(plugin.Instance{Settings: plugin.Settings{"baseUrl": "ftp://x"}}); plugin.ClassOf(err) != plugin.ClassConfig {
		t.Fatalf("bad base url: %v", err)
	}
	if _, err := New(plugin.Instance{Settings: plugin.Settings{"coversUrl": "nope"}}); plugin.ClassOf(err) != plugin.ClassConfig {
		t.Fatalf("bad covers url: %v", err)
	}
	p, err := New(plugin.Instance{Settings: plugin.Settings{"requestsPerSecond": 5}})
	c := p.(*Client)
	if err != nil || c.base != defaultBase || c.interval != time.Second || c.ua != "lootarr/"+version()+" ("+defaultContact+")" {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	if got := newClient(t, "http://mirror.example", 4).interval; got != 250*time.Millisecond {
		t.Fatalf("a mirror uses its own rate: %s", got)
	}
	if got := newClient(t, "https://openlibrary.org", 10).interval; got != time.Second {
		t.Fatalf("the public service stays at one request per second: %s", got)
	}
	if version() != "dev" {
		t.Fatalf("an unstamped build names itself dev: %q", version())
	}
	if RefreshDays(plugin.Settings{}) != 30 || RefreshDays(plugin.Settings{"refreshDays": 7}) != 7 ||
		RefreshDays(plugin.Settings{"refreshDays": 7.0}) != 7 || RefreshDays(plugin.Settings{"refreshDays": 0}) != 30 {
		t.Fatal("refresh days")
	}
}

func TestUserAgentAndSharedPacer(t *testing.T) {
	f := newFake(t)
	a, b := newClient(t, f.srv.URL, 10), newClient(t, f.srv.URL, 10)
	start := time.Now()
	for _, c := range []*Client{a, b, a} {
		if _, err := c.SearchAuthors(context.Background(), "ada"); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 190*time.Millisecond {
		t.Fatalf("three requests at 10/s on one host took %s", took)
	}
	if ua := f.last().Header.Get("User-Agent"); !strings.HasPrefix(ua, "lootarr/") || !strings.Contains(ua, "ops@example.invalid") {
		t.Fatalf("user agent %q", ua)
	}
}

func TestSearch(t *testing.T) {
	f := newFake(t)
	c := newClient(t, f.srv.URL, 1000)
	authors, err := c.SearchAuthors(context.Background(), "ada quill")
	if err != nil || len(authors) != 2 || authors[0] != (plugin.BookAuthorRecord{ID: "OL100A", Name: "Ada Quill", BirthYear: 1950,
		TopWork: "Glass Rivers", WorkCount: 6}) {
		t.Fatalf("%+v %v", authors, err)
	}
	if q := f.last().URL.Query(); q.Get("q") != "ada quill" || q.Get("limit") != "20" {
		t.Fatalf("query %v", q)
	}
	works, err := c.SearchWorks(context.Background(), plugin.BookQuery{Title: "Glass Rivers", Author: "Ada Quill"})
	w := works[0]
	if err != nil || w.ID != "OL200W" || w.Subtitle != "A Novel" || w.AuthorIDs[0] != "OL100A" || w.AuthorNames[0] != "Ada Quill" ||
		w.FirstYear != 1998 || w.Languages[1] != "fre" || w.PagesMedian != 312 || w.EditionCount != 9 || w.CoverID != "4401" || w.Subjects[1] != "Rivers" {
		t.Fatalf("%+v %v", works, err)
	}
	q := f.last().URL.Query()
	if q.Get("title") != "Glass Rivers" || q.Get("author") != "Ada Quill" || q.Get("q") != "" || !strings.Contains(q.Get("fields"), "cover_i") {
		t.Fatalf("query %v", q)
	}
	for in, key := range map[plugin.BookQuery]string{{Text: "rivers"}: "q", {ISBN: "9780306406157"}: "isbn"} {
		if _, err := c.SearchWorks(context.Background(), in); err != nil || f.last().URL.Query().Get(key) == "" {
			t.Fatalf("%+v: %v %v", in, err, f.last().URL.Query())
		}
	}
	if _, err := c.SearchWorks(context.Background(), plugin.BookQuery{Text: "x", Limit: 5}); err != nil || f.last().URL.Query().Get("limit") != "5" {
		t.Fatal("limit")
	}
}

func TestAuthorAndWorks(t *testing.T) {
	f := newFake(t)
	c := newClient(t, f.srv.URL, 1000)
	a, err := c.Author(context.Background(), "OL100A")
	if err != nil || a.Name != "Ada Quill" || a.SortName != "Quill, Ada" || a.Bio != "Ada Quill writes about water." || a.BirthYear != 1950 || a.PhotoID != "77" {
		t.Fatalf("%+v %v", a, err)
	}
	var all []plugin.BookWorkRecord
	cursor := ""
	for {
		page, next, err := c.AuthorWorks(context.Background(), "OL100A", cursor)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page...)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(all) != 6 || all[0].FirstYear != 1998 || all[0].FirstPublished.Month() != time.June || all[1].AuthorIDs[1] != "OL150A" ||
		all[3].Subjects[0] != "Collections" || all[0].CoverID != "4401" || all[5].FirstPublished != nil {
		t.Fatalf("%+v", all)
	}
	n := f.count()
	cursor = ""
	pages := 0
	for {
		_, next, err := c.AuthorWorks(context.Background(), "OLBIGA", cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		if next == "" {
			break
		}
		cursor = next
	}
	if pages != maxPages || f.count()-n != maxPages {
		t.Fatalf("paging stops at %d pages: %d", maxPages, pages)
	}
	w, err := c.Work(context.Background(), "OL200W")
	if err != nil || w.Title != "Glass Rivers" || w.Series != "Water Cycle" || w.SeriesPosition != "2" || w.AuthorIDs[0] != "OL100A" || w.FirstYear != 1998 {
		t.Fatalf("%+v %v", w, err)
	}
	if _, err := c.Work(context.Background(), "OL999W"); !errors.Is(err, plugin.ErrNotFound) {
		t.Fatalf("missing work: %v", err)
	}
}

func TestEditionsAndISBN(t *testing.T) {
	f := newFake(t)
	c := newClient(t, f.srv.URL, 1000)
	eds, err := c.Editions(context.Background(), "OL200W", 500)
	if err != nil || len(eds) != 3 {
		t.Fatalf("%+v %v", eds, err)
	}
	if q := f.last().URL.Query(); q.Get("limit") != "200" {
		t.Fatalf("editions are capped at 200: %v", q)
	}
	print, ebook, audio := eds[0], eds[1], eds[2]
	if print.Format != "" || print.ISBN10[0] != "0306406152" || print.Languages[0] != "eng" || print.Publishers[0] != "Harbor Press" ||
		print.Pages != 312 || print.WorkID != "OL200W" || print.Published.Year() != 1998 {
		t.Fatalf("print %+v", print)
	}
	if ebook.Format != "ebook" || ebook.ASIN != "B000TESTAS" || ebook.Published.Day() != 4 {
		t.Fatalf("ebook %+v", ebook)
	}
	if audio.Format != "audiobook" || len(audio.Narrators) != 1 || audio.Narrators[0] != "Rae Lin" || audio.Published.Month() != time.March {
		t.Fatalf("audio %+v", audio)
	}
	ed, work, err := c.EditionByISBN(context.Background(), "9780306406157")
	if err != nil || ed.ID != "OL300M" || work.ID != "OL200W" || work.Series != "Water Cycle" {
		t.Fatalf("%+v %+v %v", ed, work, err)
	}
	if _, _, err := c.EditionByISBN(context.Background(), "9780000000002"); !errors.Is(err, plugin.ErrNotFound) {
		t.Fatalf("unknown isbn: %v", err)
	}
	if c.CoverURL("4401") != "https://covers.example/b/id/4401-L.jpg" || c.CoverURL("") != "" {
		t.Fatalf("cover %q", c.CoverURL("4401"))
	}
}

func TestBusyBodyLimitAndParse(t *testing.T) {
	f := newFake(t)
	c := newClient(t, f.srv.URL, 1000)
	f.busy = 1
	if _, err := c.SearchAuthors(context.Background(), "x"); err != nil {
		t.Fatalf("one 429 is waited out: %v", err)
	}
	if _, err := c.SearchAuthors(context.Background(), "huge"); plugin.ClassOf(err) != plugin.ClassParse {
		t.Fatalf("a body over the limit: %v", err)
	}
	if _, err := c.SearchAuthors(context.Background(), "garbage"); plugin.ClassOf(err) != plugin.ClassParse {
		t.Fatalf("garbage: %v", err)
	}
}

func TestFormatOf(t *testing.T) {
	for in, want := range map[string]string{
		"Audio CD": "audiobook", "MP3 CD": "audiobook", "audiobook": "audiobook", "CD-ROM": "audiobook",
		"ebook": "ebook", "E-book": "ebook", "Electronic resource": "ebook", "EPUB": "ebook", "Kindle Edition": "ebook",
		"Paperback": "", "Hardcover": "", "": "",
	} {
		if got := FormatOf(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestDates(t *testing.T) {
	for in, want := range map[string]string{
		"1998": "1998-01-01", "June 2, 1998": "1998-06-02", "Jun 2, 1998": "1998-06-02", "2012-03-04": "2012-03-04",
		"March 2015": "2015-03-01", "2 June 1998": "1998-06-02", "2001-05": "2001-05-01", "circa 1850?": "1850-01-01",
	} {
		if d := Date(in); d == nil || d.Format("2006-01-02") != want {
			t.Errorf("%q: %v, want %s", in, d, want)
		}
	}
	if Date("") != nil || Date("unknown") != nil {
		t.Fatal("no date")
	}
}

func TestEdgesOfLimitsAndValues(t *testing.T) {
	if RefreshDays(plugin.Settings{"refreshDays": 1}) != 1 {
		t.Error("a one-day refresh")
	}
	if cover([]int{0}) != "" || cover([]int{1}) != "1" || cover(nil) != "" {
		t.Error("cover ids start at 1")
	}
	if r := (editionDoc{Key: "/books/OL9M"}).record(); r.ID != "OL9M" || r.WorkID != "" {
		t.Errorf("an edition without a work: %+v", r)
	}
	if d := Date("circa 1850?"); d == nil || !d.Equal(time.Date(1850, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a bare year is its first instant: %v", d)
	}
	f := newFake(t)
	c := newClient(t, f.srv.URL, 1000)
	for limit, want := range map[int]string{0: strconv.Itoa(searchLimit), 1: "1"} {
		if _, err := c.SearchWorks(context.Background(), plugin.BookQuery{Text: "x", Limit: limit}); err != nil || f.last().URL.Query().Get("limit") != want {
			t.Errorf("search limit %d: %v %v", limit, err, f.last().URL.Query())
		}
	}
	if eds, err := c.Editions(context.Background(), "OL200W", 0); err != nil || len(eds) != 1 || f.last().URL.Query().Get("limit") != "1" {
		t.Errorf("at least one edition: %+v %v", eds, err)
	}
	if _, err := c.Author(context.Background(), "OL100A"); err != nil || f.last().RequestURI != "/authors/OL100A.json" {
		t.Errorf("no query, no question mark: %q %v", f.last().RequestURI, err)
	}
	var doc authorSearchDoc
	if err := c.getJSON(context.Background(), "/search/authors.json", url.Values{"q": {"ada"}}, &doc); err != nil || f.last().URL.RawQuery != "q=ada" {
		t.Errorf("a one-value query: %q %v", f.last().URL.RawQuery, err)
	}
}
