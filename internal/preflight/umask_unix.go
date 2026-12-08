// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build unix

package preflight

import "syscall"

// SetUmask sets the process file creation mask and returns the previous one.
func SetUmask(mask int) int { return syscall.Umask(mask) }
