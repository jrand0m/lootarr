// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestRestoreEndpoints(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	a, _ := r.svc.Run(ctx, Manual, ByUser)
	b, _ := r.svc.Run(ctx, Scheduled, BySchedule)
	pre := "lootarr-pre-v430-20261201T101500.db"
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), pre), []byte("db"), 0o600)
	srv := serveRig(t, r)
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/system/backups/restore", ""); code != 404 || !strings.Contains(body, "no_restore") {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/restore", ""); code != 404 || !strings.Contains(body, "no_restore") {
		t.Fatalf("%d %s", code, body)
	}
	code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups/"+a.Name+"/restore", "")
	if code != 200 || !strings.Contains(body, `"state":"pending"`) || !strings.Contains(body, a.Name) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups/"+b.Name+"/restore", ""); code != 200 || !strings.Contains(body, b.Name) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/system/backups/restore", ""); code != 200 || !strings.Contains(body, b.Name) {
		t.Fatalf("%d %s", code, body)
	}
	if _, body := testkit.Do(t, srv, "GET", "/api/v1/system/backups", ""); !strings.Contains(body, `"pendingRestore":true`) {
		t.Fatal(body)
	}
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups/"+pre+"/restore", ""); code != 422 || !strings.Contains(body, "not_restorable") {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := testkit.Do(t, srv, "POST", "/api/v1/system/backups/nope/restore", ""); code != 404 {
		t.Fatal(code)
	}
	if code, _ := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/restore", ""); code != 204 {
		t.Fatal(code)
	}
	_ = WriteRecord(r.dir, Record{State: Done, Archive: a.Name})
	if code, body := testkit.Do(t, srv, "DELETE", "/api/v1/system/backups/restore", ""); code != 409 || !strings.Contains(body, "restore_not_pending") {
		t.Fatalf("%d %s", code, body)
	}
	_ = WriteRecord(r.dir, Record{State: Applying, Archive: a.Name})
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/system/backups/"+a.Name+"/restore", ""); code != 409 || !strings.Contains(body, "restore_applying") {
		t.Fatalf("%d %s", code, body)
	}
}
