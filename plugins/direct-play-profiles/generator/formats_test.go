// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func byKey(gf GroupFormats) map[string]abi.FormatDecl {
	out := map[string]abi.FormatDecl{}
	for _, f := range gf.Formats {
		out[f.Key] = f
	}
	return out
}

func cond(f abi.FormatDecl, kind string) abi.ConditionDecl {
	for _, c := range f.Conditions {
		if c.Kind == kind {
			return c
		}
	}
	return abi.ConditionDecl{}
}

func TestFormatsPS5AndAppleTV(t *testing.T) {
	gf := Formats(1, "My devices", Intersect([]catalogue.Device{ps5(), atv()}, false), host(t))
	f := byKey(gf)
	if gf.PlaysOn != "g1playson" || gf.HDR != "g1hdr" {
		t.Fatalf("%+v", gf)
	}
	if got := cond(f["g1playson"], "codec").Values; !slices.Equal(got, []string{"h264", "h265"}) {
		t.Errorf("plays on codecs %v", got)
	}
	if got := cond(f["g1playson"], "audio").Values; !slices.Equal(got, []string{"aac", "ac3", "eac3"}) {
		t.Errorf("plays on audio %v", got)
	}
	if got := cond(f["g1nosound"], "audio").Values; !slices.Equal(got, []string{"dts", "dts-hd", "dts-x", "truehd", "flac", "opus", "mp3", "lpcm"}) {
		t.Errorf("sound complement %v", got)
	}
	if got := cond(f["g1novideo"], "codec").Values; !slices.Equal(got, []string{"av1", "vp9", "xvid", "vc1", "mpeg2"}) {
		t.Errorf("video complement %v", got)
	}
	if f["g1nosound"].Name != "Won't play on My devices: sound" || f["g1playson"].Name != "Plays on My devices" {
		t.Error("names")
	}
	if got := cond(f["g1nohdr"], "hdr").Values; !slices.Equal(got, []string{"hlg"}) {
		t.Errorf("hdr complement %v (HDR10+ plays as HDR10)", got)
	}
	dv := f["g1nodv"]
	if len(dv.Conditions) != 2 || !dv.Conditions[1].Negate || !dv.Conditions[1].Required || dv.Conditions[0].Values[0] != "dv" {
		t.Errorf("dolby vision %+v", dv)
	}
	if got := cond(f["g1nofile"], "container").Values; !slices.Contains(got, "mkv") || slices.Contains(got, "mp4") || !slices.Contains(got, "wmv") {
		t.Errorf("file types %v", got)
	}
	if tb := f["g1notenbit"]; !slices.Equal(cond(tb, "codec").Values, []string{"h264"}) || !cond(tb, "bitdepth").Required {
		t.Errorf("10-bit %+v", tb)
	}
	if got := cond(f["g1nodisc"], "source").Values; !slices.Equal(got, []string{"remux", "disc"}) {
		t.Errorf("discs %v", got)
	}
	if got := cond(f["g1hdr"], "hdr").Values; !slices.Equal(got, []string{"hdr10", "hdr10+"}) {
		t.Errorf("hdr bonus %v", got)
	}
	if len(gf.Reject) != 7 || slices.Contains(gf.Reject, "g1playson") || slices.Contains(gf.Reject, "g1hdr") {
		t.Errorf("reject %v", gf.Reject)
	}
}

func TestFormatsWithReceiverAndDV(t *testing.T) {
	both := []catalogue.Device{atv(), dev("atv2", 2160, map[string]string{"video/h264": sup, "video/h264-10bit": sup, "video/h265": sup,
		"video/h265-10bit": sup, "hdr/hdr10": sup, "hdr/dv": sup, "hdr/dv-p5": sup, "audio/aac": sup, "audio/ac3": sup, "audio/eac3": sup,
		"audio/truehd": pass, "container/mp4": sup})}
	f := byKey(Formats(2, "Living room", Intersect(both, true), host(t)))
	if _, has := f["g2nodv"]; has {
		t.Error("both play Dolby Vision profile 5")
	}
	if slices.Contains(cond(f["g2nosound"], "audio").Values, "truehd") {
		t.Error("truehd passes through to the receiver")
	}
	if !slices.Contains(cond(f["g2hdr"], "hdr").Values, "dv") {
		t.Error("dolby vision earns the HDR bonus")
	}
	if _, has := f["g2notenbit"]; !has {
		t.Error("atv lacks 10-bit H.264")
	}
}

func TestFormatsSDRAndUnknownHostValues(t *testing.T) {
	sdr := dev("old", 1080, map[string]string{"video/h264": sup, "video/h264-10bit": sup, "audio/aac": sup})
	h := host(t)
	h.Conditions["codec"] = append(h.Conditions["codec"], "h266") // a newer lootarr
	f := byKey(Formats(1, "Old", Intersect([]catalogue.Device{sdr}, false), h))
	if _, has := f["g1hdr"]; has {
		t.Error("no HDR bonus without HDR")
	}
	if !slices.Contains(cond(f["g1novideo"], "codec").Values, "h266") {
		t.Error("an unknown host value is not playable")
	}
	if got := cond(f["g1nohdr"], "hdr").Values; !slices.Equal(got, []string{"hdr10", "hdr10+", "hlg"}) {
		t.Errorf("hdr %v", got)
	}
	if _, has := f["g1notenbit"]; has {
		t.Error("10-bit H.264 plays")
	}
	for _, fd := range f {
		if len(fd.Conditions) > 40 || len(fd.Key) > 24 {
			t.Errorf("%s breaks the host limits", fd.Key)
		}
	}
}

// One converted format is enough for the penalty, one preferred format for
// the bonus; none of either adds neither.
func TestChainFormatsWithOneValue(t *testing.T) {
	p := Intersect([]catalogue.Device{atv()}, false)
	p.Chain = &Chained{Penalty: map[string]bool{"audio/dts": true}}
	gf := Formats(1, "Den", p, host(t))
	if gf.Convert != "g1convsound" || gf.Surround != "" || !slices.Equal(cond(byKey(gf)["g1convsound"], "audio").Values, []string{"dts"}) {
		t.Fatalf("one converted: %+v", gf)
	}
	p.Chain = &Chained{Penalty: map[string]bool{}, Prefer: []string{"audio/eac3"}}
	if gf := Formats(1, "Den", p, host(t)); gf.Convert != "" || gf.Surround != "g1surround" {
		t.Fatalf("one preferred: %+v", gf)
	}
}
