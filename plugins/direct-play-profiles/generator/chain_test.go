// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
)

func part(t *testing.T, role, id string) *catalogue.Part {
	t.Helper()
	p, ok := shipped(t).Part(role, id)
	if !ok {
		t.Fatalf("no %s %s", role, id)
	}
	return &p
}

func boxes(t *testing.T, ids ...string) []catalogue.Device {
	t.Helper()
	idx := shipped(t).Index()
	out := make([]catalogue.Device, len(ids))
	for i, id := range ids {
		out[i] = idx[id]
	}
	return out
}

// livingRoomChain: a 1080p SDR screen, an Apple TV 4K (1st gen), Plex and a HomePod pair.
func livingRoomChain(t *testing.T) Playable {
	return Chain(boxes(t, "appleTv4kGen1"), Layers{Screen: part(t, catalogue.RoleScreen, "tv1080"),
		App: part(t, catalogue.RoleApp, "plex"), Sound: part(t, catalogue.RoleSound, "homePodPair")})
}

func TestChainLivingRoom(t *testing.T) {
	p := livingRoomChain(t)
	if p.MaxRes != 1080 || p.Chain.ScreenRes != 1080 {
		t.Fatalf("resolution %d %d", p.MaxRes, p.Chain.ScreenRes)
	}
	for key, want := range map[string]bool{
		"hdr/hdr10": false, "hdr/hdr10plus": false, "hdr/dv-p5": false, "video/av1": false, "video/h265": true,
		"container/mkv": true, "container/mp4": true, "audio/eac3": true, "audio/truehd": true, "audio/dts": true,
	} {
		if p.Plays(key) != want {
			t.Errorf("%s plays %v", key, p.Plays(key))
		}
	}
	c := p.Chain
	if !reflect.DeepEqual(c.ScreenVeto, []string{"hdr/hdr10", "hdr/hdr10plus", "hdr/dv-p5"}) {
		t.Errorf("veto %v", c.ScreenVeto)
	}
	if !c.Penalty["audio/truehd"] || !c.Penalty["audio/dts-hd"] || c.Penalty["audio/eac3"] || !c.Penalty["subtitle/pgs"] {
		t.Errorf("penalty %v", c.Penalty)
	}
	if !reflect.DeepEqual(c.Remuxed, []string{"container/mkv", "container/avi", "container/ts"}) {
		t.Errorf("remuxed %v", c.Remuxed)
	}
	if !c.Surround || !c.Atmos || !reflect.DeepEqual(c.Prefer, []string{"audio/ac3", "audio/eac3"}) {
		t.Errorf("surround %v atmos %v prefer %v", c.Surround, c.Atmos, c.Prefer)
	}
	if p.Empty {
		t.Fatal("empty")
	}
}

func TestChainScreenWithHDR(t *testing.T) {
	p := Chain(boxes(t, "appleTv4kGen2"), Layers{Screen: part(t, catalogue.RoleScreen, "tv4kDv")})
	if p.MaxRes != 2160 || p.Chain.ScreenRes != 0 {
		t.Fatalf("4K box on a 4K screen: %d", p.MaxRes)
	}
	if !p.Plays("hdr/hdr10") || !p.Plays("hdr/dv-p5") || p.Plays("hdr/hlg") {
		t.Errorf("hdr10 %v p5 %v hlg %v", p.Plays("hdr/hdr10"), p.Plays("hdr/dv-p5"), p.Plays("hdr/hlg"))
	}
	if p.Plays("hdr/hdr10plus") != p.Plays("hdr/hdr10") {
		t.Error("HDR10+ shows as HDR10 on an HDR10 screen")
	}
	hdr10only := Chain(boxes(t, "appleTv4kGen2"), Layers{Screen: part(t, catalogue.RoleScreen, "tv4kHdr10")})
	if hdr10only.Plays("hdr/dv-p5") || !hdr10only.Plays("hdr/hdr10plus") {
		t.Error("profile 5 needs a Dolby Vision screen; HDR10+ plays as HDR10")
	}
}

func TestChainBoxWithoutHDROnAnHDRScreen(t *testing.T) {
	p := Chain(boxes(t, "appleTvHd"), Layers{Screen: part(t, catalogue.RoleScreen, "tv4kDv")})
	if p.Plays("hdr/hdr10") || len(p.Chain.ScreenVeto) != 0 || p.MaxRes != 1080 {
		t.Fatalf("the box decides: hdr10 %v veto %v res %d", p.Plays("hdr/hdr10"), p.Chain.ScreenVeto, p.MaxRes)
	}
}

func TestChainAppNeverAddsVideo(t *testing.T) {
	p := Chain(boxes(t, "appleTv4kGen1"), Layers{App: part(t, catalogue.RoleApp, "plex")})
	if p.Plays("video/av1") || p.Plays("video/vc1") {
		t.Fatal("an app adds no video codec")
	}
	own := Chain(boxes(t, "appleTv4kGen1"), Layers{App: part(t, catalogue.RoleApp, "boxPlayer")})
	if own.Plays("container/mkv") || own.Plays("audio/truehd") || len(own.Chain.Penalty) != 0 {
		t.Fatal("the box's own player plays only what the box plays")
	}
}

func TestChainSound(t *testing.T) {
	stereo := Chain(boxes(t, "appleTv4kGen1"), Layers{Sound: part(t, catalogue.RoleSound, "homePodMiniPair")})
	if stereo.Chain.Surround || stereo.Chain.Atmos || len(stereo.Chain.Prefer) != 0 || !stereo.Plays("audio/eac3") {
		t.Fatalf("stereo sound: still plays, no bonus: %+v", stereo.Chain)
	}
	// a box that only passes TrueHD through plays it into a receiver that decodes it
	shield := boxes(t, "shieldTv2019")
	avr := Chain(shield, Layers{Sound: part(t, catalogue.RoleSound, "avrAll")})
	bar := Chain(shield, Layers{Sound: part(t, catalogue.RoleSound, "soundbarDd")})
	if !avr.Plays("audio/truehd") || bar.Plays("audio/truehd") {
		t.Fatalf("pass-through: receiver %v soundbar %v", avr.Plays("audio/truehd"), bar.Plays("audio/truehd"))
	}
	if !bar.Chain.Surround || bar.Chain.Atmos {
		t.Fatalf("a Dolby Digital soundbar plays surround, no Atmos: %+v", bar.Chain)
	}
}

func TestChainOverrides(t *testing.T) {
	o, bad := ParseOverrides([]string{"container/mkv=unsupported", " audio/eac3=penalty", "audio/dts=supported"})
	if bad != "" {
		t.Fatal(bad)
	}
	p := Chain(boxes(t, "appleTv4kGen1"), Layers{App: part(t, catalogue.RoleApp, "plex"), Overrides: o})
	if p.Plays("container/mkv") || !p.Chain.Penalty["audio/eac3"] || p.Chain.Penalty["audio/dts"] || !p.Plays("audio/dts") {
		t.Fatalf("overrides: %+v", p.Chain)
	}
	if !reflect.DeepEqual(p.Chain.SetByYou, []string{"audio/eac3", "audio/dts", "container/mkv"}) {
		t.Fatalf("set by you %v", p.Chain.SetByYou)
	}
	var lines []string
	for _, v := range catalogue.Vocabulary["video"] {
		lines = append(lines, "video/"+v+"=unsupported")
	}
	noVideo, _ := ParseOverrides(lines)
	if !Chain(boxes(t, "appleTv4kGen1"), Layers{Overrides: noVideo}).Empty {
		t.Fatal("no video left: empty")
	}
	for _, line := range []string{"video/h266=supported", "container/mkv=maybe", "nonsense"} {
		if _, bad := ParseOverrides([]string{line}); bad != line {
			t.Errorf("%q accepted", line)
		}
	}
}

func TestChainEmptyBoxesStayEmpty(t *testing.T) {
	if p := Chain(nil, Layers{Screen: part(t, catalogue.RoleScreen, "tv1080")}); !p.Empty || p.Chain == nil {
		t.Fatal("no boxes")
	}
}

// Only formats the box gets to the sound system and the sound system
// decodes become playable.
func TestApplySoundNeedsBoxAndDecoder(t *testing.T) {
	p := &Playable{Values: map[string]bool{}, Missing: map[string][]string{}, Chain: &Chained{Penalty: map[string]bool{}},
		Devices: []catalogue.Device{{Rows: map[string]catalogue.Row{"audio/ac3": {State: catalogue.Passthrough}, "audio/dts": {State: catalogue.Passthrough}}}}}
	applySound(p, &catalogue.Part{Rows: map[string]catalogue.Row{"sink/decode/ac3": {State: catalogue.Supported}}})
	if !p.Values["audio/ac3"] || p.Values["audio/dts"] || p.Values["audio/truehd"] {
		t.Fatalf("%v", p.Values)
	}
}

// Six PCM channels are surround; only formats that play without
// converting are preferred.
func TestPreferSurroundEdges(t *testing.T) {
	p := &Playable{Values: map[string]bool{"audio/ac3": true, "audio/eac3-atmos": false}, Chain: &Chained{Penalty: map[string]bool{}}}
	preferSurround(p, &catalogue.Part{Rows: map[string]catalogue.Row{catalogue.DimSinkChannel: {Value: 6}, catalogue.DimSinkAtmos: {State: catalogue.Supported}}})
	if c := p.Chain; !c.Surround || c.Atmos || !reflect.DeepEqual(c.Prefer, []string{"audio/ac3"}) {
		t.Fatalf("%+v", c)
	}
}
