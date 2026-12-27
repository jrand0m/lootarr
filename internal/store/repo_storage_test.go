// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store_test

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/storage"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestStorageRecordsRoundTrip(t *testing.T) {
	ctx, r := context.Background(), testkit.Store(t).Storage()
	at := func(min int) time.Time { return time.Date(2026, 1, 2, 3, min, 0, 0, time.UTC) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	full := storage.Folder{Path: "/a", Clients: []domain.ObjectKey{"qb", "sab"}, Phase: storage.Returning, Reason: "is missing", Mount: "/",
		Since: at(1), GoodSince: at(2), ReturnedAt: at(3), Flaps: 4}
	must(r.SaveFolder(ctx, storage.Folder{Path: "/b"}))
	must(r.SaveFolder(ctx, storage.Folder{Path: "/a"}))
	must(r.SaveFolder(ctx, full))
	got, err := r.Folders(ctx)
	must(err)
	if want := []storage.Folder{full, {Path: "/b"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	must(r.DeleteFolder(ctx, "/a"))
	if got, _ := r.Folders(ctx); len(got) != 1 || got[0].Path != "/b" {
		t.Fatalf("%+v", got)
	}

	p := storage.Paused{Client: "qb", ID: "aa", Name: "Film", At: at(5), Tries: 2}
	must(r.SavePaused(ctx, p))
	must(r.SavePaused(ctx, storage.Paused{Client: "sab", ID: "aa", At: at(5)}))
	must(r.DeletePaused(ctx, "sab", "aa"))
	list, err := r.Paused(ctx)
	must(err)
	if !reflect.DeepEqual(list, []storage.Paused{p}) {
		t.Fatalf("%+v", list)
	}

	for _, want := range []time.Time{{}, at(1), at(2), {}} {
		must(r.SetOutage(ctx, want))
		if got, err := r.Outage(ctx); err != nil || !got.Equal(want) {
			t.Fatal(got, want, err)
		}
	}
}

func TestSampleFilesLieBelowTheFolder(t *testing.T) {
	ctx, st := context.Background(), testkit.Store(t)
	for _, p := range []string{"/movies/a.mkv", "/movies/b/c.mkv", "/movies-4k/d.mkv", "/tv/e.mkv"} {
		if _, err := st.Library().SaveFile(ctx, domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 1}, Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string][]string{"/movies": {"/movies/a.mkv", "/movies/b/c.mkv"}, "/movies/": {"/movies/a.mkv", "/movies/b/c.mkv"}, "/books": nil} {
		got, err := st.Library().SampleFiles(ctx, dir, 5)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v", dir, got, err)
		}
	}
	if got, _ := st.Library().SampleFiles(ctx, "/movies", 1); len(got) != 1 {
		t.Errorf("limit: %v", got)
	}
}
