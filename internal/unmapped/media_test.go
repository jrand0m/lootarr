// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestIsMedia(t *testing.T) {
	cases := []struct {
		kind domain.MediaKind
		name string
		want bool
	}{
		{domain.KindMovie, "Dockside.2026.1080p.mkv", true},
		{domain.KindMovie, "Dockside.2026.MP4", true},
		{domain.KindTV, "Show.S01E01.avi", true},
		{domain.KindMovie, "dockside-sample.mkv", false},
		{domain.KindMovie, "Dockside.srt", false},
		{domain.KindMovie, "Dockside.nfo", false},
		{domain.KindMovie, "song.flac", false},
		{domain.KindMusic, "01 - Opening.flac", true},
		{domain.KindMusic, "01 - Opening.MP3", true},
		{domain.KindMusic, "cover.jpg", false},
		{domain.KindMusic, "video.mkv", false},
		{domain.KindBook, "book.epub", false},
		{domain.KindBook, "film.mkv", false},
	}
	for _, c := range cases {
		if got := IsMedia(c.kind, c.name); got != c.want {
			t.Errorf("%s %s: %v", c.kind, c.name, got)
		}
	}
	if Scanned(domain.KindBook) || !Scanned(domain.KindMovie) || !Scanned(domain.KindMusic) || !Scanned(domain.KindTV) {
		t.Error("only book roots are left out")
	}
}

// The walk skips hidden entries, the recycle folder, NAS clutter, partial
// files, samples and extras, in any case.
func TestSkip(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"Dockside (2026)/Dockside.mkv",
		"Dockside (2026)/Extras/making-of.mkv", "Dockside (2026)/FEATURETTES/a.mkv", "Dockside (2026)/Behind The Scenes/b.mkv",
		"Dockside (2026)/deleted scenes/c.mkv", "Dockside (2026)/Interviews/d.mkv", "Dockside (2026)/trailers/e.mkv",
		"Dockside (2026)/Shorts/f.mkv", "Dockside (2026)/Sample/s.mkv", "Dockside (2026)/samples/s.mkv",
		".lootarr-recycle/1/old.mkv", ".hidden/h.mkv", "@eaDir/thumb.mkv", "Harbour/.part.mkv", "Harbour/ep.mkv.part",
		"Harbour/ep.mkv",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	err := filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		if skip, ret := Skip(de); skip {
			return ret
		}
		rel, _ := filepath.Rel(root, p)
		got = append(got, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"Dockside (2026)/Dockside.mkv", "Harbour/ep.mkv"}; !slices.Equal(got, want) {
		t.Errorf("walked %v", got)
	}
}
