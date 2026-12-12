// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

//go:build !unix

package keeper

import "io/fs"

// inode is not read where the file system has no inode numbers.
func inode(fs.FileInfo) uint64 { return 0 }
