// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/store"
)

// stdin is where reset-password reads the new password; tests replace it.
var stdin io.Reader = os.Stdin

// resetPassword sets a new admin password, read from the first line of
// stdin so it never shows in the process list or shell history, and signs
// every session out. A running server picks it up without a restart.
func (c cli) resetPassword(ctx context.Context) int {
	cfg, ok := c.load()
	if !ok {
		return 1
	}
	pw, err := readPasswordLine(stdin)
	if err != nil {
		fmt.Fprintln(c.stderr, err)
		return 2
	}
	if len(pw) < api.MinPasswordLen {
		fmt.Fprintf(c.stderr, "password must have at least %d characters\n", api.MinPasswordLen)
		return 2
	}
	hash, err := api.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(c.stderr, err)
		return 1
	}
	return c.reportReset(store.ResetAdminPassword(ctx, cfg.Data.Dir, strings.TrimSpace(c.flags["username"]), hash))
}

func (c cli) reportReset(err error) int {
	switch {
	case errors.Is(err, store.ErrNoAdmin):
		fmt.Fprintln(c.stderr, "no admin user yet: open the web UI to set the first password")
		return 1
	case err != nil:
		fmt.Fprintln(c.stderr, "reset failed:", err)
		return 1
	}
	fmt.Fprintln(c.stdout, "admin password reset; every session is signed out")
	return 0
}

// readPasswordLine returns the first line of r without its line ending.
func readPasswordLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New(`no password on stdin: pipe it in, e.g. printf '%s\n' "$NEW_PASSWORD" | lootarr admin reset-password`)
	}
	return line, nil
}

// resetLimits forgets what the outbound client learned about services' rate
// limits: every record, or the named ones. A running server keeps what it
// has in memory, so the change applies after a restart.
func (c cli) resetLimits(ctx context.Context, keys []string) int {
	cfg, ok := c.load()
	if !ok {
		return 1
	}
	removed, unknown, err := store.ResetRateLimits(ctx, cfg.Data.Dir, keys)
	if err != nil {
		fmt.Fprintln(c.stderr, "reset failed:", err)
		return 1
	}
	for _, k := range unknown {
		fmt.Fprintf(c.stderr, "no learned rate limit for %s\n", k)
	}
	fmt.Fprintf(c.stdout, "forgot %d learned rate limits: %s; restart lootarr to apply\n", len(removed), strings.Join(removed, ", "))
	return 0
}
