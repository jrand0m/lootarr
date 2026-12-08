// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package torznab

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// pagedFake serves `have` results in pages of the requested limit (capped by
// its caps max), optionally reporting the total and optionally ignoring the
// offset.
type pagedFake struct {
	mu           *sync.Mutex
	have         int
	max          int  // caps max (0 = not advertised)
	total        bool // report newznab:response total
	ignoreOffset bool
	emptyIDs     bool // tvsearch by id answers nothing
	queries      []url.Values
}

func (p *pagedFake) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.mu.Lock()
	p.queries = append(p.queries, q)
	p.mu.Unlock()
	if q.Get("t") == "caps" {
		limits := ""
		if p.max > 0 {
			limits = fmt.Sprintf(`<limits max="%d" default="%d"/>`, p.max, p.max)
		}
		_, _ = fmt.Fprintf(w, `<caps>%s<searching><search available="yes" supportedParams="q"/>`+
			`<tv-search available="yes" supportedParams="q,season,ep,tvdbid"/></searching><categories><category id="5000" name="TV"/></categories></caps>`, limits)
		return
	}
	if p.emptyIDs && q.Get("tvdbid") != "" {
		_, _ = w.Write([]byte(emptyRSS))
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if p.max > 0 && (limit == 0 || limit > p.max) {
		limit = p.max
	}
	if limit == 0 {
		limit = 100
	}
	off, _ := strconv.Atoi(q.Get("offset"))
	if p.ignoreOffset {
		off = 0
	}
	var items []string
	for i := off; i < min(off+limit, p.have); i++ {
		items = append(items, item(fmt.Sprintf("g%d", i), fmt.Sprintf("Show.S01E%02d.720p", i)))
	}
	head := ""
	if p.total {
		head = fmt.Sprintf(`<newznab:response xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/" offset="%d" total="%d"/>`, off, p.have)
	}
	_, _ = w.Write([]byte(`<rss><channel>` + head + joinItems(items) + `</channel></rss>`))
}

func joinItems(items []string) string {
	s := ""
	for _, it := range items {
		s += it
	}
	return s
}

func (p *pagedFake) searches() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []url.Values
	for _, q := range p.queries {
		if q.Get("t") != "caps" {
			out = append(out, q)
		}
	}
	return out
}

func pagedIndexer(t *testing.T, p *pagedFake) *Indexer {
	t.Helper()
	p.mu = &sync.Mutex{}
	srv := httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(srv.Close)
	return newIndexer(t, srv.URL, plugin.Settings{"apiKey": ""})
}

func seriesReq(limit int) domain.SearchRequest {
	return domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "Show", IDs: map[string]string{"tvdb": "81189"}, Limit: limit}
}

func TestSearchAllPages(t *testing.T) {
	cases := []struct {
		name     string
		fake     pagedFake
		limit    int
		want     int
		complete bool
		queries  int
	}{
		{"short first page with caps max", pagedFake{have: 37, max: 100}, 300, 37, true, 1},
		{"three pages, last short", pagedFake{have: 250, max: 100}, 300, 250, true, 3},
		{"cut at the cap", pagedFake{have: 400, max: 100}, 300, 300, false, 3},
		{"total above the cap stops at once", pagedFake{have: 400, max: 100, total: true}, 300, 100, false, 1},
		{"total reached", pagedFake{have: 200, max: 100, total: true}, 300, 200, true, 2},
		{"offset ignored", pagedFake{have: 150, max: 100, ignoreOffset: true}, 300, 100, false, 2},
		{"no caps max, no total: never complete", pagedFake{have: 37}, 300, 37, false, 1},
		{"no caps max, total known", pagedFake{have: 37, total: true}, 300, 37, true, 1},
		{"limit 0 asks one page", pagedFake{have: 150, max: 100}, 0, 100, false, 1},
		{"small caps max pages by it", pagedFake{have: 120, max: 50}, 300, 120, true, 3},
		{"empty id answer tries text, both empty: complete", pagedFake{have: 0, max: 100}, 300, 0, true, 2},
		{"empty answers with a total of 0 are complete without a caps max", pagedFake{have: 0, total: true}, 300, 0, true, 2},
		{"total equal to the cap pages to the end", pagedFake{have: 300, max: 100, total: true}, 300, 300, true, 3},
		{"offset ignored with pages of one", pagedFake{have: 3, max: 1, ignoreOffset: true}, 300, 1, false, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := c.fake
			ix := pagedIndexer(t, &p)
			rels, complete, err := ix.SearchAll(t.Context(), seriesReq(c.limit))
			if err != nil {
				t.Fatal(err)
			}
			if len(rels) != c.want || complete != c.complete || len(p.searches()) != c.queries {
				t.Errorf("got %d releases complete=%v in %d queries, want %d %v %d", len(rels), complete, len(p.searches()), c.want, c.complete, c.queries)
			}
		})
	}
}

func TestSearchAllSendsWindow(t *testing.T) {
	p := pagedFake{have: 250, max: 100}
	ix := pagedIndexer(t, &p)
	if _, _, err := ix.SearchAll(t.Context(), seriesReq(300)); err != nil {
		t.Fatal(err)
	}
	qs := p.searches()
	for i, q := range qs {
		if q.Get("limit") != "100" || q.Get("offset") != strconv.Itoa(i*100) || q.Get("tvdbid") != "81189" || q.Get("season") != "" {
			t.Errorf("page %d query %v", i, q)
		}
	}
}

func TestSearchAllFallsBackToText(t *testing.T) {
	p := pagedFake{have: 5, max: 100, emptyIDs: true}
	ix := pagedIndexer(t, &p)
	rels, complete, err := ix.SearchAll(t.Context(), seriesReq(300))
	qs := p.searches()
	if err != nil || len(rels) != 5 || !complete || len(qs) != 2 || qs[1].Get("q") != "Show" {
		t.Errorf("fallback: %d %v %v %v", len(rels), complete, err, qs)
	}
}

func TestSearchAllNothingToSearchWith(t *testing.T) {
	p := pagedFake{have: 5, max: 100}
	ix := pagedIndexer(t, &p)
	rels, complete, err := ix.SearchAll(t.Context(), domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV})
	if err != nil || rels != nil || complete || len(p.searches()) != 0 {
		t.Errorf("nothing to search with: %v %v %v", rels, complete, err)
	}
}

func TestSearchAllLaterPageFailureKeepsWhatCame(t *testing.T) {
	p := pagedFake{have: 250, max: 100, mu: &sync.Mutex{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "100" {
			_, _ = w.Write([]byte(`<error code="900" description="boom"/>`))
			return
		}
		p.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	ix := newIndexer(t, srv.URL, plugin.Settings{"apiKey": ""})
	rels, complete, err := ix.SearchAll(t.Context(), seriesReq(300))
	if err != nil || len(rels) != 100 || complete {
		t.Errorf("later page failure: %d %v %v", len(rels), complete, err)
	}
}

func TestSearchAllFirstPageFailureFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><limits max="100"/><searching><tv-search available="yes" supportedParams="q,tvdbid"/></searching></caps>`))
			return
		}
		_, _ = w.Write([]byte(`<error code="900" description="boom"/>`))
	}))
	t.Cleanup(srv.Close)
	ix := newIndexer(t, srv.URL, plugin.Settings{"apiKey": ""})
	if _, _, err := ix.SearchAll(t.Context(), seriesReq(300)); err == nil {
		t.Error("first page failure must fail the search")
	}
}

func TestParseTotal(t *testing.T) {
	for body, want := range map[string]int{
		`<rss><channel><newznab:response offset="0" total="1234"/></channel></rss>`: 1234,
		`<rss><channel><newznab:response offset="0" total="0"/></channel></rss>`:    0,
		`<rss><channel><newznab:response offset="0" total="-3"/></channel></rss>`:   unknownTotal,
		`<rss><channel><newznab:response offset="0" total="x"/></channel></rss>`:    unknownTotal,
		`<rss><channel></channel></rss>`:                                            unknownTotal,
	} {
		p, err := parsePage([]byte(body), "")
		if err != nil || p.total != want {
			t.Errorf("%s: total %d %v", body, p.total, err)
		}
	}
	// a page read item by item reports no total
	p, err := parsePage([]byte(feedOf(item("1", "a <b>c</i>"), item("2", "Good"))), "")
	if err != nil || len(p.items) != 1 || p.total != unknownTotal {
		t.Errorf("item by item: %+v %v", p, err)
	}
}

func TestNewWindow(t *testing.T) {
	for _, c := range []struct {
		limit, capsMax int
		want           window
	}{
		{0, 0, window{size: 100, want: 100}},
		{300, 0, window{size: 100, want: 300}},
		{300, 1, window{size: 1, want: 300, known: true}},
		{0, 50, window{size: 50, want: 50, known: true}},
		{300, 1000, window{size: 100, want: 300, known: true}},
	} {
		if got := newWindow(c.limit, c.capsMax); got != c.want {
			t.Errorf("newWindow(%d, %d) = %+v, want %+v", c.limit, c.capsMax, got, c.want)
		}
	}
}

// An id search with exactly one release is used; text is not tried.
func TestSearchAllOneIDResultIsEnough(t *testing.T) {
	p := pagedFake{have: 1, max: 100}
	ix := pagedIndexer(t, &p)
	rels, _, err := ix.SearchAll(t.Context(), seriesReq(300))
	if err != nil || len(rels) != 1 || len(p.searches()) != 1 {
		t.Errorf("%d releases in %d queries (%v)", len(rels), len(p.searches()), err)
	}
}
