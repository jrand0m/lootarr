// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

func TestTheUpgradeCheckReadsAReleaseFromItsName(t *testing.T) {
	v := VideoCandidate("Film.2001.REPACK.1080p.BluRay.x264-GRP", movies.ProfileOrDefault("hd1080p"))
	if v.Quality != "bluray-1080p" || v.Group != "GRP" || v.Revision != 2 {
		t.Fatalf("video: %+v", v)
	}
	a := AudioCandidate("Artist - Album (2001) [FLAC]", "Album/01.flac", music.ProfileOrDefault("standard"))
	if a.Quality != "flac" {
		t.Fatalf("audio: %+v", a)
	}
	cur := CurrentOf(domain.LibraryFile{Quality: "webdl-720p", FormatScore: 5, Group: "X", Revision: 2})
	if cur != (decide.CurrentFile{Quality: "webdl-720p", FormatScore: 5, Group: "X", Revision: 2}) {
		t.Fatalf("current: %+v", cur)
	}
}
