// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/parse"
)

// ownerFormats are hand-made direct-play formats of the kind owners keep
// for a PlayStation 5: they reject sound and video formats it cannot play
// and disc images and remuxes.
func ownerFormats(t *testing.T) []decide.CustomFormat {
	t.Helper()
	docs := []decide.FormatDoc{
		{Key: "audiops5incompatible", Name: "Audio - PS5 Incompatible (DTS/TrueHD)", Conditions: []decide.ConditionDoc{
			{Kind: decide.CondAudio, Values: []string{"dts", "dts-hd", "dts-x", "truehd"}}}},
		{Key: "rejectnotdirectplay", Name: "Reject - Not Direct Play", Conditions: []decide.ConditionDoc{
			{Kind: decide.CondCodec, Values: []string{"xvid", "vc1", "mpeg2"}}}},
		{Key: "rejectdisc", Name: "Reject - Not Direct Play (discs)", Conditions: []decide.ConditionDoc{
			{Kind: decide.CondSource, Values: []string{"remux", "disc"}}}},
	}
	var out []decide.CustomFormat
	for _, d := range docs {
		f, errs := decide.CompileFormat(d)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		out = append(out, f)
	}
	return out
}

// releases builds 200 titles across codecs, sound, HDR, sources and sizes.
func releases() []struct {
	title string
	gbph  float64 // GB per hour at 120 minutes
} {
	codecs := []string{"H.264", "HEVC", "x265", "AV1", "XviD", "VC-1", "MPEG2", ""}
	audio := []string{"AAC2.0", "DDP5.1", "DD5.1", "DTS", "DTS-HD.MA", "TrueHD.Atmos", "FLAC", "Opus", ""}
	hdr := []string{"", "HDR", "DV", "HDR10Plus"}
	src := []string{"WEB-DL", "BluRay", "REMUX", "WEBRip"}
	res := []string{"1080p", "2160p", "720p"}
	sizes := []float64{1, 3, 6, 9, 15}
	var out []struct {
		title string
		gbph  float64
	}
	for i := 0; len(out) < 200; i++ {
		title := fmt.Sprintf("Quiet.Valley.2019.%s.%s.%s.%s.%s-GRP", res[i%3], src[i/3%4], hdr[i/12%4], audio[i/7%9], codecs[i%8])
		out = append(out, struct {
			title string
			gbph  float64
		}{title, sizes[i%5]})
	}
	return out
}

// The owner shape (PlayStation 5 group, four tiers) rejects every release
// the hand-made formats reject and accepts none above the tier maximum.
func TestOwnerShapeCoversHandMadeFormats(t *testing.T) {
	c, _ := golden(t, "owner-shape")
	owner := ownerFormats(t)
	var tiers []decide.QualityProfile
	for _, p := range c.Customs() {
		if p.Spec().Name == "Low · PS5" || p.Spec().Name == "Medium · PS5" || p.Spec().Name == "High · PS5" || p.Spec().Name == "Ultra · PS5" {
			tiers = append(tiers, p)
		}
	}
	if len(tiers) != 4 {
		t.Fatalf("PS5 tiers: %d", len(tiers))
	}
	rejectedByOwner, checked := 0, 0
	for _, r := range releases() {
		subj := decide.TitleSubject(r.title)
		ownerRejects := slices.ContainsFunc(owner, func(f decide.CustomFormat) bool { return f.Matches(subj) })
		if ownerRejects {
			rejectedByOwner++
		}
		for _, p := range tiers {
			d := decideTitle(p, r.title, int64(r.gbph*2*gb), nil)
			checked++
			if ownerRejects && d.Accepted {
				t.Errorf("%s: accepted by %s although the hand-made formats reject it", r.title, p.Spec().Name)
			}
			if d.Accepted && aboveMax(p, r.title, r.gbph) {
				t.Errorf("%s at %.0f GB/h: accepted by %s above the tier maximum", r.title, r.gbph, p.Spec().Name)
			}
		}
	}
	if rejectedByOwner < 50 || checked != 800 {
		t.Fatalf("fixture too thin: %d owner rejections, %d decisions", rejectedByOwner, checked)
	}
}

// aboveMax reports whether a size exceeds the profile's limit for the
// release's quality (MB per minute).
func aboveMax(p decide.QualityProfile, title string, gbph float64) bool {
	q, ok := decide.QualityOf(parse.ParseRelease(title))
	if !ok {
		return false
	}
	def, has := p.Spec().Sizes[q.ID]
	return has && gbph*1024/60 > def.Max()
}
