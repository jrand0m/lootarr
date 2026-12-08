// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func indexCount(i int) Count { return Count{Seeders: i + 1, Leechers: 1000 + i} }

func fast() *Scraper { return &Scraper{Timeout: 400 * time.Millisecond} }

func wantIndexed(t *testing.T, got map[string]Count, n int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("got %d hashes, want %d", len(got), n)
	}
	for i, h := range hashes(n) {
		if got[h] != indexCount(i) {
			t.Fatalf("hash %d: %+v, want %+v", i, got[h], indexCount(i))
		}
	}
}

func TestCountsBatchesEveryTrackerBySeventy(t *testing.T) {
	const n = 150
	udp := newUDPTracker(t, counts(t, n, indexCount), "")
	web := newHTTPTracker(t, counts(t, n, indexCount))
	for name, url := range map[string]string{"udp": udp.url(), "http": web.srv.URL + "/announce"} {
		t.Run(name, func(t *testing.T) {
			wantIndexed(t, fast().Counts(t.Context(), map[string][]string{url: hashes(n)}), n)
		})
	}
	if connects, scrapes := udp.stats(); connects != 3 || !reflect.DeepEqual(scrapes, []int{10, 70, 70}) {
		t.Errorf("udp: %d connects, batches %v", connects, scrapes)
	}
	if _, batches := web.stats(); !reflect.DeepEqual(batches, []int{10, 70, 70}) {
		t.Errorf("http batches %v", batches)
	}
}

func TestCountsTakesTheMaximumOverTrackers(t *testing.T) {
	a, b, only := hexHash(1), hexHash(2), hexHash(3)
	udp := newUDPTracker(t, map[hash]Count{rawHash(t, a): {10, 3}, rawHash(t, b): {1, 1}}, "")
	web := newHTTPTracker(t, map[hash]Count{rawHash(t, a): {4, 9}, rawHash(t, b): {2, 0}, rawHash(t, only): {7, 8}})
	got := fast().Counts(t.Context(), map[string][]string{
		udp.url():                   {a, b},
		web.srv.URL + "/announce":   {a, b, only},
		"udp://127.0.0.1:1/annnnce": {a},
	})
	want := map[string]Count{a: {10, 9}, b: {2, 1}, only: {7, 8}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCountsKeysResultsByTheCallersSpellingAndIgnoresOtherHashes(t *testing.T) {
	upper := strings.ToUpper(hexHash(0xabc))
	web := newHTTPTracker(t, map[hash]Count{rawHash(t, upper): {3, 4}})
	web.extra = true
	asked := []string{upper, hexHash(7), "abc", strings.Repeat("a", 64), "zz" + upper[2:], "1220" + upper[4:] + "ab", hexHash(8) + "0"}
	got := fast().Counts(t.Context(), map[string][]string{web.srv.URL + "/announce": asked})
	if want := map[string]Count{upper: {3, 4}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, batches := web.stats(); !reflect.DeepEqual(batches, []int{2}) {
		t.Fatalf("batches %v, want only the v1 hashes", batches)
	}
}

func TestCountsSkipsTrackersItCannotScrape(t *testing.T) {
	web := newHTTPTracker(t, counts(t, 1, indexCount))
	got := fast().Counts(t.Context(), map[string][]string{
		web.srv.URL + "/tracker":    {hexHash(0)},
		web.srv.URL + "/announce/x": {hexHash(0)},
		web.srv.URL:                 {hexHash(0)},
		"wss://" + web.srv.Listener.Addr().String() + "/announce": {hexHash(0)},
		"%zz://bad":                 {hexHash(0)},
		web.srv.URL + "/a/announce": {"not a hash"},
	})
	if requests, _ := web.stats(); len(got) != 0 || len(requests) != 0 {
		t.Fatalf("got %v after %d requests", got, len(requests))
	}
}

func TestHTTPScrapeURLKeepsSuffixAndQuery(t *testing.T) {
	for announce, want := range map[string]string{
		"/x/announce.php?passkey=abc&b=1": "/x/scrape.php?passkey=abc&b=1&info_hash=",
		"/announce":                       "/scrape?info_hash=",
	} {
		web := newHTTPTracker(t, counts(t, 1, indexCount))
		wantIndexed(t, fast().Counts(t.Context(), map[string][]string{web.srv.URL + announce: hashes(1)}), 1)
		requests, _ := web.stats()
		if got := requests[0].URL.RequestURI(); len(requests) != 1 || !strings.HasPrefix(got, want) {
			t.Errorf("%s: requested %s, want prefix %s", announce, got, want)
		}
	}
}

func TestHTTPTrackerFailures(t *testing.T) {
	write := func(status int, body string) func(int, http.ResponseWriter) bool {
		return func(_ int, w http.ResponseWriter) bool {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
			return true
		}
	}
	for name, reply := range map[string]func(int, http.ResponseWriter) bool{
		"failure reason": write(200, "d14:failure reason6:bannede"),
		"status":         write(500, "d5:filesdee"),
		"not a dict":     write(200, "li1ee"),
		"garbage":        write(200, "<html>"),
		"cut short": func(_ int, w http.ResponseWriter) bool {
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("d5:files"))
			return true
		},
	} {
		t.Run(name, func(t *testing.T) {
			web := newHTTPTracker(t, counts(t, 1, indexCount))
			web.reply = reply
			if got := fast().Counts(t.Context(), map[string][]string{web.srv.URL + "/announce": hashes(1)}); len(got) != 0 {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestHTTPScrapeTolerantOfOddEntries(t *testing.T) {
	h := rawHash(t, hexHash(0))
	web := newHTTPTracker(t, nil)
	web.reply = func(_ int, w http.ResponseWriter) bool {
		_, _ = w.Write([]byte("d5:filesd20:" + string(h[:]) + "d10:incompletei2ee3:abcd8:completei1ee" +
			"20:" + strings.Repeat("y", 20) + "i5eee"))
		return true
	}
	got := fast().Counts(t.Context(), map[string][]string{web.srv.URL + "/announce": hashes(1)})
	if want := map[string]Count{hexHash(0): {0, 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestATrackerStopsAtItsFirstFailedBatch(t *testing.T) {
	web := newHTTPTracker(t, counts(t, 140, indexCount))
	web.reply = func(n int, w http.ResponseWriter) bool {
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return n == 1
	}
	got := fast().Counts(t.Context(), map[string][]string{web.srv.URL + "/announce": hashes(140)})
	if requests, _ := web.stats(); len(got) != 0 || len(requests) != 1 {
		t.Fatalf("got %d hashes after %d requests", len(got), len(requests))
	}
}

func TestHTTPRequestsAreBoundedByTimeout(t *testing.T) {
	web := newHTTPTracker(t, counts(t, 1, indexCount))
	web.reply = func(_ int, w http.ResponseWriter) bool {
		time.Sleep(time.Second)
		return false
	}
	s := &Scraper{Timeout: 100 * time.Millisecond, HTTP: &http.Client{}}
	start := time.Now()
	got := s.Counts(t.Context(), map[string][]string{web.srv.URL + "/announce": hashes(1)})
	if took := time.Since(start); len(got) != 0 || took > 700*time.Millisecond {
		t.Fatalf("got %v after %v", got, took)
	}
}

func TestCancellationReturnsWhatWasGathered(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	web := newHTTPTracker(t, counts(t, 200, indexCount))
	web.reply = func(n int, _ http.ResponseWriter) bool {
		if n == 2 {
			cancel()
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}
	got := fast().Counts(ctx, map[string][]string{web.srv.URL + "/announce": hashes(200)})
	if requests, _ := web.stats(); len(got) != 70 || len(requests) != 2 {
		t.Fatalf("got %d hashes after %d requests", len(got), len(requests))
	}
}

func TestCancelledBeforehandAsksNobody(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	udp := newUDPTracker(t, counts(t, 1, indexCount), "")
	web := newHTTPTracker(t, counts(t, 1, indexCount))
	got := (&Scraper{}).Counts(ctx, map[string][]string{udp.url(): hashes(1), web.srv.URL + "/announce": hashes(1)})
	requests, _ := web.stats()
	if connects, _ := udp.stats(); len(got) != 0 || len(requests) != 0 || connects != 0 {
		t.Fatalf("got %v, %d http requests, %d udp connects", got, len(requests), connects)
	}
}

func TestAtMostEightTrackersAtOnce(t *testing.T) {
	var mu sync.Mutex
	inFlight, peak := 0, 0
	web := newHTTPTracker(t, counts(t, 1, indexCount))
	web.reply = func(int, http.ResponseWriter) bool {
		mu.Lock()
		inFlight++
		peak = max(peak, inFlight)
		mu.Unlock()
		time.Sleep(150 * time.Millisecond)
		mu.Lock()
		inFlight--
		mu.Unlock()
		return false
	}
	byTracker := map[string][]string{}
	for i := range 20 {
		byTracker[web.srv.URL+"/t"+strconv.Itoa(i)+"/announce"] = hashes(1)
	}
	wantIndexed(t, (&Scraper{}).Counts(t.Context(), byTracker), 1)
	if requests, _ := web.stats(); peak != maxTrackers || len(requests) != 20 {
		t.Fatalf("peak %d trackers at once over %d requests", peak, len(requests))
	}
}

func TestUDPTrackerFailures(t *testing.T) {
	for _, mode := range []string{"error", "short", "tiny", "tx", "action", "connShort"} {
		t.Run(mode, func(t *testing.T) {
			udp := newUDPTracker(t, counts(t, 2, indexCount), mode)
			if got := fast().Counts(t.Context(), map[string][]string{udp.url(): hashes(2)}); len(got) != 0 {
				t.Fatalf("got %v", got)
			}
			if connects, _ := udp.stats(); connects != 1 {
				t.Fatalf("%d connects, want no retry", connects)
			}
		})
	}
}

func TestUDPRetriesOnceOnTimeout(t *testing.T) {
	for mode, want := range map[string]int{"dropFirst": 1, "silent": 0} {
		t.Run(mode, func(t *testing.T) {
			udp := newUDPTracker(t, counts(t, 1, indexCount), mode)
			s := &Scraper{Timeout: 200 * time.Millisecond}
			start := time.Now()
			got := s.Counts(t.Context(), map[string][]string{udp.url(): hashes(1)})
			took := time.Since(start)
			if connects, _ := udp.stats(); len(got) != want || connects != 2 {
				t.Fatalf("got %v after %d connects", got, connects)
			}
			if took > 380*time.Millisecond {
				t.Fatalf("took %v, want both attempts within the timeout", took)
			}
		})
	}
}

func TestUDPDialAndWriteFailures(t *testing.T) {
	udp := newUDPTracker(t, counts(t, 1, indexCount), "")
	for name, dial := range map[string]func(context.Context, string, string) (net.Conn, error){
		"dial": func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no route") },
		"write": func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if err == nil {
				err = conn.Close()
			}
			return conn, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := &Scraper{Timeout: time.Second, Dial: dial}
			if got := s.Counts(t.Context(), map[string][]string{udp.url(): hashes(1)}); len(got) != 0 {
				t.Fatalf("got %v", got)
			}
		})
	}
	if connects, _ := udp.stats(); connects != 0 {
		t.Fatalf("%d connects reached the tracker", connects)
	}
}

func TestDefaults(t *testing.T) {
	var s Scraper
	if s.timeout() != 15*time.Second || s.client().Timeout != 15*time.Second {
		t.Fatalf("timeout %v, client timeout %v", s.timeout(), s.client().Timeout)
	}
	if tiny := (Scraper{Timeout: 1}); tiny.timeout() != 1 {
		t.Fatalf("one nanosecond timeout read as %v", tiny.timeout())
	}
	custom := &http.Client{}
	s = Scraper{Timeout: time.Second, HTTP: custom}
	if s.timeout() != time.Second || s.client() != custom {
		t.Fatal("configured timeout or client ignored")
	}
}
