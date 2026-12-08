// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func tiers(t *testing.T) []catalogue.Tier {
	t.Helper()
	b, err := os.ReadFile("../data/tiers.json")
	if err != nil {
		t.Fatal(err)
	}
	tt, err := catalogue.DecodeTiers(b)
	if err != nil {
		t.Fatal(err)
	}
	if errs := catalogue.CheckTiers(tt); len(errs) > 0 {
		t.Fatal(errs)
	}
	return tt.Tiers
}

func TestTierDataMatchesTheTable(t *testing.T) {
	want := map[string]map[string][3]float64{
		"low":    {"720": {8, 17, 25}, "1080": {13, 25, 33}},
		"medium": {"720": {13, 25, 33}, "1080": {25, 50, 67}},
		"high":   {"1080": {50, 100, 167}, "2160": {83, 133, 233}},
		"ultra":  {"1080": {83, 167, 333}, "2160": {167, 250, 583}},
	}
	for _, tier := range tiers(t) {
		for res, s := range want[tier.ID] {
			if tier.Sizes[res] != s {
				t.Errorf("%s %s = %v, want %v", tier.ID, res, tier.Sizes[res], s)
			}
		}
	}
}

func TestTierProfilesMedium(t *testing.T) {
	p := Intersect([]catalogue.Device{ps5(), atv()}, false)
	gf := Formats(1, "My devices", p, host(t))
	profs, warns := TierProfiles(1, "My devices", p, gf, tiers(t), []string{"medium"}, host(t))
	if len(profs) != 1 || len(warns) != 0 {
		t.Fatalf("%+v %v", profs, warns)
	}
	m := profs[0]
	if m.Key != "g1medium" || m.Name != "Medium · My devices" || m.Cutoff != "1080p WEB/Bluray" || !m.Upgrades || m.CutoffScore != 100 || m.MinScore != 0 {
		t.Fatalf("%+v", m)
	}
	if len(m.Groups) != 2 || !slices.Equal(m.Groups[1].Qualities, []string{"webrip-1080p", "webdl-1080p", "bluray-1080p"}) {
		t.Fatalf("groups %+v", m.Groups)
	}
	for _, s := range m.Sizes {
		if strings.HasSuffix(s.Quality, "1080p") && (s.Min != 25 || s.Preferred != 50 || s.Max != 67) {
			t.Fatalf("size %+v", s)
		}
	}
	if m.Scores[0] != (abi.ScoreDecl{Format: "g1playson", Score: 100}) || len(m.Scores) != 1+len(gf.Reject) || !m.Scores[1].Reject {
		t.Fatalf("scores %+v", m.Scores)
	}
}

func TestTierUltraPrefersHDR(t *testing.T) {
	p := Intersect([]catalogue.Device{ps5(), atv()}, false)
	gf := Formats(1, "X", p, host(t))
	profs, _ := TierProfiles(1, "X", p, gf, tiers(t), []string{"ultra", "high"}, host(t))
	if len(profs) != 2 || profs[0].Key != "g1high" || profs[1].Key != "g1ultra" {
		t.Fatalf("table order %+v", profs)
	}
	u := profs[1]
	if u.CutoffScore != 150 || u.Scores[1] != (abi.ScoreDecl{Format: "g1hdr", Score: 50}) || u.Cutoff != "2160p WEB/Bluray" {
		t.Fatalf("ultra %+v", u)
	}
	if profs[0].CutoffScore != 100 {
		t.Error("only ultra prefers HDR")
	}
	sdr := Intersect([]catalogue.Device{dev("old", 2160, map[string]string{"video/h264": sup, "audio/aac": sup})}, false)
	profs, _ = TierProfiles(1, "X", sdr, Formats(1, "X", sdr, host(t)), tiers(t), []string{"ultra"}, host(t))
	if profs[0].CutoffScore != 100 {
		t.Error("no HDR preference when the group plays no HDR")
	}
}

func TestTierCappingAndMerging(t *testing.T) {
	hd := Intersect([]catalogue.Device{dev("hd", 1080, map[string]string{"video/h264": sup, "audio/aac": sup, "hdr/hdr10": sup})}, false)
	gf := Formats(1, "X", hd, host(t))
	profs, warns := TierProfiles(1, "X", hd, gf, tiers(t), []string{"medium", "high", "ultra"}, host(t))
	if len(profs) != 2 || profs[1].Key != "g1high" || profs[1].Cutoff != "1080p WEB/Bluray" || len(profs[1].Groups) != 1 {
		t.Fatalf("%+v", profs)
	}
	codes := map[string]int{}
	for _, w := range warns {
		codes[w.Code]++
	}
	if codes[abi.WarnTierCapped] != 2 || codes[abi.WarnTierMerged] != 1 {
		t.Fatalf("warnings %v", warns)
	}
	if profs[1].CutoffScore != 100 {
		t.Error("a capped ultra/high never requires HDR")
	}
	sd := Intersect([]catalogue.Device{dev("sd", 720, map[string]string{"video/h264": sup})}, false)
	profs, _ = TierProfiles(1, "X", sd, Formats(1, "X", sd, host(t)), tiers(t), []string{"high"}, host(t))
	if len(profs) != 1 || profs[0].Groups[0].Name != "720p WEB/Bluray" || profs[0].Sizes[0].Max != 167 {
		t.Fatalf("capped below the table %+v", profs)
	}
	h := host(t)
	h.Qualities = slices.DeleteFunc(slices.Clone(h.Qualities), func(q abi.HostQuality) bool { return q.Resolution == 720 })
	profs, warns = TierProfiles(1, "X", sd, Formats(1, "X", sd, h), tiers(t), []string{"low"}, h)
	if len(profs) != 0 || warns[len(warns)-1].Code != abi.WarnQualityMissing {
		t.Fatalf("missing qualities %+v %v", profs, warns)
	}
}
