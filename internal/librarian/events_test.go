// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestEventsMarkTheLibraryChanged(t *testing.T) {
	for _, typ := range []domain.EventType{domain.EvItemAdded, domain.EvItemDeleted, domain.EvImportCompleted, domain.EvFileDeleted, domain.EvFileRestored} {
		if !Events(typ) {
			t.Errorf("%s is listened to", typ)
		}
		f := newFixture(t)
		f.svc.changed.Store(false)
		f.svc.OnEvent(t.Context(), domain.Event{Type: typ})
		if !f.svc.changed.Load() {
			t.Errorf("%s marks the library changed", typ)
		}
	}
	if Events(domain.EvLibraryScanned) || Events(domain.EvUnmappedAdopted) {
		t.Error("the librarian's own events are not listened to")
	}
}

func TestARestoreForNoItemIsListedAtOnce(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside (2026)/Dockside.2026.mkv")
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvFileRestored, Data: domain.FileEventData{Path: p, Reason: "restored"}})
	e := f.entry(p)
	if e.Root != f.movies || e.Size != 4 || e.Confidence() != domain.ConfidenceHigh || !e.FirstSeen.Equal(f.now) {
		t.Errorf("entry %+v", e)
	}
	linked := f.file(f.movies, "Linked.mkv")
	outside := f.file(t.TempDir(), "x.mkv")
	sub := f.file(f.movies, "Dockside (2026)/Dockside.srt")
	book := f.file(f.books, "Book.epub")
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvFileRestored, Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 1}}},
		Data: domain.FileEventData{Path: linked}})
	for _, p := range []string{outside, sub, book, f.movies + "/gone.mkv"} {
		f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvFileRestored, Data: domain.FileEventData{Path: p}})
	}
	if got := entryPaths(f.entries()); len(got) != 1 {
		t.Errorf("only the file back for no item is listed: %v", got)
	}
}

func TestAnImportDropsTheEntriesItTracks(t *testing.T) {
	f := newFixture(t)
	a, b := f.file(f.movies, "Dockside.2026.mkv"), f.file(f.movies, "Other.mkv")
	f.scan()
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: domain.ImportOutcome{
		Items: []domain.ImportItem{{NewPaths: []string{a}, Placement: domain.PlacementInPlace}}}}})
	f.svc.OnEvent(t.Context(), domain.Event{Type: domain.EvImportCompleted, Data: "not an outcome"})
	if got := entryPaths(f.entries()); len(got) != 1 || got[0] != b {
		t.Errorf("entries %v", got)
	}
}
