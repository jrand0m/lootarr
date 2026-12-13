// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package hostpace

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestQueueIsSharedPerHostAndSpacesRequests(t *testing.T) {
	a, b := For("pace.example"), For("pace.example")
	if a != b || For("other.example") == a {
		t.Fatal("one queue per host")
	}
	start := time.Now()
	for range 3 {
		if err := a.Wait(context.Background(), 50*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 95*time.Millisecond {
		t.Fatalf("three slots at 50ms took %s", took)
	}
	a.Hold(80 * time.Millisecond)
	start = time.Now()
	if err := a.Wait(context.Background(), 0); err != nil || time.Since(start) < 70*time.Millisecond {
		t.Fatalf("hold pushes the next slot back: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.Hold(time.Hour)
	if err := a.Wait(ctx, 0); err == nil {
		t.Fatal("a cancelled wait fails")
	}
}

func TestInterval(t *testing.T) {
	if Interval(10, true) != time.Second || Interval(0, true) != 10*time.Second || Interval(0.5, true) != 2*time.Second {
		t.Fatal("a capped host stays at or under one request per second")
	}
	if Interval(4, false) != 250*time.Millisecond || Interval(0, false) != 10*time.Second || Interval(0.05, false) != 20*time.Second {
		t.Fatal("an uncapped host uses its own rate")
	}
}

func TestRetryAfterAndCanWait(t *testing.T) {
	if RetryAfter(http.Header{}, time.Second, time.Minute) != time.Second ||
		RetryAfter(http.Header{"Retry-After": {"-1"}}, time.Second, time.Minute) != time.Second ||
		RetryAfter(http.Header{"Retry-After": {"5"}}, time.Second, time.Minute) != 5*time.Second ||
		RetryAfter(http.Header{"Retry-After": {"0"}}, time.Second, time.Minute) != 0 ||
		RetryAfter(http.Header{"Retry-After": {"999"}}, time.Second, time.Minute) != time.Minute {
		t.Fatal("retry after")
	}
	if !CanWait(context.Background(), time.Hour) {
		t.Fatal("no deadline can wait")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if CanWait(ctx, time.Minute) || !CanWait(ctx, time.Millisecond) {
		t.Fatal("deadline")
	}
}

func TestWaitingNeedsMoreThanTheTimeLeft(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	deadline := now.Add(time.Second)
	if !canWait(deadline, now, time.Second-time.Nanosecond) || canWait(deadline, now, time.Second) || canWait(deadline, now, 2*time.Second) {
		t.Fatal("a wait fits only when more than it is left")
	}
}

type served struct {
	status []int
	body   string
	ua     []string
}

func (s *served) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.ua = append(s.ua, r.Header.Get("User-Agent")+"|"+r.Header.Get("Accept"))
	st := http.StatusOK
	if len(s.status) > 0 {
		st, s.status = s.status[0], s.status[1:]
	}
	w.Header().Set("Retry-After", "0")
	w.WriteHeader(st)
	_, _ = w.Write([]byte(s.body))
}

func fetch(t *testing.T, s *served, ctx context.Context) (map[string]int, error) {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	f := Fetcher{Service: "svc", Queue: For(srv.URL), UA: "ua/1", Busy: http.StatusTooManyRequests,
		Fallback: time.Millisecond, Limit: time.Second, MaxBody: 64}
	var out map[string]int
	err := f.JSON(ctx, srv.Client(), srv.URL+"/x?y=1", &out)
	return out, err
}

func TestFetcherJSON(t *testing.T) {
	s := &served{body: `{"a":1}`}
	out, err := fetch(t, s, context.Background())
	if err != nil || out["a"] != 1 || s.ua[0] != "ua/1|application/json" {
		t.Fatalf("%v %v %v", out, err, s.ua)
	}
	s = &served{status: []int{http.StatusTooManyRequests}, body: `{"a":2}`}
	if out, err := fetch(t, s, context.Background()); err != nil || out["a"] != 2 || len(s.ua) != 2 {
		t.Fatalf("busy is retried once: %v %v", out, err)
	}
	s = &served{status: []int{http.StatusTooManyRequests, http.StatusTooManyRequests}}
	if _, err := fetch(t, s, context.Background()); err == nil || len(s.ua) != 2 {
		t.Fatalf("busy twice fails: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	f := Fetcher{Service: "svc", Queue: For(srv.URL), Busy: http.StatusTooManyRequests, Limit: 30 * time.Second}
	if err := f.JSON(ctx, srv.Client(), srv.URL, &struct{}{}); err == nil {
		t.Fatal("a busy answer the caller cannot wait for fails")
	}
}

func TestFetcherErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		check  func(error) bool
	}{
		{http.StatusNotFound, "", func(err error) bool {
			return errors.Is(err, plugin.ErrNotFound) && strings.Contains(err.Error(), "svc /x")
		}},
		{http.StatusUnauthorized, "", func(err error) bool { return plugin.ClassOf(err) == plugin.ClassifyStatus(http.StatusUnauthorized) }},
		{http.StatusTeapot, "", func(err error) bool { return plugin.ClassOf(err) == plugin.ClassServerError }},
		{http.StatusBadRequest, "{}", func(err error) bool { return plugin.ClassOf(err) == plugin.ClassServerError }},
		{http.StatusOK, "{", func(err error) bool {
			return plugin.ClassOf(err) == plugin.ClassParse && strings.Contains(err.Error(), "svc /x")
		}},
		{http.StatusOK, strings.Repeat(" ", 100) + "{}", func(err error) bool { return err != nil }},
	}
	for _, c := range cases {
		_, err := fetch(t, &served{status: []int{c.status}, body: c.body}, context.Background())
		if !c.check(err) {
			t.Errorf("%d %q: %v", c.status, c.body, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	For("cancel.example").Hold(time.Hour)
	f := Fetcher{Queue: For("cancel.example")}
	if err := f.JSON(ctx, http.DefaultClient, "http://cancel.example", nil); err == nil {
		t.Fatal("a cancelled wait fails")
	}
	if pathOf("::") != "::" || pathOf("http://h/p?q") != "/p" {
		t.Fatal("path of")
	}
	f = Fetcher{Queue: For("bad.example")}
	if err := f.JSON(context.Background(), http.DefaultClient, "http://bad host/", nil); plugin.ClassOf(err) != plugin.ClassConfig {
		t.Fatalf("bad url: %v", err)
	}
}

func TestPerSecond(t *testing.T) {
	if PerSecond(plugin.Settings{}) != 1 || PerSecond(plugin.Settings{"requestsPerSecond": 3}) != 3 ||
		PerSecond(plugin.Settings{"requestsPerSecond": 0.5}) != 0.5 || PerSecond(plugin.Settings{"requestsPerSecond": "x"}) != 1 {
		t.Fatal("per second")
	}
}
