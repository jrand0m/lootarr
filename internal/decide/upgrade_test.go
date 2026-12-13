// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestIsUpgrade(t *testing.T) {
	base := ProfileSpec{Name: "p", Kind: domain.KindMovie, Upgrades: true,
		Groups: single("webdl-720p", "webdl-1080p", "bluray-1080p"), Cutoff: "webdl-1080p", CutoffFormatScore: 100}
	on, err := NewQualityProfile(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Upgrades = false
	off, _ := NewQualityProfile(base)

	cases := []struct {
		name string
		p    QualityProfile
		cur  CurrentFile
		cand Candidate
		want bool
	}{
		// the upgrade ladder: 720p/0 → 1080p/0 → 1080p/100 → nothing more
		{"higher quality", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-1080p"}, true},
		{"same quality, higher score", on, CurrentFile{Quality: "webdl-1080p"}, Candidate{Quality: "webdl-1080p", FormatScore: 100}, true},
		{"both cutoffs met", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100}, Candidate{Quality: "bluray-1080p", FormatScore: 200}, false},
		{"same quality, same score", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-720p"}, false},
		{"lower quality", on, CurrentFile{Quality: "webdl-1080p"}, Candidate{Quality: "webdl-720p", FormatScore: 50}, false},
		{"upgrades off", off, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "webdl-1080p"}, false},
		{"candidate not allowed", on, CurrentFile{Quality: "webdl-720p"}, Candidate{Quality: "remux-1080p"}, false},
		{"current outside profile", on, CurrentFile{Quality: "sdtv"}, Candidate{Quality: "webdl-720p"}, true},
		// propers and repacks upgrade even past the cutoffs
		{"proper any group", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100, Group: "A", Revision: 1},
			Candidate{Quality: "webdl-1080p", FormatScore: 100, Group: "B", Revision: 2, Proper: true}, true},
		{"repack same group", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100, Group: "A"},
			Candidate{Quality: "webdl-1080p", FormatScore: 100, Group: "a", Revision: 2}, true},
		{"repack other group", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100, Group: "A"},
			Candidate{Quality: "webdl-1080p", FormatScore: 100, Group: "B", Revision: 2}, false},
		{"older revision", on, CurrentFile{Quality: "webdl-1080p", FormatScore: 100, Group: "A", Revision: 3},
			Candidate{Quality: "webdl-1080p", FormatScore: 100, Group: "A", Revision: 2, Proper: true}, false},
	}
	for _, c := range cases {
		got, why := IsUpgrade(c.p, c.cur, c.cand)
		if got != c.want {
			t.Errorf("%s: got %v (%s)", c.name, got, why)
		}
		if !got && why == "" {
			t.Errorf("%s: a refusal must say why", c.name)
		}
	}
}

func TestEveryShippedProfileUpgradesToItsCutoff(t *testing.T) {
	for _, kind := range []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic} {
		for _, p := range DefaultProfiles(kind) {
			s := p.Spec()
			worst := s.Groups[0].Qualities[0]
			if w, _ := p.Rank(worst); w == mustRank(t, p, s.Cutoff) {
				worst = "unknown" // the cutoff is the lowest group: anything from outside the profile is below it
			}
			if ok, why := IsUpgrade(p, CurrentFile{Quality: worst}, Candidate{Quality: s.Cutoff}); !ok {
				t.Errorf("%s %s: %s does not replace %s (%s)", kind, s.Name, s.Cutoff, worst, why)
			}
		}
	}
}

func mustRank(t *testing.T, p QualityProfile, id QualityID) int {
	t.Helper()
	r, ok := p.Rank(id)
	if !ok {
		t.Fatalf("%s does not allow %s", p.Spec().Name, id)
	}
	return r
}

func TestIsUpgrade_FileAboveTheProfileIsReplacedOnlyWhenChosen(t *testing.T) {
	p := capped(t)
	off := p
	off.spec.Upgrades = false
	cases := []struct {
		name string
		p    QualityProfile
		cur  CurrentFile
		cand Candidate
		want bool
	}{
		{"4K file kept", p, CurrentFile{Quality: "webdl-2160p"}, Candidate{Quality: "bluray-1080p", FormatScore: 500}, false},
		{"remux file kept", p, CurrentFile{Quality: "remux-1080p"}, Candidate{Quality: "webdl-1080p"}, false},
		{"4K file chosen for replacing", p, CurrentFile{Quality: "webdl-2160p", Replace: true}, Candidate{Quality: "webdl-720p"}, true},
		{"chosen, candidate not allowed", p, CurrentFile{Quality: "webdl-2160p", Replace: true}, Candidate{Quality: "remux-1080p"}, false},
		{"chosen, upgrades off", off, CurrentFile{Quality: "webdl-2160p", Replace: true}, Candidate{Quality: "webdl-1080p"}, false},
		{"oversized file chosen for replacing", p, CurrentFile{Quality: "bluray-1080p", FormatScore: 0, Size: 20 * gb, Replace: true},
			Candidate{Quality: "webdl-720p"}, true},
		{"below the profile still upgrades", p, CurrentFile{Quality: "sdtv"}, Candidate{Quality: "webdl-720p"}, true},
	}
	for _, c := range cases {
		got, why := IsUpgrade(c.p, c.cur, c.cand)
		if got != c.want {
			t.Errorf("%s: got %v (%s)", c.name, got, why)
		}
	}
	if _, why := IsUpgrade(p, CurrentFile{Quality: "webdl-2160p"}, Candidate{Quality: "webdl-1080p"}); !strings.Contains(why, "above this profile") {
		t.Fatalf("why: %q", why)
	}
}

// Same quality: the score must rise by at least the increment, and a lower
// score never counts as a rise.
func TestIsUpgrade_ScoreIncrementBoundary(t *testing.T) {
	p, err := NewQualityProfile(ProfileSpec{Name: "p", Kind: domain.KindMovie, Upgrades: true, Groups: single("webdl-1080p"),
		Cutoff: "webdl-1080p", CutoffFormatScore: 100, MinUpgradeIncrement: 5})
	if err != nil {
		t.Fatal(err)
	}
	cur := CurrentFile{Quality: "webdl-1080p", FormatScore: 10}
	for score, want := range map[int]bool{15: true, 14: false, 0: false} {
		if got, _ := IsUpgrade(p, cur, Candidate{Quality: "webdl-1080p", FormatScore: score}); got != want {
			t.Errorf("score %d over 10: %v", score, got)
		}
	}
}
