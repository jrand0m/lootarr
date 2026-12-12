// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestABackupOfALargeDatabaseStaysSmallInMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a 50 MiB database")
	}
	r := newRig(t)
	ctx := context.Background()
	blob := make([]byte, 64<<10)
	for i := range 800 { // 50 MiB of incompressible values
		_, _ = rand.Read(blob)
		v := string(blob)
		if err := r.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO settings (key, value, updated_at) VALUES (?, ?, 0)", "blob"+strconv.Itoa(i), v)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var peak atomic.Uint64
	done := make(chan struct{})
	go func() {
		var m runtime.MemStats
		for {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
				runtime.ReadMemStats(&m)
				if m.HeapInuse > peak.Load() {
					peak.Store(m.HeapInuse)
				}
			}
		}
	}()
	a, err := r.svc.Run(ctx, Manual, ByUser)
	close(done)
	if err != nil || a.SizeBytes < 50<<20 {
		t.Fatalf("%+v %v", a, err)
	}
	if grew := int64(peak.Load()) - int64(base.HeapInuse); grew > 3<<20 {
		t.Fatalf("heap grew %d KiB during the backup", grew>>10)
	}
}
