// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build !windows

package api

import "syscall"

// rusageRSS is peak RSS; darwin reports bytes, other systems kilobytes.
func rusageRSS(goos string) int64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru) // cannot fail for RUSAGE_SELF
	if goos == "darwin" {
		return ru.Maxrss
	}
	return ru.Maxrss * 1024
}
