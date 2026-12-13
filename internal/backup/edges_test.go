// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"archive/tar"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestAFailedWriteReportsNoSize(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	if sum, n, err := hashFile(missing); err == nil || sum != "" || n != 0 {
		t.Fatalf("hash of a missing file: %q %d %v", sum, n, err)
	}
	if n, err := writeArchive(filepath.Join(dir, "a.tar.gz"), missing, testKey, manifest(), nil); err == nil || n != 0 {
		t.Fatalf("missing database: %d %v", n, err)
	}
	dst := filepath.Join(dir, "b.tar.gz")
	_ = os.MkdirAll(filepath.Join(dst, "x"), 0o700)
	if n, err := writeArchive(dst, realDB(t), testKey, manifest(), nil); err == nil || n != 0 {
		t.Fatalf("rename over a folder: %d %v", n, err)
	}
	if err := writeMembers(filepath.Join(dir, "c.tar.gz"), missing, testKey, manifest(), nil); err == nil {
		t.Fatal("a missing database member was written")
	}
}

func TestExtractWantsRegularMembersAndNamesAnExtraOne(t *testing.T) {
	db := []byte("database bytes")
	good := manifestFor(t, db)
	contiguous := craft(t, member{ManifestMember, good, tar.TypeCont}, member{DBMember, db, 0}, member{KeyMember, testKey, 0})
	if _, err := Extract(contiguous, t.TempDir()); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "unexpected member") {
		t.Fatalf("a non-regular manifest: %v", err)
	}
	extra := craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}, member{KeyMember, testKey, 0}, member{"notes.txt", nil, 0})
	if _, err := Extract(extra, t.TempDir()); err == nil || !strings.Contains(err.Error(), `"notes.txt"`) {
		t.Fatalf("an extra member: %v", err)
	}
}

func TestADamagedDatabaseHasNoSchemaVersion(t *testing.T) {
	if v, err := CheckDatabase(context.Background(), writeTemp(t, []byte("garbage"))); err == nil || v != 0 {
		t.Fatalf("%d %v", v, err)
	}
}

func TestAnUnreadableRecordIsNotARecord(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, RecordFile), []byte("{"), 0o600)
	if _, ok, err := ReadRecord(dir); err == nil || ok {
		t.Fatalf("%v %v", ok, err)
	}
}

func TestShareScalesAndGuardsAnEmptyTotal(t *testing.T) {
	for _, c := range []struct {
		n, total int64
		want     int
	}{{10, 20, 24}, {20, 20, 49}, {1, 1, 49}, {0, 20, 0}, {5, 0, 0}, {5, -1, 0}} {
		if got := share(c.n, c.total, 49); got != c.want {
			t.Errorf("share(%d, %d) = %d, want %d", c.n, c.total, got, c.want)
		}
	}
}

// reports collects what a writer reports.
type reports struct {
	mu  sync.Mutex
	pct []int
}

func (r *reports) add(pct int, _ string) { r.mu.Lock(); r.pct = append(r.pct, pct); r.mu.Unlock() }
func (r *reports) got() []int            { r.mu.Lock(); defer r.mu.Unlock(); return append([]int(nil), r.pct...) }

func watchFor(t *testing.T, total int64, progress bool) []int {
	t.Helper()
	partial := filepath.Join(t.TempDir(), "copy.partial")
	_ = os.WriteFile(partial, []byte("x"), 0o600)
	rs := &reports{}
	w := writer{}
	if progress {
		w.progress = rs.add
	}
	stop := w.watch(partial, total)
	for end := time.Now().Add(5 * time.Second); progress && total > 0 && len(rs.got()) == 0 && time.Now().Before(end); {
		time.Sleep(watchEvery / 4)
	}
	time.Sleep(2 * watchEvery) // room for a report that should not come
	stop()
	return rs.got()
}

func TestWatchReportsTheCopysGrowth(t *testing.T) {
	if got := watchFor(t, 1, true); len(got) == 0 || got[0] != 49 {
		t.Fatalf("a one-byte database: %v", got)
	}
	if got := watchFor(t, 4, true); len(got) == 0 || got[0] != 12 {
		t.Fatalf("a quarter copied: %v", got)
	}
	if got := watchFor(t, 0, true); len(got) != 0 {
		t.Fatalf("an empty database reported %v", got)
	}
	if got := watchFor(t, 1, false); len(got) != 0 {
		t.Fatalf("reported without a listener: %v", got)
	}
}

func writingProgress(r *rig) []int {
	var out []int
	for _, ev := range r.bus.Of(domain.EvCommandUpdated) {
		if c := ev.Data.(domain.CommandState); c.State == domain.CommandRunning && c.Message == "Writing the archive" {
			out = append(out, c.Progress)
		}
	}
	return out
}

func TestWritingTheArchiveIsTheSecondHalfOfTheProgress(t *testing.T) {
	r := newRig(t)
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal(err)
	}
	got := writingProgress(r)
	if len(got) < 2 || got[len(got)-1] != 99 {
		t.Fatalf("%v", got)
	}
	for _, p := range got {
		if p < 50 || p > 99 {
			t.Fatalf("%v", got)
		}
	}
}

func TestProgressIsReportedOncePerInterval(t *testing.T) {
	every := newRig(t) // reports every time
	if _, err := every.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal(err)
	}
	r := newRig(t, func(o *Options) { o.Every = time.Second }) // the clock moves a second per reading
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal(err)
	}
	if got, want := writingProgress(r), writingProgress(every); len(got) != len(want) {
		t.Fatalf("a report exactly one interval after the last was dropped: %v, want %v", got, want)
	}
}

func TestWithoutAFreeSpaceProbeTheBackupRuns(t *testing.T) {
	r := newRig(t, func(o *Options) { o.FreeSpace = nil })
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal(err)
	}
}

// fixedClock reads the same time until moved.
type fixedClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fixedClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fixedClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

func TestAFinishedCommandIsShownForCommandKept(t *testing.T) {
	c := &fixedClock{t: at}
	r := newRig(t, func(o *Options) { o.Now = c.Now })
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal(err)
	}
	c.set(at.Add(CommandKept))
	if r.svc.Command() == nil {
		t.Fatal("hidden at exactly CommandKept")
	}
	c.set(at.Add(CommandKept + time.Nanosecond))
	if r.svc.Command() != nil {
		t.Fatal("shown after CommandKept")
	}
}

func TestTheManifestIsReadOncePerSizeAndTime(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	a, err := r.svc.Run(ctx, Manual, ByUser)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.svc.Dir(), a.Name)
	st, _ := os.Stat(path)
	if list, _ := r.svc.List(ctx); list[0].LootarrVersion != "0.17.0" {
		t.Fatalf("%+v", list)
	}
	rewrite := func(size int64) {
		_ = os.WriteFile(path, make([]byte, size), 0o600)
		_ = os.Chtimes(path, st.ModTime(), st.ModTime())
	}
	rewrite(st.Size()) // same name, size and time: the cached manifest stands
	if list, _ := r.svc.List(ctx); list[0].LootarrVersion != "0.17.0" {
		t.Fatalf("read again: %+v", list)
	}
	rewrite(st.Size() + 1) // another size: read again, and it no longer parses
	if list, _ := r.svc.List(ctx); list[0].LootarrVersion != "" {
		t.Fatalf("a changed size kept the cache: %+v", list)
	}
}

func TestMarkingOverAFinishedRestoreReplacesNoMark(t *testing.T) {
	r := newRig(t)
	a, _ := r.svc.Run(context.Background(), Manual, ByUser)
	_ = WriteRecord(r.dir, Record{State: Done, Archive: a.Name})
	if _, err := r.svc.Mark(a.Name, ByUser); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.logs.String(), "restore mark replaced") {
		t.Fatal("a finished restore was logged as a replaced mark")
	}
}

func TestAnyPositiveIntervalTurnsTheScheduleOn(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Interval = time.Nanosecond })
	if !r.svc.Schedule().Enabled {
		t.Fatal("off")
	}
}
