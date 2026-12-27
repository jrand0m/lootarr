// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type mux struct{ m *http.ServeMux }

func (x mux) Handle(p string, h http.HandlerFunc) { x.m.Handle(p, h) }

// serve mounts the routes on the fixture's service (nil when off).
func (f *fixture) serve(t *testing.T, off *bool) *httptest.Server {
	t.Helper()
	m := mux{http.NewServeMux()}
	Mount(m, func() *Service {
		if off != nil && *off {
			return nil
		}
		return f.svc
	})
	srv := httptest.NewServer(m.m)
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if len(raw) > 0 && raw[0] == '{' {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
	} else {
		out = map[string]any{"raw": string(raw)}
	}
	return res.StatusCode, out
}

func code(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func TestRoutesAnswerKindModeWhileOff(t *testing.T) {
	f := newFixture(t)
	off := true
	srv := f.serve(t, &off)
	if st, body := call(t, srv, "GET", "/api/v1/books/authors", ""); st != 409 || code(body) != "kind_mode" {
		t.Fatalf("no runtime: %d %v", st, body)
	}
	off = false
	f.mode = domain.ModeDisabled
	if st, body := call(t, srv, "GET", "/api/v1/books/profiles", ""); st != 409 || code(body) != "kind_mode" {
		t.Fatalf("disabled: %d %v", st, body)
	}
	f.mode = domain.ModeShadow
	if st, _ := call(t, srv, "GET", "/api/v1/books/authors", ""); st != 200 {
		t.Fatalf("shadow serves: %d", st)
	}
}

func TestWriteErr(t *testing.T) {
	cases := map[int]error{
		400: FieldError{Field: "x", Msg: "bad"},
		404: ErrNotFound,
		409: ConflictError{"no"},
		503: ErrNoMetadata,
		502: errors.New("boom"),
	}
	for want, err := range cases {
		rec := httptest.NewRecorder()
		WriteErr(rec, err)
		if rec.Code != want {
			t.Errorf("%v: %d", err, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	WriteErr(rec, domain.ModeError{Kind: domain.KindBook, Mode: domain.ModeShadow})
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "kind_mode") {
		t.Fatal(rec.Body.String())
	}
}

func TestLibraryRoutes(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	if st, body := call(t, srv, "GET", "/api/v1/books/lookup?term=glass", ""); st != 200 || len(body["authors"].([]any)) != 2 {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ := call(t, srv, "GET", "/api/v1/books/lookup", ""); st != 400 {
		t.Fatal(st)
	}
	st, body := call(t, srv, "POST", "/api/v1/books/authors", `{"olId":"OL1A","formats":["ebook","audiobook"],"monitor":"none"}`)
	if st != 201 {
		t.Fatalf("%d %v", st, body)
	}
	id := strconv.Itoa(int(body["id"].(float64)))
	if st, _ = call(t, srv, "POST", "/api/v1/books/authors", `{"olId":"OL1A","formats":["ebook"]}`); st != 200 {
		t.Fatalf("again: %d", st)
	}
	if st, body = call(t, srv, "POST", "/api/v1/books/authors", `{"olId":"OL1A","formats":[]}`); st != 200 {
		t.Fatalf("known author returned before validation: %d %v", st, body)
	}
	if st, body = call(t, srv, "POST", "/api/v1/books/authors", `{"olId":"OL8A","formats":[]}`); st != 400 || code(body) != "invalid" {
		t.Fatalf("%d %v", st, body)
	}
	st, body = call(t, srv, "GET", "/api/v1/books/authors?limit=10", "")
	items := body["items"].([]any)
	if st != 200 || len(items) != 1 || items[0].(map[string]any)["ebook"].(map[string]any)["wanted"].(float64) != 3 {
		t.Fatalf("%d %v", st, body)
	}
	st, body = call(t, srv, "GET", "/api/v1/books/authors/"+id, "")
	works := body["works"].([]any)
	if st != 200 || len(works) != 3 {
		t.Fatalf("%d %v", st, body)
	}
	first := works[0].(map[string]any)
	workID := strconv.Itoa(int(first["id"].(float64)))
	unit := first["units"].(map[string]any)["ebook"].(map[string]any)
	if unit["status"] != "missing" || unit["monitored"] != false {
		t.Fatalf("%v", unit)
	}
	unitID := strconv.Itoa(int(unit["unitId"].(float64)))
	if st, body = call(t, srv, "PUT", "/api/v1/books/units/monitor", `{"ids":[`+unitID+`],"monitored":true}`); st != 200 || body["updated"].(float64) != 1 {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "GET", "/api/v1/books/works/"+workID, ""); st != 200 || len(body["editions"].([]any)) != 2 || body["stale"] != false {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "PUT", "/api/v1/books/works/"+workID+"/formats", `{"audiobook":false}`); st != 200 {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "PUT", "/api/v1/books/works/"+workID+"/formats", `{"paper":true}`); st != 400 {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "POST", "/api/v1/books/works/"+workID+"/editions", `{"format":"ebook","isbn":"0306406152"}`); st != 201 ||
		body["isbn13"] != isbnGlass || body["local"] != true {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "POST", "/api/v1/books/authors/"+id+"/works", `{"title":"Notes","formats":["ebook"]}`); st != 201 || body["local"] != true {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "PUT", "/api/v1/books/authors/"+id, `{"monitored":false,"tags":{"add":["x"]}}`); st != 200 ||
		body["author"].(map[string]any)["monitored"] != false {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "PUT", "/api/v1/books/authors", `{"ids":[`+id+`],"ebookProfile":"audiobook"}`); st != 400 || code(body) != "invalid" {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ = call(t, srv, "POST", "/api/v1/books/authors/"+id+"/refresh", ""); st != 202 {
		t.Fatal(st)
	}
	f.svc.Stop()
	if st, body = call(t, srv, "GET", "/api/v1/books/upcoming?from=2026-01-01T00:00:00Z&to=2026-12-31T00:00:00Z", ""); st != 200 {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ = call(t, srv, "GET", "/api/v1/books/upcoming?from=soon", ""); st != 400 {
		t.Fatal(st)
	}
	if st, _ = call(t, srv, "GET", "/api/v1/books/authors/nope", ""); st != 400 {
		t.Fatal(st)
	}
	if st, _ = call(t, srv, "GET", "/api/v1/books/authors/999", ""); st != 404 {
		t.Fatal(st)
	}
	if st, _ = call(t, srv, "DELETE", "/api/v1/books/authors/"+id, ""); st != 204 || len(f.pub.of(domain.EvItemDeleted)) != 1 {
		t.Fatal(st)
	}
}

func TestProfileRoutes(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	st, body := call(t, srv, "GET", "/api/v1/books/profiles", "")
	if st != 200 || len(body["ebook"].([]any)) != 1 || len(body["audiobook"].([]any)) != 1 || body["defaults"].(map[string]any)["metadata"] != "standard" {
		t.Fatalf("%d %v", st, body)
	}
	if st, body = call(t, srv, "POST", "/api/v1/books/metadata-profiles", `{"name":"Long English","minPages":300,"languages":["ENG"]}`); st != 201 ||
		body["key"] != "long-english" {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ = call(t, srv, "PUT", "/api/v1/books/metadata-profiles/standard", `{"name":"Mine"}`); st != 409 {
		t.Fatal(st)
	}
	if st, _ = call(t, srv, "GET", "/api/v1/books/metadata-profiles/schema", ""); st != 200 {
		t.Fatal(st)
	}
	f.add(t, AddAuthorRequest{MetadataProfile: "long-english"})
	if st, body = call(t, srv, "DELETE", "/api/v1/books/metadata-profiles/long-english", ""); st != 409 || !strings.Contains(body["error"].(map[string]any)["message"].(string), "1 authors") {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ = call(t, srv, "DELETE", "/api/v1/books/metadata-profiles/gone", ""); st != 404 {
		t.Fatal(st)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/books/metadata-profiles", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var list []MetadataProfileView
	_ = json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	used := 0
	for _, p := range list {
		used += p.InUse
	}
	if len(list) < 3 || used != 1 {
		t.Fatalf("%+v", list)
	}
}

func TestParseMetadataProfile(t *testing.T) {
	for field, p := range map[string]domain.BookMetadataProfile{
		"name":      {},
		"key":       {Name: "!!!"},
		"minPages":  {Name: "x", MinPages: -1},
		"languages": {Name: "x", Languages: []string{"english"}},
	} {
		var fe FieldError
		if _, err := ParseMetadataProfile(p); !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
	p, err := ParseMetadataProfile(domain.BookMetadataProfile{Name: " Short ", Builtin: true})
	if err != nil || p.Key != "short" || p.Builtin || p.Languages == nil || p.Name != "Short" {
		t.Fatalf("%+v %v", p, err)
	}
	if conflict(store.ErrBuiltin) == store.ErrBuiltin || conflict(nil) != nil {
		t.Fatal("conflict")
	}
}

// contractRoutes are the module's routes of the REST contract (search,
// releases and grabs are mounted by the automation side).
var contractRoutes = []string{
	"GET /api/v1/books/lookup", "POST /api/v1/books/authors", "POST /api/v1/books/works", "POST /api/v1/books/authors/{id}/works",
	"GET /api/v1/books/authors", "PUT /api/v1/books/authors", "GET /api/v1/books/authors/{id}", "PUT /api/v1/books/authors/{id}",
	"DELETE /api/v1/books/authors/{id}", "POST /api/v1/books/authors/{id}/refresh", "GET /api/v1/books/authors/{id}/rename",
	"GET /api/v1/books/works/{id}", "PUT /api/v1/books/works/{id}/formats", "POST /api/v1/books/works/{id}/merge",
	"POST /api/v1/books/works/{id}/editions", "PUT /api/v1/books/units/monitor", "GET /api/v1/books/upcoming",
	"GET /api/v1/books/imports/{downloadId}", "POST /api/v1/books/imports/{downloadId}", "GET /api/v1/books/profiles",
	"GET /api/v1/books/metadata-profiles", "POST /api/v1/books/metadata-profiles", "PUT /api/v1/books/metadata-profiles/{key}",
	"DELETE /api/v1/books/metadata-profiles/{key}", "GET /api/v1/books/metadata-profiles/schema",
}

type patterns struct{ list []string }

func (p *patterns) Handle(pattern string, _ http.HandlerFunc) { p.list = append(p.list, pattern) }

func TestEveryContractRouteIsMountedAndRefusedWhileOff(t *testing.T) {
	var got patterns
	Mount(&got, func() *Service { return nil })
	if !slices.Equal(slices.Sorted(slices.Values(got.list)), slices.Sorted(slices.Values(contractRoutes))) {
		t.Fatalf("mounted %v", got.list)
	}
	f := newFixture(t)
	off := true
	srv := f.serve(t, &off)
	for _, r := range contractRoutes {
		method, path, _ := strings.Cut(r, " ")
		path = strings.NewReplacer("{id}", "1", "{downloadId}", "1", "{key}", "standard").Replace(path)
		if st, body := call(t, srv, method, path, "{}"); st != http.StatusConflict || code(body) != "kind_mode" {
			t.Errorf("%s while off: %d %v", r, st, body)
		}
	}
}

func TestMergeRoute(t *testing.T) {
	f := newFixture(t)
	off := false
	srv := f.serve(t, &off)
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	omnibus, salt := us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	path := "/api/v1/books/works/" + strconv.FormatInt(omnibus, 10) + "/merge"
	if st, body := call(t, srv, "POST", path, `{"into":999}`); st != 400 || code(body) != "invalid" {
		t.Fatalf("%d %v", st, body)
	}
	if st, _ := call(t, srv, "POST", path, `{`); st != 400 {
		t.Fatal(st)
	}
	if st, _ := call(t, srv, "POST", "/api/v1/books/works/x/merge", `{"into":1}`); st != 400 {
		t.Fatal(st)
	}
	st, body := call(t, srv, "POST", path, fmt.Sprintf(`{"into":%d}`, salt))
	if st != 200 || body["work"].(map[string]any)["id"] != float64(salt) {
		t.Fatalf("%d %v", st, body)
	}
}

func TestPathIDRefusesZero(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	if st, _ := call(t, srv, "GET", "/api/v1/books/authors/0", ""); st != 400 {
		t.Fatal(st)
	}
}

func TestDeleteRouteDeletesFilesOnlyWhenAsked(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	for i, q := range []string{"", "?deleteFiles=true"} {
		a := f.add(t, AddAuthorRequest{})
		if st, _ := call(t, srv, "DELETE", "/api/v1/books/authors/"+strconv.FormatInt(a.ID, 10)+q, ""); st != 204 {
			t.Fatal(st)
		}
		evs := f.pub.of(domain.EvItemDeleted)
		if got := evs[i].Data.(domain.ItemEventData).FilesDeleted; got != (q != "") {
			t.Fatalf("%q: %v", q, got)
		}
	}
}

func TestUpcomingRouteLooksThirtyDaysAheadByDefault(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	f.add(t, AddAuthorRequest{})
	count := func(q string) int {
		st, body := call(t, srv, "GET", "/api/v1/books/upcoming"+q, "")
		if st != 200 {
			t.Fatalf("%s: %d %v", q, st, body)
		}
		items, _ := body["raw"].(string)
		var list []any
		_ = json.Unmarshal([]byte(items), &list)
		return len(list)
	}
	if n := count("?from=2026-05-10T00:00:00Z"); n != 1 {
		t.Fatalf("within thirty days: %d", n)
	}
	if n := count("?from=2026-04-15T00:00:00Z"); n != 0 {
		t.Fatalf("beyond thirty days: %d", n)
	}
	f.now = nextDate.AddDate(0, 0, -3)
	if n := count(""); n != 1 {
		t.Fatalf("from now: %d", n)
	}
}

func TestProfilesMarkTheFormatDefaults(t *testing.T) {
	f := newFixture(t)
	c, err := f.svc.Profiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, chs := range [][]ProfileChoice{c.Ebook, c.Audiobook} {
		for _, ch := range chs {
			if ch.IsDefault != (ch.Key == c.Defaults["ebook"] || ch.Key == c.Defaults["audiobook"]) {
				t.Errorf("%+v", ch)
			}
		}
	}
	if !c.Ebook[0].IsDefault || !c.Audiobook[0].IsDefault {
		t.Fatalf("%+v", c)
	}
}

func TestMetadataProfileSchemaDefaults(t *testing.T) {
	fields := map[string]plugin.Field{}
	for _, fl := range MetadataProfileSchema() {
		fields[fl.Key] = fl
	}
	if !fields["name"].Required || fields["minPages"].Default != 0 || fields["excludeCollections"].Default != true {
		t.Fatalf("%+v", fields)
	}
}

func TestWarnLogsOnlyAFailure(t *testing.T) {
	var buf strings.Builder
	log := slog.New(slog.NewTextHandler(&buf, nil))
	Warn(log, "quiet", nil)
	Warn(log, "loud", errors.New("boom"))
	if strings.Contains(buf.String(), "quiet") || !strings.Contains(buf.String(), "books: loud") {
		t.Fatal(buf.String())
	}
}

func TestRootFolderMustBeAKnownDirectory(t *testing.T) {
	f := newFixture(t)
	file := filepath.Join(f.root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(f.root, "gone")
	f.svc.d.RootFolders = func() []string { return []string{file, gone} }
	var fe FieldError
	for _, want := range []string{file, gone} {
		if _, err := f.svc.rootFolder(want); !errors.As(err, &fe) {
			t.Errorf("%s: %v", want, err)
		}
	}
	f.svc.d.RootFolders = func() []string { return nil }
	if _, err := f.svc.rootFolder(""); !errors.As(err, &fe) {
		t.Fatal(err)
	}
}

func TestCachedNeedsAReadableHit(t *testing.T) {
	f := newFixture(t)
	if err := f.st.Metadata().Put(ctx, store.MetadataEntry{Source: cacheSource, Kind: domain.KindBook, ExternalID: "bad", Record: "{"}); err != nil {
		t.Fatal(err)
	}
	var into map[string]any
	if f.svc.cached(ctx, "missing", &into) || f.svc.cached(ctx, "bad", &into) {
		t.Fatal("cached")
	}
}

func TestMetadataProfilesListsEachProfileOnce(t *testing.T) {
	f := newFixture(t)
	ps, err := f.st.Books().MetadataProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	views, err := f.svc.MetadataProfiles(ctx)
	if err != nil || len(views) != len(ps) || slices.ContainsFunc(views, func(v MetadataProfileView) bool { return v.Key == "" }) {
		t.Fatalf("%+v %v", views, err)
	}
}

func TestDeletingFilesWaitsForTheLibrary(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t, nil)
	a := f.add(t, AddAuthorRequest{})
	gone := true
	f.svc.d.Storage = testkit.TakeAway(&gone, "/books", domain.KindBook)
	p := "/api/v1/books/authors/" + strconv.FormatInt(a.ID, 10)
	if st, _ := call(t, srv, "DELETE", p+"?deleteFiles=true", ""); st != 503 {
		t.Fatal(st)
	}
	if st, _ := call(t, srv, "DELETE", p, ""); st != 204 {
		t.Fatal(st)
	}
}
