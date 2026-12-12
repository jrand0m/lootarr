// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestLibraryFilesBySizeFindsOnlyThatSize(t *testing.T) {
	lib := open(t, t.TempDir()).Library()
	save := func(path string, size int64) domain.LibraryFile {
		f, err := lib.SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 1}, Path: path, Size: size})
		must(t, err)
		return f
	}
	a, b := save("/m/a.mkv", 700), save("/m/b.mkv", 700)
	save("/m/c.mkv", 701)
	save("/m/d.mkv", 699)
	got, err := lib.FilesBySize(ctx, 700)
	if err != nil || len(got) != 2 || got[0].ID != a.ID || got[1].ID != b.ID || got[0].Path != "/m/a.mkv" {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := lib.FilesBySize(ctx, 5); err != nil || len(got) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestLibraryImportsOfAFileAndOfADownload(t *testing.T) {
	lib := open(t, t.TempDir()).Library()
	must(t, lib.RecordImport(ctx, 1, "/dl/a.mkv", "/m/a.mkv", 10))
	must(t, lib.RecordImport(ctx, 1, "/dl/a.nfo", "/m/a.nfo", 0))
	must(t, lib.RecordImport(ctx, 2, "/dl2/a.mkv", "/m/a.mkv", 10))
	must(t, lib.RecordImport(ctx, 3, "/dl3/b.mkv", "/m/b.mkv", 11))
	got, err := lib.ImportsOfFile(ctx, 10)
	want := []ImportRecord{{DownloadID: 1, Source: "/dl/a.mkv", Dest: "/m/a.mkv", FileID: 10},
		{DownloadID: 2, Source: "/dl2/a.mkv", Dest: "/m/a.mkv", FileID: 10}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := lib.ImportsOfFile(ctx, 0); err != nil || len(got) != 0 {
		t.Fatalf("records without a library file are never a file's imports: %v %+v", err, got)
	}
	got, err = lib.ImportsOfDest(ctx, "/m/a.mkv")
	want = []ImportRecord{{DownloadID: 1, Source: "/dl/a.mkv", Dest: "/m/a.mkv", FileID: 10},
		{DownloadID: 2, Source: "/dl2/a.mkv", Dest: "/m/a.mkv", FileID: 10}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("imports into a path: %v %+v", err, got)
	}
	if got, err := lib.ImportsOfDest(ctx, "/m/a.nfo"); err != nil || len(got) != 0 {
		t.Fatalf("an extra without a library file is never a file's import: %v %+v", err, got)
	}
	got, err = lib.ImportsOfDownload(ctx, 1)
	want = []ImportRecord{{DownloadID: 1, Source: "/dl/a.mkv", Dest: "/m/a.mkv", FileID: 10},
		{DownloadID: 1, Source: "/dl/a.nfo", Dest: "/m/a.nfo"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestLibraryLookupsReportAStoreError(t *testing.T) {
	s := open(t, t.TempDir())
	s.Close()
	lib := s.Library()
	if _, err := lib.FilesBySize(ctx, 1); err == nil {
		t.Fatal("closed store")
	}
	if _, err := lib.ImportsOfFile(ctx, 1); err == nil {
		t.Fatal("closed store")
	}
	if _, err := lib.ImportsOfDest(ctx, "/m/a.mkv"); err == nil {
		t.Fatal("closed store")
	}
	if _, err := lib.ImportsOfDownload(ctx, 1); err == nil {
		t.Fatal("closed store")
	}
}
