// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/httpx"
)

// outbound is the shared outbound client the catalogue gets in production:
// it sends each request once and never follows a redirect by itself.
func outbound(s *httptest.Server, allow ...string) Doer {
	return httpx.New(httpx.Options{Transport: s.Client().Transport, MaxRetries: -1, Allow: allow})
}

// releasePage answers the configured catalogue address the way a release
// download page does: every file redirects to an asset host.
type releasePage struct {
	*httptest.Server
	conditional atomic.Int32 // requests that carried If-None-Match
}

func newReleasePage(t *testing.T, assets string) *releasePage {
	t.Helper()
	p := &releasePage{}
	p.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" {
			p.conditional.Add(1)
		}
		http.Redirect(w, r, assets+r.URL.Path+"?signature=abc", http.StatusFound)
	}))
	t.Cleanup(p.Close)
	return p
}

func newTLSCatalogue(t *testing.T) *catalogueServer {
	t.Helper()
	return serveCatalogue(t, true, httptest.NewTLSServer)
}

func TestFetcherFollowsARedirectToTheAssetHost(t *testing.T) {
	assets := newTLSCatalogue(t)
	page := newReleasePage(t, assets.URL)
	_, key := testKey()
	f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(page.Server), Keys: []Key{key}, MaxModule: 32 << 20}
	url := page.URL + "/plugins-index.json"
	s, err := f.Get(context.Background(), url, false)
	if err != nil || len(s.Index.Plugins) != 1 || s.URL != url {
		t.Fatalf("catalogue behind a redirect: %+v %v", s, err)
	}
	mod, err := Download(context.Background(), outbound(page.Server), url, s.Index.Plugins[0])
	if err != nil || len(mod) == 0 {
		t.Fatalf("module behind a redirect: %v", err)
	}
}

func TestFetcherRevalidatesWithTheHostThatGaveTheETag(t *testing.T) {
	assets := newTLSCatalogue(t)
	page := newReleasePage(t, assets.URL)
	_, key := testKey()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(page.Server), Keys: []Key{key}, MaxModule: 32 << 20, Now: func() time.Time { return now }}
	url := page.URL + "/plugins-index.json"
	if _, err := f.Get(context.Background(), url, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	s, err := f.Get(context.Background(), url, true)
	if err != nil || s.Stale || !s.FetchedAt.Equal(now) || len(s.Index.Plugins) != 1 {
		t.Fatalf("refresh through a redirect: %+v %v", s, err)
	}
	if assets.notModified.Load() != 1 {
		t.Fatalf("the asset host was not asked conditionally (not-modified answers = %d)", assets.notModified.Load())
	}
	if page.conditional.Load() != 0 {
		t.Fatal("the ETag was sent to a host that did not give it")
	}
}

func TestFetcherRedirectRefusals(t *testing.T) {
	for _, c := range []struct {
		name     string
		location func(base string, hop int) string
		want     string
		requests int32 // requests sent before the refusal
	}{
		{"to plain http", func(base string, _ int) string { return "http://" + strings.TrimPrefix(base, "https://") + "/x" },
			"redirected from https to plain http", 1},
		{"to another scheme", func(string, int) string { return "ftp://mirror.example/plugins-index.json" },
			`redirected to an unsupported "ftp" address`, 1},
		{"without a Location", func(string, int) string { return "" }, "redirect without a Location", 1},
		{"back to the start", func(base string, hop int) string { return base + []string{"/b", "/a"}[hop%2] },
			"redirects in a loop", 2},
		{"in a loop further on", func(base string, hop int) string { return base + []string{"/b", "/c"}[hop%2] },
			"redirects in a loop", 3},
		{"too often", func(base string, hop int) string { return base + "/hop" + string(rune('a'+hop)) },
			"redirected more than 5 times", maxRedirects + 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var hops atomic.Int32
			var srv *httptest.Server
			srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", c.location(srv.URL, int(hops.Add(1)-1)))
				w.WriteHeader(http.StatusFound)
			}))
			t.Cleanup(srv.Close)
			_, key := testKey()
			f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(srv), Keys: []Key{key}, MaxModule: 32 << 20}
			_, err := f.Get(context.Background(), srv.URL+"/a", false)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if hops.Load() != c.requests {
				t.Fatalf("%d requests sent, want %d", hops.Load(), c.requests)
			}
		})
	}
}

func TestFetcherFollowsRedirectsUpToTheLimit(t *testing.T) {
	assets := newTLSCatalogue(t)
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := len(r.URL.Path) - len(strings.TrimLeft(r.URL.Path, "/"))
		if n == maxRedirects { // the last allowed hop leaves for the asset host
			http.Redirect(w, r, assets.URL+"/"+strings.TrimLeft(r.URL.Path, "/"), http.StatusTemporaryRedirect)
			return
		}
		http.Redirect(w, r, srv.URL+"/"+r.URL.Path, http.StatusMovedPermanently)
	}))
	t.Cleanup(srv.Close)
	_, key := testKey()
	f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(srv), Keys: []Key{key}, MaxModule: 32 << 20}
	if _, err := f.Get(context.Background(), srv.URL+"/plugins-index.json", false); err != nil {
		t.Fatalf("%d redirects were refused: %v", maxRedirects, err)
	}
}

func TestFetcherAllowsHTTPWhenTheCatalogueIsHTTP(t *testing.T) {
	cs := newCatalogueServer(t, true)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, cs.URL+r.URL.Path, http.StatusSeeOther)
	}))
	t.Cleanup(page.Close)
	_, key := testKey()
	f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(page), Keys: []Key{key}, MaxModule: 32 << 20}
	if _, err := f.Get(context.Background(), page.URL+"/plugins-index.json", false); err != nil {
		t.Fatalf("http catalogue behind an http redirect: %v", err)
	}
}

func TestRedirectTargetsPassTheEgressAllowList(t *testing.T) {
	assets := newTLSCatalogue(t)
	page := newReleasePage(t, strings.Replace(assets.URL, "127.0.0.1", "localhost", 1))
	_, key := testKey()
	f := &Fetcher{Dir: t.TempDir(), HTTP: outbound(page.Server, "127.0.0.1"), Keys: []Key{key}, MaxModule: 32 << 20}
	_, err := f.Get(context.Background(), page.URL+"/plugins-index.json", false)
	if blocked := (httpx.ErrEgressBlocked{}); !errors.As(err, &blocked) || blocked.Host != "localhost" {
		t.Fatalf("redirect off the allow list: %v", err)
	}
}

func TestDownloadFollowsTheSameRedirectRules(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+strings.TrimPrefix(srv.URL, "https://")+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	e := entryFor(fakeModule(testManifest))
	_, err := Download(context.Background(), outbound(srv), srv.URL+"/plugins-index.json", e)
	if err == nil || !strings.Contains(err.Error(), "redirected from https to plain http") {
		t.Fatalf("err = %v", err)
	}
}
