// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

const gb = 1 << 30

// golden parses a declaration the module generated (its golden file) and
// compiles it into a catalog, as the provider service would apply it.
func golden(t *testing.T, name string) (*decide.Catalog, Validated) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pluginTestdata, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	v, errs := Parse(raw, HostModel(), "directplayprofiles")
	if len(errs) > 0 {
		t.Fatalf("the module's declaration is refused: %v", errs)
	}
	c, problems := decide.BuildCatalog(v.Formats(), v.Profiles())
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return c, v
}

func profileNamed(t *testing.T, c *decide.Catalog, name string) decide.QualityProfile {
	t.Helper()
	for _, p := range c.Customs() {
		if p.Spec().Name == name {
			return p
		}
	}
	t.Fatalf("no profile %q", name)
	return decide.QualityProfile{}
}

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func decideTitle(p decide.QualityProfile, title string, size int64, cur *decide.CurrentFile) domain.Decision {
	return decide.Decide(decide.Input{
		Release: domain.Release{ID: title, Title: title, Protocol: domain.ProtoTorrent, Size: size, PublishedAt: now.Add(-48 * time.Hour),
			Seeders: 50, Indexers: []domain.IndexerRef{{Key: "idx", Name: "idx", Priority: 25}}},
		Parsed:  parse.ParseRelease(title),
		Item:    decide.Item{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 1}, Monitored: true, Available: true, Profile: p, RuntimeMinutes: 120, Current: cur},
		Context: decide.Context{Now: now},
	})
}

func rejectedBy(d domain.Decision) []string {
	var out []string
	for _, r := range d.Reasons {
		if r.RuleID == "format.reject" {
			out = append(out, r.Message)
		}
	}
	return out
}

func reasonIDs(d domain.Decision) []string {
	var out []string
	for _, r := range d.Reasons {
		out = append(out, r.RuleID)
	}
	return out
}

// PlayStation 5 and Apple TV 4K (1st gen): the sourced data confirms H.264
// video and AAC sound in common; Dolby Digital Plus is confirmed for the
// Apple TV only, so it is rejected for the pair.
func TestGeneratedDeclarationDecidesPS5AndAppleTV(t *testing.T) {
	c, _ := golden(t, "ps5-appletv4k1")
	medium := profileNamed(t, c, "Medium · My devices")
	high := profileNamed(t, c, "High · My devices")
	cases := []struct {
		title  string
		accept bool
		format string
	}{
		{"Quiet.Valley.2019.1080p.WEB-DL.DTS.H.264-GRP", false, "Won't play on My devices: sound"},
		{"Quiet.Valley.2019.1080p.WEB-DL.DDP5.1.H.264-GRP", false, "Won't play on My devices: sound"},
		{"Quiet.Valley.2019.1080p.WEB-DL.AAC2.0.H.264-GRP", true, ""},
		{"Quiet.Valley.2019.1080p.WEB-DL.H.264-GRP", true, ""}, // no audio stated: not rejected for sound
		{"Quiet.Valley.2019.1080p.WEB-DL.AAC2.0.HEVC-GRP", false, "Won't play on My devices: video"},
		{"Quiet.Valley.2019.1080p.WEB-DL.Hi10P.AAC.H.264-GRP", false, "Won't play on My devices: 10-bit video"},
	}
	for _, cs := range cases {
		d := decideTitle(medium, cs.title, 6*gb, nil)
		if d.Accepted != cs.accept || cs.format != "" && !strings.Contains(strings.Join(rejectedBy(d), "|"), cs.format) {
			t.Errorf("%s: accepted %v, reasons %v", cs.title, d.Accepted, d.Reasons)
		}
	}
	dv := decideTitle(high, "Quiet.Valley.2019.2160p.WEB-DL.DV.AAC.H.264-GRP", 20*gb, nil)
	if dv.Accepted || !strings.Contains(strings.Join(rejectedBy(dv), "|"), "Dolby Vision without HDR10") {
		t.Errorf("DV-only: %v", dv.Reasons)
	}
}

// The Medium tier keeps 1080p files between about 1.5 and 4 GB per hour and
// stops upgrading once it has one.
func TestMediumTierSizesAndUpgrades(t *testing.T) {
	c, _ := golden(t, "ps5-appletv4k1")
	medium := profileNamed(t, c, "Medium · My devices")
	title := "Quiet.Valley.2019.1080p.WEB-DL.AAC2.0.H.264-GRP"
	ok := decideTitle(medium, title, 6*gb, nil) // 3 GB per hour at 120 minutes
	if !ok.Accepted || ok.FormatScore != medium.Spec().CutoffFormatScore {
		t.Fatalf("3 GB/h: %v (score %d)", ok.Reasons, ok.FormatScore)
	}
	big := decideTitle(medium, title, 18*gb, nil) // 9 GB per hour
	if big.Accepted || !slices.Contains(reasonIDs(big), "size.max") {
		t.Fatalf("9 GB/h: %v", big.Reasons)
	}
	from720 := decide.CurrentFile{Quality: "webdl-720p", FormatScore: 100}
	if up, why := decide.IsUpgrade(medium, from720, decide.Candidate{Quality: "webdl-1080p", FormatScore: 100}); !up {
		t.Fatalf("720p → 1080p is an upgrade: %s", why)
	}
	at1080 := decide.CurrentFile{Quality: "webdl-1080p", FormatScore: 100}
	if up, _ := decide.IsUpgrade(medium, at1080, decide.Candidate{Quality: "bluray-1080p", FormatScore: 100}); up {
		t.Fatal("a larger 1080p release after the cutoff is not an upgrade")
	}
	for _, q := range []string{"Quiet.Valley.2019.1080p.BluRay.REMUX.AAC.H.264-GRP", "Quiet.Valley.2019.1080p.BluRay.AVC.ISO"} {
		if d := decideTitle(medium, q, 6*gb, nil); d.Accepted || !slices.Contains(reasonIDs(d), "quality.not_allowed") {
			t.Errorf("%s: %v", q, d.Reasons)
		}
	}
}
