// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResetAdminPasswordBesideALiveStore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := open(t, dir) // the "server" keeps the store and its lock open
	a := s.Auth()
	if err := a.SetAdmin(ctx, "owner", "old-hash"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateSession(ctx, "tok", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := ResetAdminPassword(ctx, dir, "", "new-hash"); err != nil {
		t.Fatal(err)
	}
	u, ok, err := a.Admin(ctx)
	if err != nil || !ok || u.Username != "owner" || u.PasswordHash != "new-hash" {
		t.Fatalf("admin after reset: %+v %v %v", u, ok, err)
	}
	if valid, _ := a.SessionValid(ctx, "tok", time.Now()); valid {
		t.Fatal("session survived the reset")
	}

	if err := ResetAdminPassword(ctx, dir, "renamed", "newer-hash"); err != nil {
		t.Fatal(err)
	}
	if u, _, _ := a.Admin(ctx); u.Username != "renamed" || u.PasswordHash != "newer-hash" {
		t.Fatalf("rename: %+v", u)
	}
}

func TestResetAdminPasswordRefusals(t *testing.T) {
	ctx := context.Background()
	if err := ResetAdminPassword(ctx, filepath.Join(t.TempDir(), "missing"), "", "h"); err == nil {
		t.Fatal("reset without a database succeeded")
	}
	dir := t.TempDir()
	open(t, dir)
	if err := ResetAdminPassword(ctx, dir, "", "h"); !errors.Is(err, ErrNoAdmin) {
		t.Fatalf("reset before first run: %v", err)
	}
}

func TestResetRateLimitsBesideALiveStore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, k := range []string{"b", "a", "c"} {
		if err := st.RateLimits().SaveRateLimit(ctx, k, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	removed, unknown, err := ResetRateLimits(ctx, dir, []string{"c", "zz"})
	if err != nil || len(removed) != 1 || removed[0] != "c" || len(unknown) != 1 || unknown[0] != "zz" {
		t.Fatalf("named: %v %v %v", removed, unknown, err)
	}
	removed, unknown, err = ResetRateLimits(ctx, dir, nil)
	if err != nil || len(unknown) != 0 || strings.Join(removed, ",") != "a,b" {
		t.Fatalf("all, sorted: %v %v %v", removed, unknown, err)
	}
	if left, _ := st.RateLimits().LoadRateLimits(ctx); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
	if removed, _, err := ResetRateLimits(ctx, dir, nil); err != nil || len(removed) != 0 {
		t.Fatalf("nothing left: %v %v", removed, err)
	}
	if _, _, err := ResetRateLimits(ctx, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "no lootarr database") {
		t.Fatalf("missing database: %v", err)
	}
}
