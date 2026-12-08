// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestIntersectNoDevicesAndMissing(t *testing.T) {
	if p := Intersect(nil, false); p.Plays("video/h264") || p.MaxRes != 0 {
		t.Fatal("no devices play nothing")
	}
	p := Intersect([]catalogue.Device{ps5(), atv()}, false)
	if _, listed := p.Missing["video/h264"]; listed {
		t.Fatal("a value every device plays is not missing")
	}
}

func TestLimitingDevicesInDeviceOrder(t *testing.T) {
	a := dev("a", 1080, map[string]string{"video/h264": sup, "audio/aac": sup})                                      // lacks hdr10 (later in the list)
	b := dev("b", 1080, map[string]string{"audio/aac": sup, "hdr/hdr10": sup, "video/h265": sup})                    // lacks h264 (earlier)
	c := dev("c", 1080, map[string]string{"video/h264": sup, "video/h265": sup, "audio/aac": sup, "hdr/hdr10": sup}) // plays both
	order, _ := Intersect([]catalogue.Device{a, b, c}, false).LimitingDevices()
	if !slices.Equal(order, []string{"a", "b"}) {
		t.Fatalf("%v", order)
	}
}

func TestNoResolutionWarningWhenDevicesShareTheLimit(t *testing.T) {
	a := dev("a", 1080, map[string]string{"video/h264": sup})
	b := dev("b", 1080, map[string]string{"video/h264": sup})
	for _, w := range Intersect([]catalogue.Device{a, b}, false).Warnings {
		if strings.Contains(w.Text, "stops at") {
			t.Fatal(w.Text)
		}
	}
	four := dev("c", 2160, map[string]string{"video/h264": sup})
	p := Intersect([]catalogue.Device{a, b, four}, false)
	for _, w := range p.Warnings {
		if strings.Contains(w.Text, "stops at") {
			t.Fatal("two devices at the limit: no single limiting device")
		}
	}
}

func TestFormatsWithoutSoundAndWithOneHDR(t *testing.T) {
	d := dev("v", 1080, map[string]string{"video/h264": sup, "hdr/hlg": sup})
	f := byKey(Formats(1, "X", Intersect([]catalogue.Device{d}, false), host(t)))
	if len(f["g1playson"].Conditions) != 1 {
		t.Fatalf("no playable sound: plays on checks video only: %+v", f["g1playson"])
	}
	if got := cond(f["g1hdr"], "hdr").Values; !slices.Equal(got, []string{"hlg"}) {
		t.Fatalf("one HDR format earns the bonus: %v", got)
	}
}

func TestMergeWithTheFirstTier(t *testing.T) {
	hd := Intersect([]catalogue.Device{dev("hd", 1080, map[string]string{"video/h264": sup})}, false)
	profs, warns := TierProfiles(1, "X", hd, Formats(1, "X", hd, host(t)), tiers(t), []string{"high", "ultra"}, host(t))
	if len(profs) != 1 || profs[0].Key != "g1high" || warns[len(warns)-1].Code != abi.WarnTierMerged {
		t.Fatalf("%+v %v", profs, warns)
	}
}

func TestGroupsStartAtOne(t *testing.T) {
	gs, _ := Groups(map[string]any{"g0Devices": []any{"ps5"}, "g0Sizes": []any{"low"}})
	if len(gs) != 0 {
		t.Fatalf("%+v", gs)
	}
}

func TestEmptyGroupHasNoProfileSummary(t *testing.T) {
	d, err := Generate(shipped(t), tiers(t), []Group{{Index: 1, Name: "Browser", Devices: []string{"chrome"}, Sizes: []string{"low"}}}, host(t))
	if err != nil || len(d.Summary) != 0 || len(d.Profiles) != 0 {
		t.Fatalf("%+v %v", d.Summary, err)
	}
}

func TestImageSubtitleNote(t *testing.T) {
	both := dev("s", 1080, map[string]string{"video/h264": sup, "subtitle/pgs": sup, "subtitle/vobsub": sup})
	one := dev("o", 1080, map[string]string{"video/h264": sup, "subtitle/pgs": sup})
	note := func(d catalogue.Device) bool {
		s := checkSection(Group{Name: "G"}, Intersect([]catalogue.Device{d}, false))
		return strings.Contains(strings.Join(s.Lines, "|"), "Image subtitles")
	}
	if note(both) || !note(one) {
		t.Fatal("the note shows only when an image subtitle format does not play")
	}
	vob := dev("v", 1080, map[string]string{"video/h264": sup, "subtitle/vobsub": sup})
	if !note(vob) {
		t.Fatal("PGS missing")
	}
}

func TestExplainDataDates(t *testing.T) {
	cat := catalogue.Catalogue{Version: "v", Sources: []catalogue.Source{{ID: "old", Checked: "2020-01-01"}, {ID: "new", Checked: "2026-01-01"}}}
	d := dev("x", 1080, nil)
	d.Rows = map[string]catalogue.Row{"video/h264": {State: sup, Source: "new"}}
	d.Rows["audio/aac"] = catalogue.Row{State: catalogue.Unknown, Source: "old"} // unknown rows do not count
	idx := map[string]catalogue.Device{"x": d}
	s := explainData(cat, []Group{{Devices: []string{"x"}}}, idx)
	if len(s.Lines) != 2 || !strings.Contains(s.Lines[1], "between 2026-01-01 and 2026-01-01") {
		t.Fatalf("%v", s.Lines)
	}
	d.Rows["audio/aac"] = catalogue.Row{State: sup, Source: "old"}
	s = explainData(cat, []Group{{Devices: []string{"x"}}}, map[string]catalogue.Device{"x": d})
	if !strings.Contains(s.Lines[1], "between 2020-01-01 and 2026-01-01") {
		t.Fatalf("%v", s.Lines)
	}
	if s := explainData(cat, nil, idx); len(s.Lines) != 1 {
		t.Fatalf("no devices, no dates: %v", s.Lines)
	}
	if !slices.Equal(capList([]int{1, 2, 3}, 2), []int{1, 2}) || len(capList([]int{1}, 2)) != 1 {
		t.Error("capList")
	}
}

func TestResolutionLimitLine(t *testing.T) {
	hd := dev("hd", 1080, map[string]string{"video/h264": sup})
	four := dev("uhd", 2160, map[string]string{"video/h264": sup})
	has := func(devs ...catalogue.Device) bool {
		return strings.Contains(strings.Join(limitLines(Intersect(devs, false)), "|"), "up to 1080p")
	}
	if !has(hd, four) {
		t.Fatal("the one 1080p device is named")
	}
	if has(hd, hd, four) || has(four, four) {
		t.Fatal("no single limiting device, no line")
	}
}
