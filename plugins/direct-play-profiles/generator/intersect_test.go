package generator

import (
	"strings"
	"testing"

	"github.com/jrand0m/corsarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/corsarr/sdk/go/abi"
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
	if !strings.Contains(strings.Join(texts, "|"), "Device hd limits this group to 1080p") {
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
