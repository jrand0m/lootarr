// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"os"
	"path/filepath"
	"testing"
)

// The data dir holds lootarr.db and lootarr.lock while the store is open.
func TestDataDirFileNames(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	for _, f := range []string{"lootarr.db", "lootarr.lock", KeyFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if DBFile != "lootarr.db" || LockFile != "lootarr.lock" {
		t.Fatalf("names %q %q", DBFile, LockFile)
	}
}
