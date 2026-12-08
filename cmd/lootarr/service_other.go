// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build !windows

package main

import (
	"context"
	"fmt"
)

// service is Windows-only; systemd and launchd units run lootarr elsewhere.
func (c cli) service(_ context.Context, action string) int {
	if action == "" {
		return serviceUsage(c.stderr)
	}
	fmt.Fprintln(c.stderr, "service mode is only available on Windows; use the systemd or launchd samples in deploy/")
	return 2
}
