// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/testkit"
)

func serveBook(t *testing.T, b *Book) *httptest.Server {
	t.Helper()
	rt := routes{b: b, ping: 50 * time.Millisecond, flush: 20 * time.Millisecond,
		now: func() time.Time { return time.Date(2026, 12, 8, 3, 15, 0, 0, time.UTC) }}
	return testkit.Serve(t, func(m testkit.Mux) { rt.mount(m) })
}

type readBody struct {
	Next    uint64   `json:"next"`
	Dropped uint64   `json:"dropped"`
	Modules []string `json:"modules"`
	File    fileInfo `json:"file"`
	Lines   []struct {
		Seq     uint64            `json:"seq"`
		Level   string            `json:"level"`
		Module  string            `json:"module"`
		Message string            `json:"message"`
		Fields  map[string]any    `json:"fields"`
		Extra   map[string]string `json:"-"`
	} `json:"lines"`
}

func getLogs(t *testing.T, srv *httptest.Server, query string) (int, readBody) {
	t.Helper()
	code, body := testkit.Do(t, srv, "GET", "/api/v1/system/logs"+query, "")
	var out readBody
	if code == 200 {
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
	}
	return code, out
}

func TestReadFiltersAndReportsTheFile(t *testing.T) {
	b, _ := newBook(t, Options{Files: 2})
	log := b.Logger()
	log.Info("started", "module", "server")
	log.Warn("client unreachable", "module", "queue", "client", "qbit")
	log.Error("disk full", "module", "store")
	srv := serveBook(t, b)
	code, all := getLogs(t, srv, "")
	if code != 200 || len(all.Lines) != 3 || all.Next != 3 || all.Dropped != 0 || !all.File.Available || all.File.SizeBytes == 0 {
		t.Fatalf("%d %+v", code, all)
	}
	if strings.Join(all.Modules, ",") != "queue,server,store" {
		t.Fatal(all.Modules)
	}
	_, warn := getLogs(t, srv, "?level=warn&module=queue&text=QBIT")
	if len(warn.Lines) != 1 || warn.Lines[0].Message != "client unreachable" || warn.Lines[0].Fields["client"] != "qbit" || warn.Lines[0].Level != "warn" {
		t.Fatalf("%+v", warn)
	}
	_, since := getLogs(t, srv, "?since=2&limit=1")
	if len(since.Lines) != 1 || since.Lines[0].Seq != 3 {
		t.Fatalf("%+v", since)
	}
	_, last := getLogs(t, srv, "?limit=1")
	if len(last.Lines) != 1 || last.Lines[0].Seq != 3 {
		t.Fatal("limit keeps the newest")
	}
	for q, want := range map[string]string{"?level=loud": `"code":"invalid_level"`, "?limit=0": `"code":"invalid_limit"`,
		"?limit=10001": `"code":"invalid_limit"`, "?limit=x": `"field":"limit"`} {
		code, body := testkit.Do(t, srv, "GET", "/api/v1/system/logs"+q, "")
		if code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
	if code, _ := getLogs(t, srv, "?limit=10000"); code != 200 {
		t.Fatal("limit at the cap refused")
	}
}

func TestReadWithoutAFile(t *testing.T) {
	b, _ := newBook(t, Options{Files: 0})
	_, body := getLogs(t, serveBook(t, b), "")
	if body.File.Available || body.Lines == nil && body.Next != 0 {
		t.Fatalf("%+v", body)
	}
	code, raw := testkit.Do(t, serveBook(t, b), "GET", "/api/v1/system/logs", "")
	if code != 200 || !strings.Contains(raw, `"lines":[]`) {
		t.Fatal(raw)
	}
}

func TestReadEncodesLineByLine(t *testing.T) {
	b, _ := newBook(t, Options{RecentLines: 10000})
	log := b.Logger()
	for i := range 10000 {
		log.Info(strings.Repeat("x", 300), "i", i)
	}
	srv := serveBook(t, b)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	resp, err := http.Get(srv.URL + "/api/v1/system/logs")
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64<<10)
	n := 0
	peak := uint64(0)
	for {
		k, err := resp.Body.Read(buf)
		n += k
		runtime.ReadMemStats(&after)
		peak = max(peak, after.HeapInuse)
		if err != nil {
			break
		}
	}
	resp.Body.Close()
	if n < 10000*300 {
		t.Fatalf("read %d bytes", n)
	}
	if grew := int64(peak) - int64(before.HeapInuse); grew > 1<<20 {
		t.Fatalf("heap grew %d bytes while answering", grew)
	}
}

func TestFileDownload(t *testing.T) {
	b, _ := newBook(t, Options{Files: 1})
	b.Logger().Info("in the file")
	srv := serveBook(t, b)
	resp, err := http.Get(srv.URL + "/api/v1/system/logs/file")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := make([]byte, 4096)
	n, _ := resp.Body.Read(body)
	path, _, _ := b.File()
	want, _ := os.ReadFile(path)
	if resp.StatusCode != 200 || string(body[:n]) != string(want) || resp.Header.Get("Content-Type") != "application/x-ndjson" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="lootarr-20261208T031500Z.log"` {
		t.Fatalf("%d %q %v", resp.StatusCode, body[:n], resp.Header)
	}
	off, _ := newBook(t, Options{Files: 0})
	if code, body := testkit.Do(t, serveBook(t, off), "GET", "/api/v1/system/logs/file", ""); code != 404 || !strings.Contains(body, "no_log_file") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestFileVanishedIsNotFound(t *testing.T) {
	b, _ := newBook(t, Options{Files: 1})
	b.Logger().Info("x")
	path, _, _ := b.File()
	_ = os.Remove(path)
	if code, _ := testkit.Do(t, serveBook(t, b), "GET", "/api/v1/system/logs/file", ""); code != 404 {
		t.Fatal(code)
	}
}
