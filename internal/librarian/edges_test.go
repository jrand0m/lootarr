// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

func TestEventHandlersWarnOnlyOnFailure(t *testing.T) {
	f := newFixture(t)
	a := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: domain.ImportOutcome{
		Items: []domain.ImportItem{{NewPaths: []string{a}}}}}})
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvFileRestored, Data: domain.FileEventData{Path: a}})
	if strings.Contains(f.log.String(), "level=WARN") {
		t.Fatalf("log %s", f.log)
	}
}

func TestAloneOnDisk(t *testing.T) {
	dir := t.TempDir()
	f := &fixture{t: t}
	one := f.file(dir, "a/Album.flac")
	f.file(dir, "a/cover.jpg")
	two := f.file(dir, "b/1.flac")
	f.file(dir, "b/2.flac")
	if !aloneOnDisk(domain.KindMusic, one) || aloneOnDisk(domain.KindMusic, two) {
		t.Fatal("alone")
	}
}

func TestSummaryOfAFirstScanStillRunning(t *testing.T) {
	f := newFixture(t)
	start := f.now
	f.job = &domain.JobState{Running: true, LastStart: &start}
	sum, err := f.svc.Summary(t.Context())
	if err != nil || !sum.Scanning || sum.LastScan != nil {
		t.Fatalf("%+v %v", sum, err)
	}
}

func TestAdoptRouteTakesItemOne(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Other.mkv")
	f.scan()
	srv := testkit.Serve(t, func(m testkit.Mux) { f.svc.Mount(m) })
	body := fmt.Sprintf(`{"entries":[{"id":%d,"items":[{"kind":"movie","id":1}]}]}`, f.entry(p).ID)
	if code, out := testkit.Do(t, srv, "POST", "/api/v1/library/unmapped/adopt", body); code != http.StatusOK {
		t.Fatalf("%d %s", code, out)
	}
}

func TestARestartRefreshesSuggestionsOnItsFirstScan(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.catalog = unmapped.Catalog{}
	f.scan()
	if len(f.entry(p).Suggestions) != 0 {
		t.Fatal("nothing to suggest yet")
	}
	f.catalog = unmapped.Catalog{Movies: []domain.Movie{{ID: 1, Title: "Dockside", Year: 2026}}}
	f.svc = New(f.svc.d)
	f.now = f.now.Add(time.Minute)
	f.scan()
	if len(f.entry(p).Suggestions) != 1 {
		t.Fatalf("after a restart: %+v", f.entry(p))
	}
}

func TestRescansReadTheLibraryOnlyForNewFiles(t *testing.T) {
	f := newFixture(t)
	reads := 0
	catalog := f.svc.d.Catalog
	f.svc.d.Catalog = func(ctx context.Context) (unmapped.Catalog, error) { reads++; return catalog(ctx) }
	f.file(f.movies, "Other.mkv")
	f.scan()
	reads = 0
	f.now = f.now.Add(time.Minute)
	f.scan()
	if reads != 0 {
		t.Fatalf("an unchanged rescan read the library %d times", reads)
	}
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	if reads != 1 || len(f.entry(p).Suggestions) != 1 {
		t.Fatalf("one new file: %d reads, %+v", reads, f.entry(p))
	}
}

func TestAnAlbumFileAloneInItsFolderStandsForTheAlbum(t *testing.T) {
	f := newFixture(t)
	music := filepath.Join(t.TempDir(), "music")
	f.svc.d.Roots = func() []Root { return []Root{{music, domain.KindMusic}} }
	a := unmapped.AlbumItem{Artist: domain.Artist{ID: 1, Name: "Band"}, Album: domain.Album{ID: 1, Title: "Record"},
		Tracks: []domain.Track{{ID: 11, Medium: 1, Number: 1, Title: "One"}, {ID: 12, Medium: 1, Number: 2, Title: "Two"}}}
	f.catalog = unmapped.Catalog{Albums: []unmapped.AlbumItem{a}}
	alone := f.file(music, "Band/Record/Band - Record.flac")
	f.file(music, "Band/Record/cover.jpg")
	other := f.file(music, "Band/Other/Record.flac")
	f.file(music, "Band/Other/extra.flac")
	f.scan()
	got := map[string]int{}
	for _, e := range f.svc.mustByRoot(t, music) {
		if len(e.Suggestions) > 0 {
			got[e.Path] = len(e.Suggestions[0].Items)
		}
	}
	if got[alone] != 2 || got[other] != 0 {
		t.Fatalf("%v", got)
	}
}

func (s *Service) mustByRoot(t *testing.T, root string) []domain.UnmappedEntry {
	t.Helper()
	list, err := s.d.Entries.ByRoot(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestARootFolderWithAHiddenName(t *testing.T) {
	f := newFixture(t)
	f.movies = filepath.Join(t.TempDir(), ".media")
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	if e := f.entry(p); e.Path != p {
		t.Fatalf("%+v", e)
	}
}
