// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package naming

import (
	"strings"
	"testing"
)

func TestExamplesRenderWithTheImportersFunctions(t *testing.T) {
	schemes := map[string]Scheme{"tv": DefaultTV(), "movie": DefaultMovie(), "music": DefaultMusic()}
	for kind, s := range schemes {
		got := Examples(kind, s)
		if len(got) != 3 || got[0].Sample != "Long title" || got[1].Sample != "Colon in the title" || got[2].Sample != "Multi-part" {
			t.Fatalf("%s: %+v", kind, got)
		}
		for i, e := range got {
			smp := samples[kind][i]
			folder, def := folderDefaults[kind], fileDefaults[kind]
			if e.Folder != s.FolderName(smp.values, folder) || e.File != s.FileName(smp.values, def, smp.ext, smp.original) || e.File == "" {
				t.Fatalf("%s %d: %+v", kind, i, e)
			}
			if kind != "movie" && e.Sub != s.SubName(smp.values, subDefaults[kind]) {
				t.Fatalf("%s sub %+v", kind, e)
			}
			if kind == "movie" && e.Sub != "" {
				t.Fatalf("movie sub %+v", e)
			}
		}
	}
	if got := Examples("book", DefaultMovie()); got != nil {
		t.Fatal("books have no naming yet", got)
	}
}

func TestExamplesFollowTheSchemeSettings(t *testing.T) {
	s := DefaultMovie()
	smart := Examples("movie", s)[1].File
	s.Colon = ColonDelete
	deleted := Examples("movie", s)[1].File
	if smart == deleted || strings.Contains(deleted, ":") {
		t.Fatalf("%q %q", smart, deleted)
	}
	s.Rename = false
	if got := Examples("movie", s)[0].File; got != samples["movie"][0].original {
		t.Fatalf("rename off: %q", got)
	}
	tv := DefaultTV()
	if got := Examples("tv", tv)[2].File; !strings.Contains(got, "E01-E02") {
		t.Fatalf("multi-episode: %q", got)
	}
	tv.File = "{Series Title"
	if got := Examples("tv", tv)[0].File; got != Examples("tv", DefaultTV())[0].File {
		t.Fatalf("a broken template falls back: %q", got)
	}
}
