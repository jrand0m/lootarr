// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/handle"
)

// draws hands out the given handles in turn, from the start again at the end.
func draws(hs ...string) func() (string, error) {
	i := 0
	return func() (string, error) {
		h := hs[i%len(hs)]
		i++
		return h, nil
	}
}

func grabbed(t *testing.T, r Queue, item int64, hash string) StoredDownload {
	t.Helper()
	g, d := newGrab(item, hash)
	_, sd, err := r.CreateGrab(ctx, g, d)
	must(t, err)
	return sd
}

func handleOf(t *testing.T, r Queue, id int64) string {
	t.Helper()
	d, ok, err := r.Download(ctx, id)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return d.Handle
}

func TestAnInsertedDownloadGetsAHandle(t *testing.T) {
	r := open(t, t.TempDir()).Queue()
	a := grabbed(t, r, 1, "aaa")
	if _, ok := handle.Parse(a.Handle); !ok || handleOf(t, r, a.ID) != a.Handle {
		t.Fatalf("%q", a.Handle)
	}
	if b := grabbed(t, r, 2, "bbb"); b.Handle == a.Handle {
		t.Fatal("handles are unique")
	}
}

func TestAHandleInUseIsDrawnAgainABoundedNumberOfTimes(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Queue()
	s.drawHandle = draws("aaaa", "aaaa", "bbbb")
	if a := grabbed(t, r, 1, "aaa"); a.Handle != "aaaa" {
		t.Fatal(a.Handle)
	}
	if b := grabbed(t, r, 2, "bbb"); b.Handle != "bbbb" {
		t.Fatalf("the second draw hit aaaa: %q", b.Handle)
	}
	s.drawHandle = draws("aaaa", "aaaa", "aaaa", "aaaa", "aaaa", "aaaa", "aaaa", "aaaa", "cccc")
	g, d := newGrab(3, "ccc")
	if _, _, err := r.CreateGrab(ctx, g, d); !errors.Is(err, ErrNoHandle) {
		t.Fatalf("eight taken draws: %v", err)
	}
	if all, _ := r.Downloads(ctx, domain.StateQueued); len(all) != 2 {
		t.Fatalf("no row is written: %d", len(all))
	}
	broken := errors.New("no randomness")
	s.drawHandle = func() (string, error) { return "", broken }
	if _, _, err := r.CreateGrab(ctx, g, d); !errors.Is(err, broken) {
		t.Fatal(err)
	}
}

func TestAHandleIsFreeOnceItsRowIsRemoved(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Queue()
	s.drawHandle = draws("aaaa")
	a := grabbed(t, r, 1, "aaa")
	a.State = domain.StateRemoved
	must(t, r.Save(ctx, a))
	if b := grabbed(t, r, 2, "bbb"); b.Handle != "aaaa" {
		t.Fatal(b.Handle)
	}
	if handleOf(t, r, a.ID) != "aaaa" {
		t.Fatal("a removed row keeps its handle for its history")
	}
}

func TestTheHandleSurvivesStateChangesAndAReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(ctx, dir)
	must(t, err)
	r := s.Queue()
	a := grabbed(t, r, 1, "aaa")
	a.State, a.Progress = domain.StateDownloading, 0.5
	must(t, r.Save(ctx, a))
	must(t, s.Close())
	if got := handleOf(t, open(t, dir).Queue(), a.ID); got != a.Handle || got == "" {
		t.Fatalf("%q vs %q", got, a.Handle)
	}
}

// oldDatabase is a database at the schema before handles, with two
// downloads: one in the clients and one removed.
func oldDatabase(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	must(t, err)
	defer func() { _ = db.Close() }()
	all, err := loadMigrations(migrationFS)
	must(t, err)
	var before []migration
	for _, m := range all {
		if m.version < 430 {
			before = append(before, m)
		}
	}
	must(t, applyMigrations(context.Background(), db, before, "", filepath.Join(dir, "b"), Progress{}))
	for i, state := range []string{"downloading", "removed"} {
		_, err := db.Exec(`INSERT INTO grabs (id, kind, item_refs, release, decision, origin, downloader, download_id, title, sent_at)
			VALUES (?, 'movie', '[]', '{}', '{}', 'automatic', 'qb', ?, 'Old', 1)`, i+1, state)
		must(t, err)
		_, err = db.Exec(`INSERT INTO downloads (id, grab_id, downloader, download_id, protocol, kind, title, state, added_at)
			VALUES (?, ?, 'qb', ?, 'torrent', 'movie', 'Old', ?, 1)`, i+1, i+1, state, state)
		must(t, err)
	}
	return dir
}

func TestAnOldDatabaseGetsHandlesForItsDownloadsOnce(t *testing.T) {
	s := open(t, oldDatabase(t))
	r := s.Queue()
	if handleOf(t, r, 1) != "" || handleOf(t, r, 2) != "" {
		t.Fatal("rows from before have no handle")
	}
	s.drawHandle = draws("aaaa", "k7m2")
	if a := grabbed(t, r, 3, "new"); a.Handle != "aaaa" {
		t.Fatal(a.Handle)
	}
	n, err := r.AssignHandles(ctx)
	if err != nil || n != 1 || handleOf(t, r, 1) != "k7m2" || handleOf(t, r, 2) != "" {
		t.Fatalf("%d %v: %q %q", n, err, handleOf(t, r, 1), handleOf(t, r, 2))
	}
	if n, err := r.AssignHandles(ctx); err != nil || n != 0 || handleOf(t, r, 1) != "k7m2" {
		t.Fatalf("a second run changes nothing: %d %v", n, err)
	}
}

func TestAssigningHandlesStopsOnATakenHandleOrADrawError(t *testing.T) {
	s := open(t, oldDatabase(t))
	r := s.Queue()
	s.drawHandle = draws("aaaa")
	grabbed(t, r, 3, "new")
	if n, err := r.AssignHandles(ctx); !errors.Is(err, ErrNoHandle) || n != 0 || handleOf(t, r, 1) != "" {
		t.Fatalf("every draw taken: %v", err)
	}
	broken := errors.New("no randomness")
	s.drawHandle = func() (string, error) { return "", broken }
	if n, err := r.AssignHandles(ctx); !errors.Is(err, broken) || n != 0 {
		t.Fatal(err)
	}
}
