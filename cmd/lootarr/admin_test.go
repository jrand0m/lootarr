// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/store"
)

func withStdin(t *testing.T, s string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(s)
	t.Cleanup(func() { stdin = old })
}

func TestAdminResetPassword(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Auth().SetAdmin(ctx, "owner", "old"); err != nil {
		t.Fatal(err)
	}

	withStdin(t, "correct horse battery\n")
	code, out, errs := cliRun(t, nil, "admin", "reset-password", "--data.dir="+dir)
	if code != 0 || !strings.Contains(out, "reset") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if strings.Contains(out+errs, "correct horse") {
		t.Fatal("password echoed")
	}
	u, _, _ := st.Auth().Admin(ctx)
	if !api.VerifyPassword(u.PasswordHash, "correct horse battery") || u.Username != "owner" {
		t.Fatalf("stored admin %+v does not verify", u)
	}

	withStdin(t, "another password")
	if code, _, errs := cliRun(t, nil, "admin", "reset-password", "--username=boss", "--data.dir="+dir); code != 0 {
		t.Fatalf("%d %s", code, errs)
	}
	if u, _, _ := st.Auth().Admin(ctx); u.Username != "boss" || !api.VerifyPassword(u.PasswordHash, "another password") {
		t.Fatalf("rename %+v", u)
	}
}

func TestAdminResetPasswordRefusals(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cases := []struct {
		in, want string
		code     int
	}{
		{"", "stdin", 2},
		{"short\n", "at least", 2},
		{"long enough password\n", "web UI", 1}, // no admin yet
	}
	for _, c := range cases {
		withStdin(t, c.in)
		code, _, errs := cliRun(t, nil, "admin", "reset-password", "--data.dir="+dir)
		if code != c.code || !strings.Contains(errs, c.want) {
			t.Errorf("%q: %d %q", c.in, code, errs)
		}
	}
	withStdin(t, "   \n")
	if code, _, _ := cliRun(t, nil, "admin", "reset-password", "--username= ", "--data.dir="+dir); code != 2 {
		t.Errorf("blank password accepted: %d", code)
	}
}

func TestAdminResetLimits(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, k := range []string{"indexer:tpb", "indexer:knaben", "host:example.org"} {
		if err := st.RateLimits().SaveRateLimit(ctx, k, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errs := cliRun(t, nil, "admin", "reset-limits", "--data.dir="+dir, "indexer:tpb", "indexer:nope")
	if code != 0 || !strings.Contains(out, "indexer:tpb") || strings.Contains(out, "indexer:knaben") || !strings.Contains(out, "restart") {
		t.Fatalf("named: %d %q %q", code, out, errs)
	}
	if !strings.Contains(errs, "indexer:nope") {
		t.Fatalf("an unknown key is reported: %q", errs)
	}
	left, _ := st.RateLimits().LoadRateLimits(ctx)
	if _, ok := left["indexer:tpb"]; ok || len(left) != 2 {
		t.Fatalf("only the named record goes: %v", left)
	}
	code, out, _ = cliRun(t, nil, "admin", "reset-limits", "--data.dir="+dir)
	if left, _ := st.RateLimits().LoadRateLimits(ctx); code != 0 || len(left) != 0 || !strings.Contains(out, "2 ") {
		t.Fatalf("no keys forgets all: %d %q %v", code, out, left)
	}
	if code, _, errs := cliRun(t, nil, "admin", "reset-limits", "--data.dir="+t.TempDir()); code == 0 || !strings.Contains(errs, "no lootarr database") {
		t.Fatalf("missing database: %d %q", code, errs)
	}
}

func TestAdminWithoutASubcommandIsUnknown(t *testing.T) {
	for _, args := range [][]string{{"admin"}, {"admin", "nope"}} {
		if code, _, errs := cliRun(t, nil, args...); code != 2 || !strings.Contains(errs, "unknown command") {
			t.Fatalf("%v: %d %q", args, code, errs)
		}
	}
}

func TestAdminResetLimitsRefusesABadConfig(t *testing.T) {
	if code, _, _ := cliRun(t, nil, "admin", "reset-limits", "--data.dir="+t.TempDir(), "--mediaKinds.tv.mode=sometimes"); code != 1 {
		t.Fatalf("a config that does not load stops the reset: %d", code)
	}
}
