package generator

import (
	"fmt"
	"slices"

	"github.com/jrand0m/corsarr/sdk/go/abi"
)

// hostMap maps a host condition value onto the vocabulary row deciding it;
// a host value missing here (one a newer corsarr added) is never playable.
var hostMap = map[string]map[string]string{
	"codec": {"h264": "video/h264", "h265": "video/h265", "av1": "video/av1", "vp9": "video/vp9", "xvid": "video/xvid",
		"vc1": "video/vc1", "mpeg2": "video/mpeg2"},
	"audio": {"aac": "audio/aac", "ac3": "audio/ac3", "eac3": "audio/eac3", "dts": "audio/dts", "dts-hd": "audio/dts-hd",
		"dts-x": "audio/dts-x", "truehd": "audio/truehd", "flac": "audio/flac", "opus": "audio/opus", "mp3": "audio/mp3", "lpcm": "audio/lpcm"},
	"hdr": {"hdr10": "hdr/hdr10", "hdr10+": "hdr/hdr10plus", "hlg": "hdr/hlg"},
	"container": {"mkv": "container/mkv", "mp4": "container/mp4", "m4v": "container/mp4", "avi": "container/avi",
		"ts": "container/ts", "m2ts": "container/ts", "iso": "container/iso"},
}

// tenBit maps a codec to its 10-bit row.
var tenBit = map[string]string{"h264": "video/h264-10bit", "h265": "video/h265-10bit"}

// split divides a host kind's values into playable and not playable, in
// host order. Kinds without a mapping are left out entirely.
func split(p Playable, host abi.HostModel, kind string) (yes, no []string) {
	for _, v := range host.Conditions[kind] {
		key, mapped := hostMap[kind][v]
		switch {
		case kind == "hdr" && (v == "sdr" || v == "dv"):
			continue // SDR always plays; Dolby Vision has its own format
		case mapped && p.Plays(key):
			yes = append(yes, v)
		default:
			no = append(no, v)
		}
	}
	return yes, no
}

func values(kind string, vals []string) abi.ConditionDecl {
	return abi.ConditionDecl{Kind: kind, Values: vals}
}

// Group format local keys, prefixed with the group ("g1playson").
const (
	KeyPlaysOn = "playson"
	KeyVideo   = "novideo"
	KeyTenBit  = "notenbit"
	KeySound   = "nosound"
	KeyHDR     = "nohdr"
	KeyDV      = "nodv"
	KeyFile    = "nofile"
	KeyDisc    = "nodisc"
	KeyHDRPlus = "hdr"
)

// GroupFormats are a group's formats: the positive "Plays on" format, one
// reject format per dimension built from the complement of the playable set
// (so a title that does not state a value is never rejected for it), and an
// HDR bonus format when the group plays any HDR format.
type GroupFormats struct {
	Formats []abi.FormatDecl
	Reject  []string // local keys of the reject formats
	PlaysOn string
	HDR     string // "" when the group plays no HDR format
}

// Formats builds the formats of group g (1-based) named name.
func Formats(g int, name string, p Playable, host abi.HostModel) GroupFormats {
	key := func(k string) string { return fmt.Sprintf("g%d%s", g, k) }
	var out GroupFormats
	add := func(k, title string, reject bool, conds ...abi.ConditionDecl) {
		out.Formats = append(out.Formats, abi.FormatDecl{Key: key(k), Name: title, Conditions: conds})
		if reject {
			out.Reject = append(out.Reject, key(k))
		}
	}
	codecs, noCodecs := split(p, host, "codec")
	audio, noAudio := split(p, host, "audio")
	playsOn := []abi.ConditionDecl{values("codec", codecs)}
	if len(audio) > 0 {
		playsOn = append(playsOn, values("audio", audio))
	}
	add(KeyPlaysOn, "Plays on "+name, false, playsOn...)
	out.PlaysOn = key(KeyPlaysOn)
	wont := "Won't play on " + name + ": "
	if len(noCodecs) > 0 {
		add(KeyVideo, wont+"video", true, values("codec", noCodecs))
	}
	if tb := tenBitCodecs(p, codecs); len(tb) > 0 && slices.Contains(host.Conditions["bitdepth"], "10") {
		c := values("codec", tb)
		c.Required = true
		depth := values("bitdepth", hostSubset(host, "bitdepth", "10", "12"))
		depth.Required = true
		add(KeyTenBit, wont+"10-bit video", true, c, depth)
	}
	if len(noAudio) > 0 {
		add(KeySound, wont+"sound", true, values("audio", noAudio))
	}
	hdr, noHDR := split(p, host, "hdr")
	if len(noHDR) > 0 {
		add(KeyHDR, wont+"HDR", true, values("hdr", noHDR))
	}
	if !p.Plays("hdr/dv-p5") && slices.Contains(host.Conditions["hdr"], "dv") {
		base := values("hdr", hostSubset(host, "hdr", "hdr10", "hdr10+"))
		base.Negate, base.Required = true, true
		add(KeyDV, wont+"Dolby Vision without HDR10", true, values("hdr", []string{"dv"}), base)
	}
	if _, noFile := split(p, host, "container"); len(noFile) > 0 {
		add(KeyFile, wont+"file type", true, values("container", noFile))
	}
	if disc := hostSubset(host, "source", "remux", "disc"); len(disc) > 0 {
		add(KeyDisc, wont+"discs and remuxes", true, values("source", disc))
	}
	if p.Plays("hdr/dv") && slices.Contains(host.Conditions["hdr"], "dv") {
		hdr = append(hdr, "dv")
	}
	if len(hdr) > 0 {
		add(KeyHDRPlus, "HDR on "+name, false, values("hdr", hdr))
		out.HDR = key(KeyHDRPlus)
	}
	return out
}

// tenBitCodecs are the playable codecs whose 10-bit form is not playable.
func tenBitCodecs(p Playable, codecs []string) []string {
	var out []string
	for _, c := range codecs {
		if row, ok := tenBit[c]; ok && !p.Plays(row) {
			out = append(out, c)
		}
	}
	return out
}

// hostSubset keeps the wanted values the host offers, in host order.
func hostSubset(host abi.HostModel, kind string, want ...string) []string {
	var out []string
	for _, v := range host.Conditions[kind] {
		if slices.Contains(want, v) {
			out = append(out, v)
		}
	}
	return out
}
