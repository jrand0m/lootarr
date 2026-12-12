// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
)

type fv = lifecycle.FileVerdict

const (
	shared   = lifecycle.ClassShared
	copied   = lifecycle.ClassCopy
	none     = lifecycle.ClassNone
	missing  = lifecycle.ClassMissing
	checking = lifecycle.ClassChecking
)

// paths lists the files' paths; an empty list for none.
func paths(files []fv) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestDispose(t *testing.T) {
	roots := []string{"/media/tv", "/media/movies/"}
	for _, tc := range []struct {
		name      string
		files     []fv
		givenUp   bool
		save      string
		mode      lifecycle.Mode
		del, kept []string
		why       string
	}{
		{
			name:  "every media file a copy: the client deletes, extras follow",
			files: []fv{media("S/e1.mkv", copied), media("S/e2.mkv", copied), extra("S/info.nfo", none), extra("S/s.mkv", copied)},
			save:  "/downloads",
			mode:  lifecycle.ModeClientDeletes,
			del:   []string{"S/e1.mkv", "S/e2.mkv", "S/info.nfo", "S/s.mkv"},
			kept:  []string{},
		},
		{
			name:  "some shared: copies and extras deleted by lootarr",
			files: []fv{media("S/e1.mkv", copied), media("S/e2.mkv", shared), extra("S/info.nfo", none), extra("S/cover.jpg", shared)},
			save:  "/downloads",
			mode:  lifecycle.ModeOwnDeletes,
			del:   []string{"S/e1.mkv", "S/info.nfo"},
			kept:  []string{"S/e2.mkv", "S/cover.jpg"},
		},
		{
			name:  "all media shared with extras: only the extras deleted",
			files: []fv{media("S/e1.mkv", shared), extra("S/info.nfo", none), extra("S/s.mkv", copied)},
			save:  "/downloads",
			mode:  lifecycle.ModeOwnDeletes,
			del:   []string{"S/info.nfo", "S/s.mkv"},
			kept:  []string{"S/e1.mkv"},
		},
		{
			name:  "all shared without extras: torrent only",
			files: []fv{media("S/e1.mkv", shared), media("S/e2.mkv", shared)},
			save:  "/downloads",
			mode:  lifecycle.ModeTorrentOnly,
			del:   []string{},
			kept:  []string{"S/e1.mkv", "S/e2.mkv"},
		},
		{
			name:  "a file under a root folder is kept and the client never deletes",
			files: []fv{media("tv/S/e1.mkv", copied), media("other/e2.mkv", copied)},
			save:  "/media",
			mode:  lifecycle.ModeOwnDeletes,
			del:   []string{"other/e2.mkv"},
			kept:  []string{"tv/S/e1.mkv"},
		},
		{
			name:  "every file under a root folder: torrent only",
			files: []fv{media("S/e1.mkv", copied), extra("S/info.nfo", none)},
			save:  "/media/tv",
			mode:  lifecycle.ModeTorrentOnly,
			del:   []string{},
			kept:  []string{"S/e1.mkv", "S/info.nfo"},
		},
		{
			name:  "a root folder given with a trailing slash",
			files: []fv{media("movies/M.mkv", copied)},
			save:  "/media",
			mode:  lifecycle.ModeTorrentOnly,
			del:   []string{},
			kept:  []string{"movies/M.mkv"},
		},
		{
			name:  "the root folder itself counts as under it",
			files: []fv{media("tv", copied)},
			save:  "/media",
			mode:  lifecycle.ModeTorrentOnly,
			del:   []string{},
			kept:  []string{"tv"},
		},
		{
			name:  "a sibling folder sharing the prefix is not under the root",
			files: []fv{media("tv2/e.mkv", copied), media("tvx", copied)},
			save:  "/media",
			mode:  lifecycle.ModeClientDeletes,
			del:   []string{"tv2/e.mkv", "tvx"},
			kept:  []string{},
		},
		{
			name:  "the parent of a root folder is not under it",
			files: []fv{media("media", copied)},
			save:  "/",
			mode:  lifecycle.ModeClientDeletes,
			del:   []string{"media"},
			kept:  []string{},
		},
		{
			name:  "a path that climbs into a root folder is kept",
			files: []fv{media("../media/tv/e.mkv", copied)},
			save:  "/downloads",
			mode:  lifecycle.ModeTorrentOnly,
			del:   []string{},
			kept:  []string{"../media/tv/e.mkv"},
		},
		{
			name:  "only copy: kept with the reason",
			files: []fv{media("a.mkv", none), media("b.mkv", copied)},
			save:  "/downloads",
			mode:  lifecycle.ModeKeep,
			del:   []string{},
			kept:  []string{"a.mkv", "b.mkv"},
			why:   "only copy: the library does not hold these files",
		},
		{
			name:  "missing file: kept with the reason",
			files: []fv{media("a.mkv", copied), extra("b.nfo", missing)},
			save:  "/downloads",
			mode:  lifecycle.ModeKeep,
			del:   []string{},
			kept:  []string{"a.mkv", "b.nfo"},
			why:   "files missing or not visible",
		},
		{
			name: "no files: kept with the reason",
			save: "/downloads",
			mode: lifecycle.ModeKeep,
			del:  []string{},
			kept: []string{},
			why:  "files missing or not visible",
		},
		{
			name:  "checking: kept with the reason",
			files: []fv{media("a.mkv", copied), media("b.mkv", checking)},
			save:  "/downloads",
			mode:  lifecycle.ModeKeep,
			del:   []string{},
			kept:  []string{"a.mkv", "b.mkv"},
			why:   "checking files",
		},
		{
			name:    "given up: every file not shared is deleted, shared kept",
			files:   []fv{media("a.mkv", none), media("b.mkv", shared), extra("c.nfo", none), media("d.mkv", checking), media("e.mkv", copied)},
			givenUp: true,
			save:    "/downloads",
			mode:    lifecycle.ModeOwnDeletes,
			del:     []string{"a.mkv", "c.nfo", "d.mkv", "e.mkv"},
			kept:    []string{"b.mkv"},
		},
		{
			name:    "given up, nothing shared: the client deletes",
			files:   []fv{media("a.mkv", none), extra("c.nfo", copied)},
			givenUp: true,
			save:    "/downloads",
			mode:    lifecycle.ModeClientDeletes,
			del:     []string{"a.mkv", "c.nfo"},
			kept:    []string{},
		},
		{
			name:    "given up with a missing file: lootarr deletes the rest",
			files:   []fv{media("a.mkv", none), media("b.mkv", missing)},
			givenUp: true,
			save:    "/downloads",
			mode:    lifecycle.ModeOwnDeletes,
			del:     []string{"a.mkv"},
			kept:    []string{},
		},
		{
			name:    "given up, every file missing: torrent only",
			files:   []fv{media("a.mkv", missing)},
			givenUp: true,
			save:    "/downloads",
			mode:    lifecycle.ModeTorrentOnly,
			del:     []string{},
			kept:    []string{},
		},
		{
			name:    "given up with a file under a root folder",
			files:   []fv{media("tv/a.mkv", none), media("b.mkv", none)},
			givenUp: true,
			save:    "/media",
			mode:    lifecycle.ModeOwnDeletes,
			del:     []string{"b.mkv"},
			kept:    []string{"tv/a.mkv"},
		},
		{
			name:    "given up without files: the client deletes",
			givenUp: true,
			save:    "/downloads",
			mode:    lifecycle.ModeClientDeletes,
			del:     []string{},
			kept:    []string{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := lifecycle.Dispose(tc.files, tc.givenUp, roots, tc.save)
			if got.Mode != tc.mode {
				t.Errorf("Mode = %q, want %q", got.Mode, tc.mode)
			}
			if !slices.Equal(paths(got.Delete), tc.del) {
				t.Errorf("Delete = %v, want %v", paths(got.Delete), tc.del)
			}
			if !slices.Equal(paths(got.Kept), tc.kept) {
				t.Errorf("Kept = %v, want %v", paths(got.Kept), tc.kept)
			}
			if got.Why != tc.why {
				t.Errorf("Why = %q, want %q", got.Why, tc.why)
			}
		})
	}
}

func TestDisposeWithoutRoots(t *testing.T) {
	got := lifecycle.Dispose([]fv{media("a.mkv", copied)}, false, nil, "/downloads")
	if got.Mode != lifecycle.ModeClientDeletes || len(got.Delete) != 1 || got.Delete[0] != media("a.mkv", copied) {
		t.Fatalf("Dispose = %#v, want the client to delete a.mkv", got)
	}
}
