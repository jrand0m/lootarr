// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package torznab

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func bookIndexer(t *testing.T, params string) *Indexer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/>` +
				`<book-search available="yes" supportedParams="` + params + `"/></searching></caps>`))
			return
		}
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	t.Cleanup(srv.Close)
	return newIndexer(t, srv.URL, nil)
}

var bookReq = domain.SearchRequest{Kind: domain.KindBook, Mode: domain.SearchBook, Text: "Ann Writer The Long Road",
	IDs: map[string]string{"author": "Ann Writer", "title": "The Long Road", "isbn": "9780000000002"}}

func TestBookSearchUsesAuthorTitleAndAdvertisedISBN(t *testing.T) {
	ix := bookIndexer(t, "q,author,title")
	q, ok := ix.idQuery(bookReq, mustCaps(t, ix))
	if !ok || q.Get("t") != "book" || q.Get("author") != "Ann Writer" || q.Get("title") != "The Long Road" || q.Has("isbn") {
		t.Fatalf("book query %v", q)
	}
	if q.Get("cat") != "7000,3030" {
		t.Fatalf("default book categories %q", q.Get("cat"))
	}
	ix = bookIndexer(t, "q,author,title,isbn")
	if q, _ := ix.idQuery(bookReq, mustCaps(t, ix)); q.Get("isbn") != "9780000000002" {
		t.Fatalf("isbn sent when advertised: %v", q)
	}
}

func TestBookSearchFallsBackToText(t *testing.T) {
	ix := bookIndexer(t, "q")
	if _, ok := ix.idQuery(bookReq, mustCaps(t, ix)); ok {
		t.Fatal("no book parameters advertised: no book query")
	}
	q, ok := ix.textQuery(bookReq, mustCaps(t, ix))
	if !ok || q.Get("t") != "search" || q.Get("q") != "Ann Writer The Long Road" {
		t.Fatalf("text %v", q)
	}
}

func TestBookCategoriesHelpNamesAudiobooks(t *testing.T) {
	reg, _ := plugin.Default.Get(ID)
	for _, f := range reg.Manifest.Settings {
		if f.Key == "categories" && !strings.Contains(f.Help, "audiobook") {
			t.Fatalf("help %q", f.Help)
		}
	}
}
