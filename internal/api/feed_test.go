// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"io"
	"net/http"
	"testing"
)

func feedProbe(m Mounter) {
	m.(FeedMounter).HandleFeed("GET /feed/probe", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "fed") },
		func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "denied", http.StatusUnauthorized) })
}

func (e *env) feed(t *testing.T, path string, hdr ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := e.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestFeedRoutesAdmitBothKeysFromTheAddressOrHeaders(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.Mounts = []func(Mounter){feedProbe} })
	full := e.key(t)
	_, m := e.do(t, "GET", "/api/v1/auth/apikey/readonly", "", "X-Api-Key", full)
	ro := m["apiKey"].(string)
	admitted := [][]string{
		{"/feed/probe?apikey=" + ro}, {"/feed/probe?apikey=" + full},
		{"/feed/probe", "X-Api-Key", ro}, {"/feed/probe", "Authorization", "Bearer " + ro}, {"/feed/probe", "X-Api-Key", full},
	}
	for _, a := range admitted {
		if code, body := e.feed(t, a[0], a[1:]...); code != 200 || body != "fed" {
			t.Errorf("%v: %d %s", a, code, body)
		}
	}
	refused := [][]string{{"/feed/probe"}, {"/feed/probe?apikey=wrong"}, {"/feed/probe", "X-Api-Key", "wrong"}, {"/feed/probe?apikey="}}
	for _, r := range refused {
		if code, body := e.feed(t, r[0], r[1:]...); code != 401 || body != "denied\n" {
			t.Errorf("%v: %d %s", r, code, body)
		}
	}
	if code, _ := e.do(t, "GET", "/api/v1/system/status?apikey="+ro, ""); code != 401 {
		t.Fatalf("the read-only key in the address never opens the API: %d", code)
	}
	if code, _ := e.do(t, "GET", "/api/v1/system/status", "", "X-Api-Key", ro); code != 401 {
		t.Fatalf("nor in a header: %d", code)
	}
	e.do(t, "POST", "/api/v1/auth/apikey/readonly/rotate", "", "X-Api-Key", full)
	if code, _ := e.feed(t, "/feed/probe?apikey="+ro); code != 401 {
		t.Fatalf("a rotated key ends the feed: %d", code)
	}
	if code, _ := e.do(t, "POST", "/api/v1/auth/setup", `{"username":"admin","password":"correct horse"}`); code != 200 {
		t.Fatal("setup")
	}
	if code, _ := e.feed(t, "/feed/probe"); code != 401 {
		t.Fatalf("a session alone does not open a feed: %d", code)
	}
}

func TestFeedRoutesLiveUnderTheBasePath(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.BasePath = "/lootarr"; d.Mounts = []func(Mounter){feedProbe} })
	if code, body := e.feed(t, "/lootarr/feed/probe?apikey="+e.key(t)); code != 200 || body != "fed" {
		t.Fatalf("%d %s", code, body)
	}
}
