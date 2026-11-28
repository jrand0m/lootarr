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
