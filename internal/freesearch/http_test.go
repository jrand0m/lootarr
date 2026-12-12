// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/tv"
)

// flushes counts the flushes of a streamed answer.
type flushes struct {
	*httptest.ResponseRecorder
	n int
}

func (f *flushes) Flush() { f.n++; f.ResponseRecorder.Flush() }

func serve(svc *Service, method, target, body string) *flushes {
	m := testkit.Mux{ServeMux: http.NewServeMux()}
	svc.Mount(m)
	w := &flushes{ResponseRecorder: httptest.NewRecorder()}
	m.ServeHTTP(w, httptest.NewRequest(method, target, strings.NewReader(body)))
	return w
}

func httpService(rows []indexers.Row, usable []automation.Indexer, rowsErr error) *Service {
	return New(Deps{Queries: &queryLog{}, Log: quietLog(),
		Configured: func(context.Context) ([]indexers.Row, error) { return rows, rowsErr },
		Indexers:   func() []automation.Indexer { return usable },
		Modes: func(k domain.MediaKind) domain.KindMode {
			if k == domain.KindBook {
				return domain.ModeDisabled
			}
			return domain.ModeActive
		}})
}

func lines(t *testing.T, body string) []map[string]json.RawMessage {
	t.Helper()
	var out []map[string]json.RawMessage
	for _, l := range strings.Split(strings.TrimSpace(body), "\n") {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func TestReleasesStreamOverHTTP(t *testing.T) {
	fast := &fakeIndexer{key: "fast", rels: releases("fast", 2)}
	rows := []indexers.Row{{Key: "fast", Name: "Fast", Enabled: true, Running: true}, {Key: "off", Name: "Off"}}
	svc := httpService(rows, ixs(fast), nil)
	w := serve(svc, "GET", "/api/v1/search/releases?q=example&kind=movie", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("%d %s", w.Code, w.Header())
	}
	ls := lines(t, w.Body.String())
	if len(ls) != 6 || w.n < len(ls) {
		t.Fatalf("every line is flushed as written: %d lines, %d flushes\n%s", len(ls), w.n, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "secret.example") {
		t.Fatal("download links never leave the server")
	}
	var sum map[string]any
	_ = json.Unmarshal(ls[len(ls)-1]["summary"], &sum)
	if sum["done"] != true || sum["indexers"] != 2.0 || sum["ok"] != 1.0 || sum["skipped"] != 1.0 || sum["releases"] != 2.0 || sum["truncated"] != false {
		t.Fatalf("summary %v", sum)
	}
}

func TestReleasesWithoutIndexersEndAtOnce(t *testing.T) {
	w := serve(httpService(nil, nil, nil), "GET", "/api/v1/search/releases?q=example", "")
	ls := lines(t, w.Body.String())
	var sum map[string]any
	if len(ls) != 1 || json.Unmarshal(ls[0]["summary"], &sum) != nil || sum["indexers"] != 0.0 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestReleasesRefuseABadQueryBeforeStreaming(t *testing.T) {
	svc := httpService([]indexers.Row{{Key: "fast", Enabled: true}}, nil, nil)
	for target, field := range map[string]string{
		"/api/v1/search/releases":                         "q",
		"/api/v1/search/releases?q=%20":                   "q",
		"/api/v1/search/releases?q=x&kind=book":           "kind",
		"/api/v1/search/releases?q=x&cats=1":              "cats",
		"/api/v1/search/releases?q=x&indexers=fast,ghost": "indexers",
	} {
		w := serve(svc, "GET", target, "")
		var e struct {
			Error struct{ Code, Field string }
		}
		if w.Code != 400 || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Error.Code != "invalid" || e.Error.Field != field {
			t.Errorf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
	if w := serve(httpService(nil, nil, errors.New("config unreadable")), "GET", "/api/v1/search/releases?q=x", ""); w.Code != 500 {
		t.Errorf("%d", w.Code)
	}
}

func TestReleasesNameAnyKnownIndexer(t *testing.T) {
	plug := &fakeIndexer{key: "plug", rels: releases("plug", 1)}
	svc := httpService([]indexers.Row{{Key: "off", Name: "Off"}}, ixs(plug), nil)
	for _, key := range []string{"off", "plug"} {
		if w := serve(svc, "GET", "/api/v1/search/releases?q=x&indexers="+key, ""); w.Code != 200 {
			t.Errorf("%s: %d %s", key, w.Code, w.Body.String())
		}
	}
}

func decideService(t *testing.T) *Service {
	t.Helper()
	recent := &recentStore{}
	svc := New(Deps{Queries: &queryLog{}, Recent: recent, Log: quietLog(), Library: library(),
		Modes: func(k domain.MediaKind) domain.KindMode {
			if k == domain.KindMusic {
				return domain.ModeDisabled
			}
			return domain.ModeActive
		},
		Deciders: map[domain.MediaKind]Decider{
			domain.KindMovie: func(_ context.Context, item int64, id string) (automation.Decided, error) {
				if item != 42 {
					return automation.Decided{}, movies.ErrNotFound
				}
				return automation.Decided{Decision: domain.Decision{ReleaseID: id, Accepted: true}}, nil
			},
			domain.KindTV: func(context.Context, int64, string) (automation.Decided, error) {
				return automation.Decided{}, tv.ErrNotFound
			},
			domain.KindMusic: func(context.Context, int64, string) (automation.Decided, error) { return automation.Decided{}, nil },
		}})
	searched(t, svc)
	return svc
}

func TestDecisionsOverHTTP(t *testing.T) {
	svc := decideService(t)
	w := serve(svc, "POST", "/api/v1/search/decisions", `{"releaseId":"fast:1","item":{"kind":"movie","id":42}}`)
	var a struct {
		Decision struct{ Decision domain.Decision }
		Grab     GrabCall
		Mode     string
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || !a.Decision.Decision.Accepted || a.Grab.Path != "/api/v1/grabs" ||
		a.Grab.Body["movieId"] != 42.0 || a.Mode != "active" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	for body, want := range map[string]struct {
		code       int
		error, fld string
	}{
		`{"item":{"kind":"movie","id":42}}`:                      {400, "invalid", "releaseId"},
		`{"releaseId":"fast:1","item":{"kind":"comic","id":42}}`: {400, "invalid", "item.kind"},
		`{"releaseId":"fast:1","item":{"kind":"movie"}}`:         {400, "invalid", "item.id"},
		`{"releaseId":"gone","item":{"kind":"movie","id":42}}`:   {404, "release_expired", "releaseId"},
		`{"releaseId":"fast:1","item":{"kind":"movie","id":7}}`:  {404, "not_found", "item.id"},
		`{"releaseId":"fast:1","item":{"kind":"movie","id":1}}`:  {404, "not_found", "item.id"},
		`{"releaseId":"fast:1","item":{"kind":"tv","id":7}}`:     {404, "not_found", "item.id"},
		`{"releaseId":"fast:1","item":{"kind":"music","id":7}}`:  {409, "kind_disabled", "item.kind"},
		`{"releaseId":"fast:1","item":{"kind":"book","id":7}}`:   {422, "unsupported", "item.kind"},
		`not json`: {400, "bad_request", ""},
	} {
		w := serve(svc, "POST", "/api/v1/search/decisions", body)
		var e struct {
			Error struct{ Code, Field string }
		}
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != want.code || e.Error.Code != want.error || (want.fld != "" && e.Error.Field != want.fld) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestItemsOverHTTP(t *testing.T) {
	svc := decideService(t)
	items := func(target string) string {
		t.Helper()
		w := serve(svc, "GET", target, "")
		var b struct{ Items []Suggestion }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &b) != nil || b.Items == nil {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
		return ids(b.Items)
	}
	if got := items("/api/v1/search/items?title=Dockside.2026.1080p.WEB-DL-GRP"); got != "movie2* tv7* " {
		t.Errorf("suggested: %s", got)
	}
	if got := items("/api/v1/search/items?title=Dockside.2026.1080p.WEB-DL-GRP&q=dock&kind=movie"); got != "movie2* movie3 movie4 " {
		t.Errorf("found within a kind: %s", got)
	}
	if got := items("/api/v1/search/items?q=first"); got != "" {
		t.Errorf("a disabled kind is left out: %s", got)
	}
	if got := items("/api/v1/search/items?q=dock&kind=book"); got != "" {
		t.Errorf("books cannot be grabbed: %s", got)
	}
	if w := serve(svc, "GET", "/api/v1/search/items", ""); w.Code != 400 {
		t.Errorf("a title or text is needed: %d", w.Code)
	}
	svc.d.Library = shelf{err: errors.New("database gone")}
	if w := serve(svc, "GET", "/api/v1/search/items?q=x", ""); w.Code != 500 {
		t.Errorf("%d", w.Code)
	}
}
