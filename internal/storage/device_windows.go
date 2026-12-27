// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build windows

package storage

// deviceOf: Windows names a disk by its volume, which the path carries.
func deviceOf(string) (uint64, bool) { return 0, false }
