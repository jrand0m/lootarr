// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build !unix

package preflight

// SetUmask does nothing where the platform has no file creation mask.
func SetUmask(int) int { return 0 }
