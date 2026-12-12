// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bookauto

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

type mux struct{ m *http.ServeMux }

func (x mux) Handle(p string, h http.HandlerFunc) { x.m.Handle(p, h) }

func (f *fixture) serve(t *testing.T, off *bool) *httptest.Server {
	t.Helper()
	m := mux{http.NewServeMux()}
	Mount(m, func() *Service {
		if *off {
			return nil
		}
		return f.svc
	})
	srv := httptest.NewServer(m.m)
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestRoutes(t *testing.T) {
	f := newFixture(t)
	off := false
	srv := f.serve(t, &off)
	glass := strconv.FormatInt(f.unit(t, "Glass Rivers", domain.FormatEbook).ID, 10)
	audio := strconv.FormatInt(f.unit(t, "Glass Rivers", domain.FormatAudiobook).ID, 10)
	author := strconv.FormatInt(f.author.ID, 10)
	pdf := `{"releaseId":"Ada Quill - Glass Rivers (2001) [PDF]"}`
	steps := []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/api/v1/books/units/" + glass + "/releases", "", 200, `"done":true`},
		{"GET", "/api/v1/books/units/999/releases", "", 404, "not_found"},
		{"GET", "/api/v1/books/units/x/releases", "", 400, "invalid"},
		{"POST", "/api/v1/books/units/" + audio + "/grabs", pdf, 409, "confirm_required"},
		{"POST", "/api/v1/books/units/" + glass + "/grabs", `{"releaseId":"nope"}`, 404, "releaseId"},
		{"POST", "/api/v1/books/units/999/grabs", pdf, 404, "not_found"},
		{"POST", "/api/v1/books/units/" + glass + "/grabs", pdf, 201, `"grab"`},
		{"POST", "/api/v1/books/units/" + glass + "/search", "", 200, `"searches":1`},
		{"POST", "/api/v1/books/authors/" + author + "/search", "", 200, `"searches"`},
		{"POST", "/api/v1/books/authors/999/search", "", 404, "not_found"},
	}
	for _, s := range steps {
		if st, body := call(t, srv, s.method, s.path, s.body); st != s.status || !strings.Contains(body, s.want) {
			t.Errorf("%s %s: %d %s", s.method, s.path, st, body)
		}
	}
	f.mode = domain.ModeShadow
	if st, body := call(t, srv, "POST", "/api/v1/books/units/"+glass+"/grabs", pdf); st != 409 || !strings.Contains(body, "shadowed") {
		t.Errorf("shadow: %d %s", st, body)
	}
	f.mode = domain.ModeDisabled
	if st, _ := call(t, srv, "GET", "/api/v1/books/units/"+glass+"/releases", ""); st != 409 {
		t.Errorf("disabled mode: %d", st)
	}
	if st, _ := call(t, srv, "POST", "/api/v1/books/units/"+glass+"/search", ""); st != 409 {
		t.Errorf("disabled mode search: %d", st)
	}
	off = true
	for _, s := range steps {
		if st, _ := call(t, srv, s.method, s.path, s.body); st != 409 {
			t.Errorf("books off: %s %s: %d", s.method, s.path, st)
		}
	}
}
