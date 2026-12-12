// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// serveRig serves the routes; a request with X-Trust: local is treated as
// one let in for its private address.
func serveRig(t *testing.T, r *rig) *httptest.Server {
	t.Helper()
	mux := testkit.Mux{ServeMux: http.NewServeMux()}
	r.svc.Mount(mux)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mux.ServeHTTP(w, api.WithAuthMethod(req, req.Header.Get("X-Trust")))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestListEndpoint(t *testing.T) {
	next := at.Add(6 * 24 * time.Hour)
	r := newRig(t, func(o *Options) {
		o.Interval, o.Source, o.NextRun = 168*time.Hour, "file", func() *time.Time { return &next }
	})
	a, _ := r.svc.Run(context.Background(), Scheduled, BySchedule)
	_, _ = r.svc.Mark(a.Name, ByUser)
	code, body := testkit.Do(t, serveRig(t, r), "GET", "/api/v1/system/backups", "")
	var got listBody
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	want := Schedule{Enabled: true, IntervalSeconds: 604800, Keep: 4, NextRun: &next, IntervalKey: "data.backups.interval",
		KeepKey: "data.backups.keep", Source: "file"}
	if got.Schedule.NextRun == nil || !got.Schedule.NextRun.Equal(next) || got.Schedule.IntervalSeconds != want.IntervalSeconds ||
		got.Schedule.Keep != 4 || !got.Schedule.Enabled || got.Schedule.IntervalKey != want.IntervalKey || got.Schedule.KeepKey != want.KeepKey ||
		got.Schedule.Source != "file" {
		t.Fatalf("%+v", got.Schedule)
	}
	if got.FreeBytes != r.free || got.Command == nil || got.Restore == nil || got.Restore.State != Pending ||
		len(got.Archives) != 1 || !got.Archives[0].PendingRestore {
		t.Fatalf("%+v", got)
	}
}

func TestScheduleOff(t *testing.T) {
	r := newRig(t, func(o *Options) { o.NextRun = func() *time.Time { t.Fatal("asked for the next run"); return nil } })
	if sc := r.svc.Schedule(); sc.Enabled || sc.NextRun != nil || sc.IntervalSeconds != 0 {
		t.Fatalf("%+v", sc)
	}
	_, body := testkit.Do(t, serveRig(t, r), "GET", "/api/v1/system/backups", "")
	if strings.Contains(body, `"command"`) || strings.Contains(body, `"restore"`) || !strings.Contains(body, `"archives":[]`) {
		t.Fatal(body)
	}
}

func TestCreateEndpoint(t *testing.T) {
	block := make(chan struct{})
	r := newRig(t, func(o *Options) {
		snap := o.Snapshot
		o.Snapshot = func(ctx context.Context, dst string) error { <-block; return snap(ctx, dst) }
	})
	srv := serveRig(t, r)
	code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups", "")
	if code != 202 || !strings.Contains(body, `"state":"running"`) || !strings.Contains(body, `"name":"backup"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups", ""); code != 409 || !strings.Contains(body, "backup_running") {
		t.Fatalf("%d %s", code, body)
	}
	close(block)
	testkit.Eventually(t, 5*time.Second, "done", func() bool { return len(r.bus.Of(domain.EvBackupCompleted)) == 1 })
	r.free = 0
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups", ""); code != 507 || !strings.Contains(body, "insufficient_space") {
		t.Fatalf("%d %s", code, body)
	}
	if r.health.class != "disk_full" || len(r.bus.Of(domain.EvBackupFailed)) != 1 {
		t.Fatal("a refused backup is not reported")
	}
	if c := r.svc.Command(); c == nil || c.State != domain.CommandFailed {
		t.Fatalf("%+v", c)
	}
}

func TestDownloadEndpoint(t *testing.T) {
	r := newRig(t)
	a, _ := r.svc.Run(context.Background(), Manual, ByUser)
	pre := "lootarr-pre-v430-20261201T101500.db"
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), pre), []byte("db"), 0o600)
	srv := serveRig(t, r)
	for name, ctype := range map[string]string{a.Name: "application/gzip", pre: "application/vnd.sqlite3"} {
		for _, trust := range []string{"session", "apikey", ""} {
			req, _ := http.NewRequest("GET", srv.URL+"/api/v1/system/backups/"+name, nil)
			req.Header.Set("X-Trust", trust)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			want, _ := os.ReadFile(filepath.Join(r.svc.Dir(), name))
			if resp.StatusCode != 200 || string(b) != string(want) || resp.Header.Get("Content-Type") != ctype ||
				resp.Header.Get("Content-Disposition") != `attachment; filename="`+name+`"` {
				t.Fatalf("%s %s: %d %v", name, trust, resp.StatusCode, resp.Header)
			}
		}
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/system/backups/"+a.Name, nil)
	req.Header.Set("X-Trust", "local")
	resp, _ := http.DefaultClient.Do(req)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 403 || !strings.Contains(string(b), "password_required") {
		t.Fatalf("local trust: %d %s", resp.StatusCode, b)
	}
	for _, bad := range []string{"nope", "..%2Fsecret.key", "lootarr-20991208T031500Z-manual.tar.gz"} {
		if code, _ := testkit.Do(t, srv, "GET", "/api/v1/system/backups/"+bad, ""); code != 404 {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func TestDeleteEndpoint(t *testing.T) {
	r := newRig(t)
	a, _ := r.svc.Run(context.Background(), Manual, ByUser)
	srv := serveRig(t, r)
	_, _ = r.svc.Mark(a.Name, ByUser)
	if code, body := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/"+a.Name, ""); code != 409 || !strings.Contains(body, "restore_pending") {
		t.Fatalf("%d %s", code, body)
	}
	_ = r.svc.Cancel()
	if code, _ := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/"+a.Name, ""); code != 204 {
		t.Fatal(code)
	}
	if code, body := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/"+a.Name, ""); code != 404 || !strings.Contains(body, "not_found") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestListFailsOnAnUnreadableFolder(t *testing.T) {
	r := newRig(t)
	_ = os.WriteFile(r.svc.Dir(), []byte("in the way"), 0o600)
	if code, body := testkit.Do(t, serveRig(t, r), "GET", "/api/v1/system/backups", ""); code != 500 || !strings.Contains(body, "internal") {
		t.Fatalf("%d %s", code, body)
	}
}
