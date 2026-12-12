// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/testkit"
)

// openTail opens the stream and returns its lines as they arrive.
func openTail(t *testing.T, url string) (<-chan string, *http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan string, 1024)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 128<<10), 128<<10)
		for sc.Scan() {
			out <- sc.Text()
		}
		close(out)
	}()
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	return out, resp, cancel
}

func waitFor(t *testing.T, lines <-chan string, prefix string, within time.Duration) string {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("stream ended before %q", prefix)
			}
			if strings.HasPrefix(l, prefix) {
				return l
			}
		case <-deadline:
			t.Fatalf("no %q within %s", prefix, within)
		}
	}
}

func TestStreamDeliversNewLinesQuickly(t *testing.T) {
	b, _ := newBook(t, Options{})
	srv := serveBook(t, b)
	lines, resp, _ := openTail(t, srv.URL+"/api/v1/system/logs/stream?level=warn&module=queue")
	if resp.Header.Get("Content-Type") != "text/event-stream" || resp.StatusCode != 200 {
		t.Fatal(resp.Header)
	}
	waitFor(t, lines, "retry: 3000", time.Second)
	testkit.Eventually(t, time.Second, "subscribed", b.tails.active)
	b.Logger().Info("quiet", "module", "queue")
	b.Logger().Warn("other", "module", "store")
	start := time.Now()
	b.Logger().Warn("arrives", "module", "queue")
	waitFor(t, lines, "event: line", time.Second)
	data := waitFor(t, lines, "data: ", time.Second)
	if !strings.Contains(data, `"message":"arrives"`) || strings.Contains(data, "quiet") || time.Since(start) > time.Second {
		t.Fatal(data)
	}
	waitFor(t, lines, ": ping", time.Second)
}

func TestStreamReportsAGap(t *testing.T) {
	b, _ := newBook(t, Options{})
	srv := serveBook(t, b)
	sub, _ := b.Subscribe(Filter{})
	defer sub.Close()
	for range TailBuffer + 5 {
		b.tails.publish(&Line{Message: "x"})
	}
	buf := appendEvent(nil, sub.TakeDropped(), <-sub.C)
	if !strings.HasPrefix(string(buf), "event: gap\ndata: {\"dropped\":5}\n\nevent: line\ndata: {") {
		t.Fatal(string(buf))
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/system/logs/stream?level=x", ""); code != 400 || !strings.Contains(body, "invalid_level") {
		t.Fatal(body)
	}
}

func TestStreamRefusesANinthTailAndFreesOnClose(t *testing.T) {
	b, _ := newBook(t, Options{})
	srv := serveBook(t, b)
	var cancels []context.CancelFunc
	for range MaxTails {
		lines, _, cancel := openTail(t, srv.URL+"/api/v1/system/logs/stream")
		waitFor(t, lines, "retry:", time.Second)
		cancels = append(cancels, cancel)
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/system/logs/stream", ""); code != 429 || !strings.Contains(body, "too_many_tails") {
		t.Fatalf("%d %s", code, body)
	}
	for _, c := range cancels {
		c()
	}
	testkit.Eventually(t, 2*time.Second, "every tail closed", func() bool { return !b.tails.active() })
}
