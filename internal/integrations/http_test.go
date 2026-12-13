// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mux struct{ *http.ServeMux }

func (m mux) Handle(pattern string, h http.HandlerFunc) { m.ServeMux.HandleFunc(pattern, h) }

func call(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

const qbit2Body = `{"key":"qbit2","plugin":"qbit","settings":{"url":"http://two","password":"hunter2"}}`

func TestHTTPRoutesAnswerPerContract(t *testing.T) {
	h := newHarness(t)
	m := mux{http.NewServeMux()}
	h.svc.Mount(m)
	steps := []struct {
		name, method, path, body string
		code                     int
		has                      string
	}{
		{"list all", "GET", "/api/v1/integrations", "", 200, `"section":"chatbots"`},
		{"list one section", "GET", "/api/v1/integrations?section=downloadClients", "", 200, `"key":"qbit"`},
		{"unknown section", "GET", "/api/v1/integrations?section=nope", "", 404, `"not_found"`},
		{"create", "POST", "/api/v1/integrations/downloadClients", qbit2Body, 201, `"source":"ui"`},
		{"create again", "POST", "/api/v1/integrations/downloadClients", qbit2Body, 409, `"exists"`},
		{"create invalid", "POST", "/api/v1/integrations/downloadClients", `{"key":"x","plugin":"qbit","settings":{}}`, 422, `"fields":[{"field":"url"`},
		{"create in a read-only section", "POST", "/api/v1/integrations/chatbots", `{"key":"x","plugin":"tg"}`, 405, `"not_editable"`},
		{"unknown body field", "POST", "/api/v1/integrations/downloadClients", `{"key":"y","bogus":1}`, 400, `"bad_request"`},
		{"get", "GET", "/api/v1/integrations/downloadClients/qbit2", "", 200, `"secretsSet":["password"]`},
		{"get missing", "GET", "/api/v1/integrations/downloadClients/nope", "", 404, `"not_found"`},
		{"update", "PUT", "/api/v1/integrations/downloadClients/qbit2", `{"name":"Two"}`, 200, `"name":"Two"`},
		{"update managed", "PUT", "/api/v1/integrations/downloadClients/qbit", `{"name":"Two"}`, 409, `"managed"`},
		{"update missing", "PUT", "/api/v1/integrations/downloadClients/nope", `{}`, 404, `"not_found"`},
		{"draft test", "POST", "/api/v1/integrations/downloadClients/test", qbit2Body, 200, `"ok":true`},
		{"draft test invalid", "POST", "/api/v1/integrations/downloadClients/test", `{"plugin":"qbit","settings":{}}`, 422, `"invalid"`},
		{"saved test", "POST", "/api/v1/integrations/downloadClients/qbit/test", "", 200, `"message":"connected"`},
		{"saved test missing", "POST", "/api/v1/integrations/downloadClients/nope/test", "", 404, `"not_found"`},
		{"delete managed", "DELETE", "/api/v1/integrations/downloadClients/qbit", "", 409, `"managed"`},
		{"delete", "DELETE", "/api/v1/integrations/downloadClients/qbit2", "", 204, ""},
		{"delete missing", "DELETE", "/api/v1/integrations/downloadClients/qbit2", "", 404, `"not_found"`},
	}
	for _, s := range steps {
		code, body := call(t, m, s.method, s.path, s.body)
		if code != s.code || !strings.Contains(body, s.has) {
			t.Fatalf("%s: %d %s", s.name, code, body)
		}
	}
	if len(h.tested) != 1 {
		t.Fatal("the saved test did not use the running instance")
	}
}

func TestHTTPRefusalsCarryTheirDetail(t *testing.T) {
	h := newHarness(t)
	m := mux{http.NewServeMux()}
	h.svc.Mount(m)
	h.probe = errors.New("wrong password")
	code, body := call(t, m, "POST", "/api/v1/integrations/downloadClients", qbit2Body)
	var failed struct {
		Error struct{ Code string }
		Test  TestResult
	}
	_ = json.Unmarshal([]byte(body), &failed)
	if code != 422 || failed.Error.Code != "test_failed" || failed.Test.OK || !strings.Contains(failed.Test.Message, "wrong password") {
		t.Fatal(code, body)
	}
	h.probe = nil
	if code, body := call(t, m, "POST", "/api/v1/integrations/downloadClients", qbit2Body); code != 201 {
		t.Fatal(code, body)
	}
	h.inUse = 3
	code, body = call(t, m, "DELETE", "/api/v1/integrations/downloadClients/qbit2", "")
	if code != 409 || !strings.Contains(body, `"in_use"`) || !strings.Contains(body, `"downloads":3`) {
		t.Fatal(code, body)
	}
	h.repo.err = errors.New("disk full")
	if code, body := call(t, m, "GET", "/api/v1/integrations/downloadClients/qbit2", ""); code != 200 {
		t.Fatal("reads come from the snapshot", code, body)
	}
	if code, body := call(t, m, "PUT", "/api/v1/integrations/downloadClients/qbit2", `{"name":"x"}`); code != 500 || strings.Contains(body, "disk") {
		t.Fatal(code, body)
	}
}

func TestNoAnswerHoldsASecretValue(t *testing.T) {
	h := newHarness(t)
	m := mux{http.NewServeMux()}
	h.svc.Mount(m)
	secrets := []string{"hunter2", "ntfy://user:topsecret@h/t", "topsecret", "pw"}
	bodies := []struct{ method, path, body string }{
		{"POST", "/api/v1/integrations/downloadClients", qbit2Body},
		{"POST", "/api/v1/integrations/notifications", `{"key":"phone","plugin":"native","settings":{"urls":["ntfy://user:topsecret@h/t"]}}`},
		{"GET", "/api/v1/integrations", ""},
		{"GET", "/api/v1/integrations/notifications/phone", ""},
		{"GET", "/api/v1/integrations/downloadClients/qbit", ""},
		{"PUT", "/api/v1/integrations/notifications/phone", `{"settings":{"urls":[],"on":["grab"]}}`},
		{"POST", "/api/v1/integrations/downloadClients/test", qbit2Body},
		{"POST", "/api/v1/integrations/notifications/phone/test", ""},
		{"POST", "/api/v1/integrations/notifications", `{"key":"bad","plugin":"native","settings":{"urls":["ntfy://user:topsecret@h/t"],"on":["nope"]}}`},
	}
	bodies = append(bodies, struct{ method, path, body string }{"POST", "/api/v1/integrations/notifications", `{"key":"other","plugin":"native","settings":{"urls":["ntfy://user:topsecret@h/t"]}}`})
	for i, b := range bodies {
		if i == len(bodies)-1 {
			h.probe = errors.New("failed")
		} else {
			h.probe = nil
		}
		_, body := call(t, m, b.method, b.path, b.body)
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Fatalf("%s %s answered a secret: %s", b.method, b.path, body)
			}
		}
	}
	if got := h.repo.rows["notifications.phone"].Secrets["urls"]; got == nil {
		t.Fatal("an empty secret list did not keep the stored one")
	}
}

func TestEveryRefusalMapsToItsStatusCodeAndField(t *testing.T) {
	cases := []struct {
		err    error
		status int
		body   string
	}{
		{fmt.Errorf("wrapped: %w", ErrNotFound), 404, `{"error":{"code":"not_found","message":"no such integration"}}`},
		{ErrExists, 409, `"code":"exists"`},
		{ErrExists, 409, `"field":"key"`},
		{ErrManaged, 409, `"code":"managed"`},
		{ErrNotEditable, 405, `"code":"not_editable"`},
		{invalid("url", "bad"), 422, `"code":"invalid","message":"url: bad","field":"url"},"fields":[{"field":"url","message":"bad"}]`},
		{&InvalidError{Test: &TestResult{Message: "refused"}}, 422, `"code":"test_failed"`},
		{&InUseError{Downloads: 2}, 409, `"code":"in_use"`},
		{&InUseError{Downloads: 2}, 409, `"downloads":2`},
		{errors.New("disk full at /data"), 500, `{"error":{"code":"internal","message":"internal error"}}`},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeErr(rec, c.err)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%v: %d %s", c.err, rec.Code, rec.Body.String())
		}
	}
}

func TestEveryRouteIsMounted(t *testing.T) {
	m := &recorder{}
	(&Service{}).Mount(m)
	want := []string{
		"GET /api/v1/integrations", "POST /api/v1/integrations/{section}", "POST /api/v1/integrations/{section}/test",
		"GET /api/v1/integrations/{section}/{key}", "PUT /api/v1/integrations/{section}/{key}",
		"DELETE /api/v1/integrations/{section}/{key}", "POST /api/v1/integrations/{section}/{key}/test",
	}
	for _, p := range want {
		if !m.has(p) {
			t.Errorf("%s not mounted (got %v)", p, m.patterns)
		}
	}
	if len(m.patterns) != len(want) {
		t.Errorf("mounted %v", m.patterns)
	}
}

type recorder struct{ patterns []string }

func (r *recorder) Handle(pattern string, h http.HandlerFunc) {
	if h != nil {
		r.patterns = append(r.patterns, pattern)
	}
}

func (r *recorder) has(p string) bool {
	for _, q := range r.patterns {
		if q == p {
			return true
		}
	}
	return false
}
