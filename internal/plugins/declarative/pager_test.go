// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package declarative

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

var _ plugin.Pager = (*Indexer)(nil)

// knabenHits answers every search with n hits.
func knabenHits(t *testing.T, n int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits := make([]map[string]any, n)
		for i := range hits {
			hits[i] = map[string]any{"title": fmt.Sprintf("Show.S01E%02d.720p", i), "hash": fmt.Sprintf("%040d", i),
				"magnetUrl": fmt.Sprintf("magnet:?xt=urn:btih:%040d", i), "bytes": 1, "seeders": 1, "peers": 1, "date": "2026-01-01T00:00:00Z"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": hits})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSearchAllCompleteByPageSize(t *testing.T) {
	req := domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "Show", Limit: 300}
	for _, c := range []struct {
		hits     int
		complete bool
	}{{0, true}, {37, true}, {99, true}, {100, false}} {
		ix := instance(t, bundled(t, "knaben"), knabenHits(t, c.hits).URL, nil)
		rels, complete, err := ix.SearchAll(context.Background(), req)
		if err != nil || len(rels) != c.hits || complete != c.complete {
			t.Errorf("%d hits: %d releases complete=%v err=%v", c.hits, len(rels), complete, err)
		}
	}
}

func TestSearchAllWithoutPageSizeNeverComplete(t *testing.T) {
	d := *bundled(t, "knaben")
	d.Search.PageSize = 0
	ix := instance(t, &d, knabenHits(t, 3).URL, nil)
	rels, complete, err := ix.SearchAll(context.Background(), domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "Show"})
	if err != nil || len(rels) != 3 || complete {
		t.Errorf("%d releases complete=%v err=%v", len(rels), complete, err)
	}
}

func TestSearchAllPlaceholderOnlyIsComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fixture(t, "apibay_empty.json"))
	}))
	defer srv.Close()
	ix := instance(t, bundled(t, "thepiratebay"), srv.URL, nil)
	rels, complete, err := ix.SearchAll(context.Background(), domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "Nothing"})
	if err != nil || len(rels) != 0 || !complete {
		t.Errorf("%d releases complete=%v err=%v", len(rels), complete, err)
	}
}

func TestSearchAllFailureIsNotComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", 503) }))
	defer srv.Close()
	ix := instance(t, bundled(t, "knaben"), srv.URL, nil)
	if _, complete, err := ix.SearchAll(context.Background(), domain.SearchRequest{Kind: domain.KindTV, Mode: domain.SearchTV, Text: "Show"}); err == nil || complete {
		t.Errorf("complete=%v err=%v", complete, err)
	}
}
