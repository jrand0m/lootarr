// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/tv"
)

type fakeTV struct {
	items    []tv.CalendarItem
	err      error
	from, to time.Time
}

func (f *fakeTV) Upcoming(_ context.Context, from, to time.Time) ([]tv.CalendarItem, error) {
	f.from, f.to = from, to
	return f.items, f.err
}

type fakeMovies struct {
	list []domain.Movie
	err  error
}

func (f *fakeMovies) ReleasingBetween(_ context.Context, _, _ time.Time, fn func(domain.Movie) error) error {
	for _, m := range f.list {
		if err := fn(m); err != nil {
			return err
		}
	}
	return f.err
}

type fakeLive struct {
	items map[domain.MediaKind]map[int64]bool
	err   error
}

func (f *fakeLive) LiveItems(_ context.Context, k domain.MediaKind) (map[int64]bool, error) {
	return f.items[k], f.err
}

type env struct {
	tv    *fakeTV
	mv    *fakeMovies
	live  *fakeLive
	modes map[domain.MediaKind]domain.KindMode
	d     Deps
}

func newEnv() *env {
	e := &env{tv: &fakeTV{items: []tv.CalendarItem{episode(5, day(1), 0)}},
		mv:    &fakeMovies{list: []domain.Movie{{ID: 3, Title: "Movie", Monitored: true, Digital: day(2)}}},
		live:  &fakeLive{items: map[domain.MediaKind]map[int64]bool{domain.KindTV: {5: true}}},
		modes: map[domain.MediaKind]domain.KindMode{domain.KindTV: domain.ModeActive, domain.KindMovie: domain.ModeActive}}
	e.d = Deps{TV: e.tv, Movies: e.mv, Queue: e.live,
		Modes: func(k domain.MediaKind) domain.KindMode { return e.modes[k] }, Now: func() time.Time { return now }}
	return e
}

func (e *env) serve(t *testing.T) *httptest.Server {
	return testkit.Serve(t, func(m testkit.Mux) { e.d.Mount(m) })
}

type readAnswer struct {
	From  time.Time `json:"from"`
	To    time.Time `json:"to"`
	Items []Entry   `json:"items"`
}

func TestCalendarReadJoinsKindsWithTheirStatus(t *testing.T) {
	e := newEnv()
	srv := e.serve(t)
	code, body := testkit.Do(t, srv, "GET", "/api/v1/calendar?from=2026-12-07&to=2026-12-14", "")
	var a readAnswer
	if err := json.Unmarshal([]byte(body), &a); code != 200 || err != nil || !a.From.Equal(from) || !a.To.Equal(to) || len(a.Items) != 2 {
		t.Fatal(code, body)
	}
	if a.Items[0].ID != "episode-5" || a.Items[0].Status != StatusQueued || a.Items[1].ID != "movie-3-digital" || !e.tv.from.Equal(from) || !e.tv.to.Equal(to) {
		t.Fatalf("%s", body)
	}
	if !strings.Contains(body, `"from":"2026-12-07T00:00:00Z"`) || !strings.Contains(body, `"allDay":true`) {
		t.Fatalf("%s", body)
	}
	e.modes[domain.KindMovie] = domain.ModeDisabled
	_, body = testkit.Do(t, srv, "GET", "/api/v1/calendar?from=2026-12-07", "")
	if a = (readAnswer{}); json.Unmarshal([]byte(body), &a) != nil || len(a.Items) != 1 || a.Items[0].Kind != domain.KindTV {
		t.Fatalf("a disabled kind contributes nothing: %s", body)
	}
	e.modes[domain.KindTV], e.modes[domain.KindMovie] = domain.ModeDisabled, domain.ModeShadow
	e.tv.err = errors.New("never read")
	_, body = testkit.Do(t, srv, "GET", "/api/v1/calendar", "")
	if a = (readAnswer{}); json.Unmarshal([]byte(body), &a) != nil || len(a.Items) != 1 || a.Items[0].Kind != domain.KindMovie || !a.From.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("shadow kinds show, the default window starts today: %s", body)
	}
}

func TestCalendarReadRefusesBadWindowsAndReportsFailures(t *testing.T) {
	e := newEnv()
	srv := e.serve(t)
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/calendar?from=2026-01-01&to=2026-04-01", ""); code != 400 || !strings.Contains(body, `"field":"to"`) ||
		!strings.Contains(body, `"code":"invalid"`) {
		t.Fatal(code, body)
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/calendar?from=x", ""); code != 400 || !strings.Contains(body, `"field":"from"`) {
		t.Fatal(code, body)
	}
	e.tv.err = errors.New("tv unreadable")
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/calendar", ""); code != 500 || !strings.Contains(body, `"code":"internal"`) {
		t.Fatal(code, body)
	}
	e.tv.err, e.mv.err = nil, errors.New("movies unreadable")
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/calendar", ""); code != 500 {
		t.Fatal(code)
	}
	e.mv.err, e.live.err = nil, errors.New("queue unreadable")
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/calendar", ""); code != 500 {
		t.Fatal(code)
	}
}

// feedMux is a FeedMounter that admits requests carrying ok=1.
type feedMux struct{ *http.ServeMux }

func (m feedMux) HandleFeed(p string, h, deny http.HandlerFunc) {
	m.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ok") == "1" {
			h(w, r)
			return
		}
		deny(w, r)
	})
}

func TestFeedServesTheMonthAheadAsICalendar(t *testing.T) {
	e := newEnv()
	m := feedMux{http.NewServeMux()}
	e.d.MountFeed(m)
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + "/feed/calendar.ics?ok=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/calendar; charset=utf-8" || resp.Header.Get("Cache-Control") != "private, max-age=300" ||
		!strings.Contains(b.String(), "UID:episode-5@lootarr\r\n") || !strings.Contains(b.String(), "UID:movie-3-digital@lootarr\r\n") {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, b.String())
	}
	if !e.tv.from.Equal(now.AddDate(0, 0, -7)) || !e.tv.to.Equal(now.AddDate(0, 0, 28)) {
		t.Fatalf("window %v %v", e.tv.from, e.tv.to)
	}
	denied, err := http.Get(srv.URL + "/feed/calendar.ics")
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Body.Close()
	var d bytes.Buffer
	_, _ = d.ReadFrom(denied.Body)
	if denied.StatusCode != 401 || denied.Header.Get("WWW-Authenticate") != "Bearer" || !strings.HasPrefix(denied.Header.Get("Content-Type"), "text/plain") ||
		d.String() != "a valid API key is required\n" {
		t.Fatalf("%d %v %q", denied.StatusCode, denied.Header, d.String())
	}
	e.tv.err = errors.New("tv unreadable")
	failed, err := http.Get(srv.URL + "/feed/calendar.ics?ok=1")
	if err != nil {
		t.Fatal(err)
	}
	defer failed.Body.Close()
	if failed.StatusCode != 500 || !strings.HasPrefix(failed.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("%d %v", failed.StatusCode, failed.Header)
	}
}
