// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"errors"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

func entryPaths(list []domain.UnmappedEntry) []string {
	out := []string{}
	for _, e := range list {
		out = append(out, e.Path)
	}
	slices.Sort(out)
	return out
}

func TestScanListsTheFilesNoItemHolds(t *testing.T) {
	f := newFixture(t)
	dock := f.file(f.movies, "Dockside (2026)/Dockside.2026.1080p.mkv")
	f.tracked = []string{f.file(f.movies, "Held (2020)/Held.mkv")}
	for _, rel := range []string{".lootarr-recycle/1/Old.mkv", ".hidden/x.mkv", "Dockside (2026)/Sample/s.mkv",
		"Dockside (2026)/Extras/making.mkv", "Dockside (2026)/Dockside.srt", "incoming/Grab/Grab.mkv"} {
		f.file(f.movies, rel)
	}
	f.downloads = []string{f.movies + "/incoming/Grab", "", f.file(f.movies, "Single.2026.mkv")}
	ep := f.file(f.tv, "Show/Show - S01E01.mkv")
	f.file(f.books, "Author/Book.epub")
	f.scan()

	list := f.entries()
	if got := entryPaths(list); !slices.Equal(got, []string{dock, ep}) {
		t.Fatalf("listed %v", got)
	}
	e := f.entry(dock)
	if e.Root != f.movies || e.Kind != domain.KindMovie || e.Size != 4 || e.ModifiedAt.IsZero() || !e.FirstSeen.Equal(f.now) ||
		!e.LastSeen.Equal(f.now) || e.Folder != "Dockside (2026)" {
		t.Errorf("entry %+v", e)
	}
	if len(e.Suggestions) != 1 || e.Suggestions[0].Confidence != domain.ConfidenceHigh || e.Suggestions[0].Items[0].Ref.ID != 1 {
		t.Errorf("suggestions %+v", e.Suggestions)
	}
	if f.entry(ep).Confidence() != domain.ConfidenceNone {
		t.Error("a file no item fits has no suggestion")
	}
	evs := f.bus.Of(domain.EvLibraryScanned)
	if len(evs) != 1 || evs[0].Actor != "automation" {
		t.Fatalf("events %+v", evs)
	}
	r := evs[0].Data.(domain.ScanReport)
	if r.Unmapped != 2 || r.Added != 2 || r.Removed != 0 || r.Unavailable != 0 || r.Reason != ScanReason || len(r.Roots) != 2 {
		t.Errorf("report %+v", r)
	}
	if r.Roots[0].Path != f.movies || !r.Roots[0].Available || r.Roots[0].Files != 2 || r.Roots[0].Unmapped != 1 || r.Roots[0].Added != 1 {
		t.Errorf("movies root %+v", r.Roots[0])
	}
	if f.logged("library scanned") != 1 {
		t.Errorf("log %s", f.log)
	}
}

func TestScanKeepsTheEntriesOfAnUnreachableRoot(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "a/Dockside.mkv")
	f.file(f.tv, "Show/Show - S01E01.mkv")
	f.scan()
	if err := os.RemoveAll(f.movies); err != nil {
		t.Fatal(err)
	}
	f.scan()
	if len(f.entries()) != 2 || f.entry(p).Path != p {
		t.Errorf("entries %v", entryPaths(f.entries()))
	}
	r := f.bus.Of(domain.EvLibraryScanned)[1].Data.(domain.ScanReport)
	if r.Unavailable != 1 || r.Roots[0].Available || r.Removed != 0 {
		t.Errorf("report %+v", r)
	}
}

// The scan reads directory entries only, so a file nobody may read is listed.
func TestScanListsUnreadableFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes")
	}
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
	f.scan()
	if f.entry(p).Size != 4 {
		t.Error("an unreadable file is listed with its size")
	}
}

func TestRescanOfAnUnchangedTreeWritesNothing(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	f.now = f.now.Add(time.Hour)
	f.scan()
	if e := f.entry(p); !e.LastSeen.Equal(f.now.Add(-time.Hour)) {
		t.Errorf("an unchanged entry was written: %+v", e)
	}
	f.now = f.now.Add(unmapped.TouchAfter)
	f.scan()
	if e := f.entry(p); !e.LastSeen.Equal(f.now) || len(e.Suggestions) != 1 {
		t.Errorf("an entry last seen long ago is touched and keeps its suggestions: %+v", e)
	}
}

func TestRescanFollowsChangedAndDeletedFiles(t *testing.T) {
	f := newFixture(t)
	a, b := f.file(f.movies, "Dockside.2026.mkv"), f.file(f.movies, "Other.mkv")
	f.scan()
	if err := os.WriteFile(a, []byte("longer data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour)
	f.scan()
	if got := entryPaths(f.entries()); !slices.Equal(got, []string{a}) {
		t.Fatalf("entries %v", got)
	}
	if e := f.entry(a); e.Size != 11 || !e.LastSeen.Equal(f.now) || !e.FirstSeen.Equal(f.now.Add(-time.Hour)) || len(e.Suggestions) != 1 {
		t.Errorf("changed entry %+v", e)
	}
	r := f.bus.Of(domain.EvLibraryScanned)[1].Data.(domain.ScanReport)
	if r.Removed != 1 || r.Added != 0 || r.Unmapped != 1 {
		t.Errorf("report %+v", r)
	}
	f.tracked = []string{a}
	f.scan()
	if len(f.entries()) != 0 {
		t.Error("a file that got an item leaves the list")
	}
}

func TestScanRecomputesSuggestionsOnlyAfterTheLibraryChanged(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Harbour.2020.mkv")
	ign := f.file(f.movies, "Harbour.2020.Extended.mkv")
	f.scan()
	if _, err := f.svc.SetIgnored(t.Context(), []int64{f.entry(ign).ID}, true, "user"); err != nil {
		t.Fatal(err)
	}
	f.catalog.Movies = append(f.catalog.Movies, domain.Movie{ID: 2, Title: "Harbour", Year: 2020})
	f.svc.changed.Store(false) // SetIgnored is no library change; start from a settled state
	f.scan()
	if f.entry(p).Confidence() != domain.ConfidenceNone {
		t.Fatal("suggestions stay until the library changes")
	}
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvItemAdded})
	f.scan()
	if f.entry(p).Confidence() != domain.ConfidenceHigh {
		t.Errorf("suggestions follow the library: %+v", f.entry(p))
	}
	if e := f.entry(ign); len(e.Suggestions) != 0 || !e.Ignored {
		t.Errorf("an ignored entry costs no suggestion work: %+v", e)
	}
}

func TestTwoScansNeverRunAtOnce(t *testing.T) {
	f := newFixture(t)
	var active, most atomic.Int32
	tracked := f.svc.d.Tracked
	f.svc.d.Tracked = func(ctx context.Context, fn func(string)) error {
		n := active.Add(1)
		defer active.Add(-1)
		if n > most.Load() {
			most.Store(n)
		}
		time.Sleep(20 * time.Millisecond)
		return tracked(ctx, fn)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _ = f.svc.Scan(t.Context()) })
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("%d scans ran at once", most.Load())
	}
}

func TestAFailedScanRefreshesNextTime(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Harbour.2020.mkv")
	f.svc.changed.Store(true)
	boom := errors.New("catalog down")
	catalog := f.svc.d.Catalog
	f.svc.d.Catalog = func(context.Context) (unmapped.Catalog, error) { return unmapped.Catalog{}, boom }
	if err := f.svc.Scan(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	if !f.svc.changed.Load() || len(f.bus.Of(domain.EvLibraryScanned)) != 0 {
		t.Error("a failed scan keeps the refresh due and reports nothing")
	}
	f.svc.d.Catalog = catalog
	f.catalog.Movies = append(f.catalog.Movies, domain.Movie{ID: 2, Title: "Harbour", Year: 2020})
	f.scan()
	if f.entry(p).Confidence() != domain.ConfidenceHigh {
		t.Error("the next scan lists the file")
	}
	f.svc.d.Tracked = func(context.Context, func(string)) error { return boom }
	if err := f.svc.Scan(t.Context()); !errors.Is(err, boom) {
		t.Errorf("tracked err %v", err)
	}
	f.svc.d.Tracked = func(context.Context, func(string)) error { return nil }
	f.svc.d.Downloads = func(context.Context) ([]string, error) { return nil, boom }
	if err := f.svc.Scan(t.Context()); !errors.Is(err, boom) {
		t.Errorf("downloads err %v", err)
	}
}

func TestAFolderLostWhileItIsScannedLosesNoEntries(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside (2026)/Dockside.2026.1080p.mkv")
	f.scan()
	real, probes := f.svc.d.Probe, 0
	f.svc.d.Probe = func(root string) error {
		if root != f.movies {
			return real(root)
		}
		if probes++; probes == 2 {
			return errors.New("lost")
		}
		if err := os.RemoveAll(f.movies); err != nil {
			t.Fatal(err)
		}
		return nil
	}
	f.scan()
	if got := entryPaths(f.entries()); !slices.Equal(got, []string{p}) || probes != 2 {
		t.Fatalf("entries %v after %d probes", got, probes)
	}
	evs := f.bus.Of(domain.EvLibraryScanned)
	if rep := evs[len(evs)-1].Data.(domain.ScanReport); rep.Unavailable != 2 || rep.Removed != 0 {
		t.Fatalf("%+v", rep)
	}
}
