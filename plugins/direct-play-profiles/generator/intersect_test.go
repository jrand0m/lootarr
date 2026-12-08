// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// dev builds a device: every row unknown except the given ones.
func dev(id string, res int, rows map[string]string) catalogue.Device {
	d := catalogue.Device{ID: id, Label: "Device " + id, Status: catalogue.Active, Rows: map[string]catalogue.Row{}}
	for _, k := range catalogue.Keys() {
		d.Rows[k] = catalogue.Row{State: catalogue.Unknown}
	}
	d.Rows[catalogue.DimResolution] = catalogue.Row{Value: res, Source: "s"}
	d.Rows[catalogue.DimFramerate] = catalogue.Row{Value: 60, Source: "s"}
	for k, st := range rows {
		d.Rows[k] = catalogue.Row{State: st, Source: "s"}
	}
	return d
}

const (
	sup  = catalogue.Supported
	pass = catalogue.Passthrough
	fb   = catalogue.Fallback
	uns  = catalogue.Unsupported
)

// ps5-like and appletv-like devices.
func ps5() catalogue.Device {
	return dev("ps5", 2160, map[string]string{"video/h264": sup, "video/h265": sup, "video/h265-10bit": sup, "hdr/hdr10": sup,
		"audio/aac": sup, "audio/ac3": sup, "audio/eac3": sup, "audio/dts": pass, "container/mkv": sup, "container/mp4": sup})
}

func atv() catalogue.Device {
	return dev("atv", 2160, map[string]string{"video/h264": sup, "video/h265": sup, "video/h265-10bit": sup, "hdr/hdr10": sup,
		"hdr/dv": sup, "hdr/dv-p5": sup, "audio/aac": sup, "audio/ac3": sup, "audio/eac3": sup, "audio/truehd": pass, "container/mp4": sup})
}

func TestIntersectAllMustPlay(t *testing.T) {
	p := Intersect([]catalogue.Device{ps5(), atv()}, false)
	for key, want := range map[string]bool{"video/h264": true, "video/h265": true, "audio/eac3": true, "audio/dts": false,
		"hdr/hdr10": true, "hdr/hdr10plus": true, "hdr/dv": false, "container/mkv": false, "video/av1": false} {
		if p.Plays(key) != want {
			t.Errorf("%s = %v, want %v", key, p.Plays(key), want)
		}
	}
	if p.MaxRes != 2160 || p.MaxFPS != 60 || p.Empty || p.ResLimit != nil {
		t.Fatalf("%+v", p)
	}
}

func TestIntersectReceiver(t *testing.T) {
	both := []catalogue.Device{ps5(), dev("x", 1080, map[string]string{"video/h264": sup, "audio/dts": pass})}
	if Intersect(both, false).Plays("audio/dts") || !Intersect(both, true).Plays("audio/dts") {
		t.Fatal("pass-through counts only with a receiver")
	}
	if Intersect([]catalogue.Device{dev("y", 1080, map[string]string{"video/h264": pass})}, true).Plays("video/h264") {
		t.Fatal("pass-through is for audio only")
	}
	if !Intersect([]catalogue.Device{dev("y", 1080, map[string]string{"video/h264": sup, "hdr/dv": fb})}, false).Plays("hdr/dv") {
		t.Fatal("fallback counts for HDR")
	}
	if Intersect([]catalogue.Device{dev("y", 1080, map[string]string{"video/h264": sup, "audio/aac": fb})}, false).Plays("audio/aac") {
		t.Fatal("fallback is for HDR only")
	}
}

func TestIntersectLimitsAndWarnings(t *testing.T) {
	hd := dev("hd", 1080, map[string]string{"video/h264": sup, "audio/aac": sup, "audio/ac3": sup, "audio/eac3": sup})
	p := Intersect([]catalogue.Device{ps5(), atv(), hd}, false)
	if p.MaxRes != 1080 || len(p.ResLimit) != 1 || p.ResLimit[0] != "hd" {
		t.Fatalf("limits %+v", p)
	}
	order, by := p.LimitingDevices()
	if len(order) != 1 || order[0] != "hd" || by["hd"][0] != "video/h265" {
		t.Fatalf("limiting %v %v", order, by)
	}
	var texts []string
	for _, w := range p.Warnings {
		if w.Code != abi.WarnLimitingDevice {
			t.Errorf("code %s", w.Code)
		}
		texts = append(texts, w.Text)
	}
	if len(texts) != 1 || !strings.Contains(texts[0], "Device hd stops at 1080p and can't play HEVC") {
		t.Fatalf("%v", texts)
	}
	if o, _ := Intersect([]catalogue.Device{ps5()}, false).LimitingDevices(); o != nil {
		t.Error("one device limits nothing")
	}
}

func TestIntersectEmpty(t *testing.T) {
	a := dev("a", 1080, map[string]string{"video/h264": sup})
	b := dev("b", 1080, map[string]string{"video/av1": sup})
	p := Intersect([]catalogue.Device{a, b}, false)
	if !p.Empty || len(p.Warnings) != 1 || p.Warnings[0].Code != abi.WarnEmptyIntersection || !strings.Contains(p.Warnings[0].Text, "Device a and Device b") {
		t.Fatalf("%+v", p)
	}
	noRes := dev("c", 0, map[string]string{"video/h264": sup})
	if !Intersect([]catalogue.Device{noRes}, false).Empty {
		t.Fatal("no known resolution means nothing to play")
	}
	if !Intersect(nil, false).Empty {
		t.Fatal("no devices")
	}
	if joinAnd(nil) != "" || joinAnd([]string{"a", "b", "c"}) != "a, b and c" {
		t.Error("joinAnd")
	}
}

// One warning names what each device blocks; no device is called "the only one".
func TestLimitingWarningNamesWhatEachDeviceBlocks(t *testing.T) {
	p := Intersect([]catalogue.Device{ps5(), atv()}, false)
	if len(p.Warnings) != 1 {
		t.Fatalf("%+v", p.Warnings)
	}
	w := p.Warnings[0]
	for _, want := range []string{"Device ps5 can't play", "Dolby Vision without HDR10", "Device atv can't play", "MKV", "own group"} {
		if !strings.Contains(w.Text, want) {
			t.Errorf("%q lacks %q", w.Text, want)
		}
	}
	if strings.Contains(w.Text, "only device") || strings.Contains(w.Text, "keeps more files") {
		t.Errorf("unclear wording: %q", w.Text)
	}
	if len(w.Text) > 500 {
		t.Errorf("too long: %d", len(w.Text))
	}
	if ws := Intersect([]catalogue.Device{ps5()}, false).Warnings; len(ws) != 0 {
		t.Fatalf("one device: nothing to act on: %+v", ws)
	}
}

func TestLongBlockListsAreShortened(t *testing.T) {
	rich := dev("rich", 2160, map[string]string{"video/h264": sup, "video/h265": sup, "video/av1": sup, "video/vp9": sup, "video/vc1": sup, "video/mpeg2": sup, "audio/aac": sup})
	poor := dev("poor", 2160, map[string]string{"video/h264": sup, "audio/aac": sup})
	w := Intersect([]catalogue.Device{rich, poor}, false).Warnings[0].Text
	if !strings.Contains(w, "and 1 more") {
		t.Fatalf("%q", w)
	}
}

func TestLimitClauseWording(t *testing.T) {
	big := dev("big", 2160, map[string]string{"video/h264": sup, "video/h265": sup, "audio/aac": sup})
	hd := dev("hd", 1080, map[string]string{"video/h264": sup, "video/h265": sup, "audio/aac": sup})
	noHEVC := dev("old", 2160, map[string]string{"video/h264": sup, "audio/aac": sup})
	w := Intersect([]catalogue.Device{hd, big}, false).Warnings
	if len(w) != 1 || w[0].Text != "One device holds this group back: Device hd stops at 1080p. Give a device its own group to keep those files for the others." {
		t.Fatalf("resolution only: %+v", w)
	}
	w = Intersect([]catalogue.Device{hd, noHEVC, big}, false).Warnings
	if len(w) != 1 || !strings.HasPrefix(w[0].Text, "Some devices hold this group back: Device hd stops at 1080p; Device old can't play HEVC.") {
		t.Fatalf("device order: %+v", w)
	}
	four := dev("four", 2160, map[string]string{"video/h264": sup, "video/h265": sup, "video/av1": sup, "video/vp9": sup, "video/vc1": sup, "audio/aac": sup})
	plain := dev("plain", 2160, map[string]string{"video/h264": sup, "audio/aac": sup})
	if w = Intersect([]catalogue.Device{four, plain}, false).Warnings; strings.Contains(w[0].Text, "more") || !strings.Contains(w[0].Text, "HEVC, AV1, VP9 and VC-1") {
		t.Fatalf("four values are all named: %q", w[0].Text)
	}
}
