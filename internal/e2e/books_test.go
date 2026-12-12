// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

const (
	bookAuthorName = "Ada Quill"
	bookRelease    = "Ada Quill - Glass Rivers (1998) [EPUB]"
	bookHash       = "bbbbccccddddeeeeffff0000111122223333aaaa"
)

func init() {
	releaseOf[bookHash] = bookRelease
	categoryOf[bookHash] = "books"
}

// fakeOpenLibrary serves one author with one work and its ebook edition.
func fakeOpenLibrary(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/authors.json":
			_, _ = w.Write([]byte(`{"numFound":1,"docs":[{"key":"OL100A","name":"Ada Quill","work_count":1,"top_work":"Glass Rivers"}]}`))
		case "/search.json":
			_, _ = w.Write([]byte(`{"numFound":0,"docs":[]}`))
		case "/authors/OL100A.json":
			_, _ = w.Write([]byte(`{"key":"/authors/OL100A","name":"Ada Quill"}`))
		case "/authors/OL100A/works.json":
			_, _ = w.Write([]byte(`{"size":1,"entries":[{"key":"/works/OL200W","title":"Glass Rivers","first_publish_date":"1998",
				"authors":[{"author":{"key":"/authors/OL100A"}}]}]}`))
		case "/works/OL200W.json":
			_, _ = w.Write([]byte(`{"key":"/works/OL200W","title":"Glass Rivers","first_publish_date":"1998","authors":[{"author":{"key":"/authors/OL100A"}}]}`))
		case "/works/OL200W/editions.json":
			_, _ = w.Write([]byte(`{"size":1,"entries":[{"key":"/books/OL301M","works":[{"key":"/works/OL200W"}],"title":"Glass Rivers",
				"isbn_13":["9781861972712"],"physical_format":"ebook","languages":[{"key":"/languages/eng"}]}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fakeBookIndexer answers book searches by author and title with one EPUB.
type fakeBookIndexer struct {
	srv     *httptest.Server
	mu      sync.Mutex
	queries []url.Values
}

func newBookIndexer(t *testing.T) *fakeBookIndexer {
	f := &fakeBookIndexer{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/>` +
				`<book-search available="yes" supportedParams="q,author,title"/></searching>` +
				`<categories><category id="7000" name="Books"/><category id="3030" name="Audiobook"/></categories></caps>`))
			return
		}
		f.mu.Lock()
		f.queries = append(f.queries, q)
		f.mu.Unlock()
		items := ""
		if q.Get("t") == "book" && q.Get("author") == bookAuthorName && q.Get("title") == "Glass Rivers" {
			items = fmt.Sprintf(`<item><title>%s</title><guid>guid-book</guid><link>magnet:?xt=urn:btih:%s&amp;dn=x</link>
<pubDate>Mon, 15 Nov 2021 10:00:00 +0000</pubDate><size>2400000</size><category>7000</category>
<torznab:attr name="seeders" value="25"/><torznab:attr name="infohash" value="%s"/></item>`, bookRelease, bookHash, bookHash)
		}
		_, _ = fmt.Fprintf(w, `<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>%s</channel></rss>`, items)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeBookIndexer) searches() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.queries...)
}

const booksYAML = `version: 1
mediaKinds:
  movie: { mode: disabled }
  tv: { mode: disabled }
  book: { mode: {{mode}} }
data:
  dir: {{data}}
rootFolders:
  - path: {{books}}
    kind: book
metadata:
  openlibrary:
    type: openlibrary
    baseUrl: {{ol}}
    requestsPerSecond: 10
indexers:
  fake:
    type: torznab
    url: {{torznab}}
    apiKey: tz-key
downloadClients:
  qbit:
    type: qbittorrent
    url: {{qbit}}
    username: admin
    password: pw
notifications:
  phone:
    type: native
    urls: ["ntfy://{{ntfy}}/lootarr?scheme=http"]
    on: [import]
`

type booksStack struct {
	*stack
	books string
	ix    *fakeBookIndexer
}

// startBooks wires the pipeline with only books on: Open Library, a book
// Torznab indexer, qBittorrent and ntfy are httptest fakes.
func startBooks(t *testing.T, mode domain.KindMode) *booksStack {
	t.Helper()
	base := t.TempDir()
	b := &booksStack{stack: &stack{dl: filepath.Join(base, "downloads")}, books: filepath.Join(base, "media", "books")}
	for _, d := range []string{b.dl, b.books} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b.ix, b.qb, b.ntfy = newBookIndexer(t), newQB(t, b.dl, []string{"Glass Rivers.epub", "cover.jpg"}), newNtfy(t)
	ntfyURL, _ := url.Parse(b.ntfy.srv.URL)
	b.yaml = strings.NewReplacer("{{data}}", filepath.Join(base, "data"), "{{books}}", b.books, "{{ol}}", fakeOpenLibrary(t).URL,
		"{{torznab}}", b.ix.srv.URL, "{{qbit}}", b.qb.srv.URL, "{{ntfy}}", ntfyURL.Host, "{{mode}}", string(mode)).Replace(booksYAML)
	b.path = filepath.Join(base, "lootarr.yml")
	b.cfg.Store(b.load(t, b.yaml))
	b.wire(t)
	return b
}

// units adds Ada Quill wanting nothing, then wants both formats of Glass
// Rivers and answers their unit ids by format.
func (b *booksStack) units(t *testing.T) map[string]int64 {
	t.Helper()
	code, body := b.call(t, "POST", "/api/v1/books/authors", `{"olId":"OL100A","formats":["ebook","audiobook"],"monitor":"none"}`)
	if code != 201 {
		t.Fatalf("add author: %d %s", code, body)
	}
	var detail struct {
		Works []struct {
			ID    int64 `json:"id"`
			Units map[string]struct {
				UnitID int64  `json:"unitId"`
				Status string `json:"status"`
			} `json:"units"`
		} `json:"works"`
	}
	testkit.Eventually(t, 10*time.Second, "the work is listed", func() bool {
		_, body := b.call(t, "GET", "/api/v1/books/authors/1", "")
		return json.Unmarshal([]byte(body), &detail) == nil && len(detail.Works) == 1 && len(detail.Works[0].Units) == 2
	})
	ids := map[string]int64{}
	for f, u := range detail.Works[0].Units {
		ids[f] = u.UnitID
	}
	body = fmt.Sprintf(`{"ids":[%d,%d],"monitored":true}`, ids["ebook"], ids["audiobook"])
	if code, resp := b.call(t, "PUT", "/api/v1/books/units/monitor", body); code != 200 {
		t.Fatalf("want both formats: %d %s", code, resp)
	}
	return ids
}

// The book pipeline: add an author wanting nothing → want Glass Rivers in
// both formats → an ebook search by author and title → one grab with
// category books → completion → hardlink import into Author/Title (Year) →
// one ntfy message → History; the audiobook stays wanted.
func TestBooksPipelineEndToEnd(t *testing.T) {
	b := startBooks(t, domain.ModeActive)
	if code, body := b.call(t, "GET", "/api/v1/books/lookup?term=ada", ""); code != 200 || !strings.Contains(body, `"libraryId":0`) {
		t.Fatalf("lookup: %d %s", code, body)
	}
	ids := b.units(t)
	if code, body := b.call(t, "POST", fmt.Sprintf("/api/v1/books/units/%d/search", ids["ebook"]), ""); code != 200 {
		t.Fatalf("search: %d %s", code, body)
	}
	testkit.Eventually(t, 60*time.Second, "import.completed in history", func() bool { return has(b.history(t), "import.completed") })

	src, err1 := os.Stat(filepath.Join(b.dl, bookRelease, "Glass Rivers.epub"))
	dst, err2 := os.Stat(filepath.Join(b.books, bookAuthorName, "Glass Rivers (1998)", "Ada Quill - Glass Rivers.epub"))
	if err1 != nil || err2 != nil || !os.SameFile(src, dst) {
		t.Fatalf("hardlink: %v %v", err1, err2)
	}
	if !b.qb.added(bookHash) {
		t.Fatal("the book was not sent to the downloader")
	}
	first := b.ix.searches()[0]
	if first.Get("t") != "book" || first.Get("author") != bookAuthorName || first.Get("title") != "Glass Rivers" || !strings.Contains(first.Get("cat"), "7000") {
		t.Fatalf("ebook search by author and title: %v", first)
	}
	testkit.Eventually(t, 5*time.Second, "one ntfy message", func() bool { return len(b.ntfy.messages("/lootarr")) >= 1 })
	if msgs := b.ntfy.messages("/lootarr"); len(msgs) != 1 || !strings.Contains(msgs[0], "Glass Rivers") {
		t.Fatalf("ntfy got %v", msgs)
	}
	if n := count(b.history(t), "grab.sent"); n != 1 {
		t.Fatalf("one grab for the ebook, got %d", n)
	}
	_, body := b.call(t, "GET", "/api/v1/books/works/1", "")
	if !strings.Contains(body, `"format":"ebook","wanted":true,"monitored":true,"status":"have"`) ||
		!strings.Contains(body, `"format":"audiobook","wanted":true,"monitored":true,"status":"missing"`) {
		t.Fatalf("the ebook is on disk and the audiobook stays wanted: %s", body)
	}
}

func TestBooksShadowModeDecidesButGrabsNothing(t *testing.T) {
	b := startBooks(t, domain.ModeShadow)
	ids := b.units(t)
	if code, body := b.call(t, "POST", fmt.Sprintf("/api/v1/books/units/%d/search", ids["ebook"]), ""); code != 200 {
		t.Fatalf("search: %d %s", code, body)
	}
	testkit.Eventually(t, 10*time.Second, "decision.shadowed in history", func() bool { return has(b.history(t), "decision.shadowed") })
	if b.qb.added(bookHash) || has(b.history(t), "grab.sent") {
		t.Fatal("shadow mode sent a grab")
	}
	if code, _ := b.call(t, "GET", "/api/v1/books/authors", ""); code != 200 {
		t.Fatalf("the library works in shadow mode: %d", code)
	}
}
