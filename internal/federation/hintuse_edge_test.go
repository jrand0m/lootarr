// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
)

var clubMatch = []domain.Release{{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, InfoHash: "aabbccddeeff00112233445566778899aabbccdd"}}

// albumFiles is a library where only the album with the given MBID has
// files.
type albumFiles struct {
	music  *useNode
	filled string
}

func (a *albumFiles) FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	al, err := a.music.lib.Music().Album(ctx, item.ID)
	if err != nil || al.MBID != a.filled {
		return nil, err
	}
	return []domain.LibraryFile{{ID: 1, Path: "/music/b/01.flac"}}, nil
}

func (a *albumFiles) File(context.Context, int64) (domain.LibraryFile, bool, error) {
	return domain.LibraryFile{}, false, nil
}

// newLibraryUseNode is a use node whose library has files of the album filled.
func newLibraryUseNode(t *testing.T, filled string) *useNode {
	t.Helper()
	u := &useNode{hintNode: &hintNode{node: newNode(t, nil)}, f: newHintSearcher()}
	lib := &albumFiles{music: u, filled: filled}
	u.deps = func(d *federation.Deps) { d.Indexers, d.Search, d.Library = clubOnly{}, u.f, lib }
	u.start()
	u.clock.Advance(time.Second)
	return u
}

func TestAnAlbumWithFilesNeedsNoSearch(t *testing.T) {
	for _, c := range []struct {
		name   string
		filled string
		normal bool
	}{{"the other album has files", albumB, false}, {"no album has files", "", true}} {
		t.Run(c.name, func(t *testing.T) {
			u := newLibraryUseNode(t, c.filled)
			u.lib.KnowArtist(artist, albumA, albumB)
			u.f.releases["club"] = clubMatch
			u.replicate("music:mb:"+artist, albumA)
			if _, grabbed, searched := u.f.snapshot(); len(grabbed) != 1 || (len(searched) == 1) != c.normal {
				t.Fatalf("grabbed %d searched %v", len(grabbed), searched)
			}
		})
	}
}

func TestAHintForAnAlbumTheArtistLacksIsSkipped(t *testing.T) {
	u := newUseNode(t)
	u.lib.KnowArtist(artist, albumA)
	u.f.releases["club"] = clubMatch
	u.replicate("music:mb:"+artist, albumB)
	if _, grabbed, searched := u.f.snapshot(); len(grabbed) != 0 || len(searched) != 1 || len(u.hintEvents()) != 0 {
		t.Fatalf("grabbed %d searched %v events %v", len(grabbed), searched, u.hintEvents())
	}
}
