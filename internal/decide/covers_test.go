// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestCovers(t *testing.T) {
	base := ProfileSpec{Name: "p", Kind: domain.KindMovie, Upgrades: true,
		Groups: single("webdl-720p", "webdl-1080p", "bluray-1080p"), Cutoff: "webdl-1080p", CutoffFormatScore: 100}
	on, err := NewQualityProfile(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Upgrades = false
	off, _ := NewQualityProfile(base)
	cases := []struct {
		name      string
		p         QualityProfile
		cur       CurrentFile
		cand      Candidate
		oversized bool
		want      bool
		why       string
	}{
		{"equal quality and score", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-720p"}, false, true,
			"the profile keeps the library's webdl-720p over webdl-720p: webdl-720p score 0 is not better than current webdl-720p score 0"},
		{"library better", on, CurrentFile{Quality: "bluray-1080p"}, Candidate{Quality: "webdl-720p"}, false, true,
			"the profile keeps the library's bluray-1080p over webdl-720p: webdl-720p score 0 is not better than current bluray-1080p score 0"},
		{"release not allowed (a 4K copy of a 1080p library)", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "remux-2160p"}, false, true,
			"remux-2160p is not allowed by the profile"},
		{"release oversized", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-1080p"}, true, true,
			"webdl-1080p is larger than the profile allows"},
		{"release ranks higher, cutoff met", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100}, Candidate{Quality: "bluray-1080p"}, false, true,
			"the profile keeps the library's webdl-1080p over bluray-1080p: current file already meets the quality and score cutoffs"},
		{"release ranks higher, upgrades off", off, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-1080p"}, false, true,
			"the profile keeps the library's webdl-720p over webdl-1080p: upgrades are off in this profile"},
		{"an upgrade", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-1080p"}, false, false,
			"webdl-1080p upgrades the library's webdl-720p"},
		{"a repack of the same group", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100, Group: "A"},
			Candidate{Quality: "webdl-1080p", FormatScore: 100, Group: "A", Revision: 2}, false, false,
			"webdl-1080p upgrades the library's webdl-1080p"},
		{"library file outside the profile", on, CurrentFile{Quality: "sdtv"}, Candidate{Quality: "webdl-720p"}, false, false,
			"the library's sdtv is outside the profile; replacing it is a separate decision"},
		{"library file outside the profile, release not allowed either", on, CurrentFile{Quality: "remux-2160p"},
			Candidate{Quality: "remux-2160p"}, false, false, "the library's remux-2160p is outside the profile; replacing it is a separate decision"},
		{"library file chosen for replacing", on, CurrentFile{Quality: "bluray-1080p", FormatScore: 100, Replace: true},
			Candidate{Quality: "webdl-720p"}, false, false, "webdl-720p upgrades the library's bluray-1080p"},
	}
	for _, c := range cases {
		got, why := Covers(c.p, c.cur, c.cand, c.oversized)
		if got != c.want || why != c.why {
			t.Errorf("%s: got %v %q, want %v %q", c.name, got, why, c.want, c.why)
		}
	}
}

func TestOversized(t *testing.T) {
	p, err := NewQualityProfile(ProfileSpec{Name: "p", Kind: domain.KindMovie, Upgrades: true,
		Groups: single("webdl-1080p"), Cutoff: "webdl-1080p"})
	if err != nil {
		t.Fatal(err)
	}
	max := Bounds(p.Definition(nil, "webdl-1080p"), domain.KindMovie, 100).Max
	if max <= 0 {
		t.Fatalf("max %d", max)
	}
	for _, c := range []struct {
		size int64
		want bool
	}{{0, false}, {max, false}, {max + 1, true}} {
		if got := p.Oversized(nil, "webdl-1080p", domain.KindMovie, 100, c.size); got != c.want {
			t.Errorf("%d: %v", c.size, got)
		}
	}
}

// The release decision and the repeat check share one limit: a profile's
// own GB ceiling makes a release oversized for both.
func TestOversizedHonoursTheProfileCeiling(t *testing.T) {
	p, err := NewQualityProfile(ProfileSpec{Name: "p", Kind: domain.KindMovie, Upgrades: true,
		Groups: single("bluray-1080p"), Cutoff: "bluray-1080p", Ceilings: Ceilings{Movie: 5 * gb}})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Oversized(nil, "bluray-1080p", domain.KindMovie, 120, 6*gb) || p.Oversized(nil, "bluray-1080p", domain.KindMovie, 120, 4*gb) {
		t.Fatal("5 GB ceiling")
	}
	if b := p.Bounds(nil, "bluray-1080p", domain.KindMovie, 120); b.Max != 5*gb || !b.Limit {
		t.Fatalf("%+v", b)
	}
}
