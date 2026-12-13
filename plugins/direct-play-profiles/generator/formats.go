// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// hostMap maps a host condition value onto the vocabulary row deciding it;
// a host value missing here (one a newer lootarr added) is never playable.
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
	KeyPlaysOn  = "playson"
	KeyVideo    = "novideo"
	KeyTenBit   = "notenbit"
	KeySound    = "nosound"
	KeyHDR      = "nohdr"
	KeyDV       = "nodv"
	KeyFile     = "nofile"
	KeyDisc     = "nodisc"
	KeyHDRPlus  = "hdr"
	KeyConvert  = "convsound"
	KeySurround = "surround"
	KeyAtmos    = "atmos"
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
	// Chain places only: sound the server converts (a penalty), surround
	// and Dolby Atmos the sound system plays (bonuses); "" when absent.
	Convert, Surround, Atmos string
}

// builder collects one group's formats.
type builder struct {
	g    int
	p    Playable
	host abi.HostModel
	out  GroupFormats
}

func (b *builder) key(k string) string { return fmt.Sprintf("g%d%s", b.g, k) }

func (b *builder) add(k, title string, reject bool, conds ...abi.ConditionDecl) {
	b.out.Formats = append(b.out.Formats, abi.FormatDecl{Key: b.key(k), Name: title, Conditions: conds})
	if reject {
		b.out.Reject = append(b.out.Reject, b.key(k))
	}
}

// Formats builds the formats of group g (1-based) named name.
func Formats(g int, name string, p Playable, host abi.HostModel) GroupFormats {
	b := &builder{g: g, p: p, host: host}
	codecs, noCodecs := split(p, host, "codec")
	b.playsOn(name, codecs)
	wont := "Won't play on " + name + ": "
	b.rejectIf(KeyVideo, wont+"video", "codec", noCodecs)
	b.tenBit(wont, codecs)
	_, noAudio := split(p, host, "audio")
	b.rejectIf(KeySound, wont+"sound", "audio", noAudio)
	hdr, noHDR := split(p, host, "hdr")
	b.rejectIf(KeyHDR, wont+"HDR", "hdr", noHDR)
	b.dolbyVision(wont)
	_, noFile := split(p, host, "container")
	b.rejectIf(KeyFile, wont+"file type", "container", noFile)
	b.rejectIf(KeyDisc, wont+"discs and remuxes", "source", hostSubset(host, "source", "remux", "disc"))
	b.hdrBonus(name, hdr)
	if p.Chain != nil {
		b.chain(name)
	}
	return b.out
}

// chain adds the penalty for converted sound and the surround and Dolby
// Atmos bonuses of a chain place.
func (b *builder) chain(name string) {
	convert, prefer := b.chainAudio()
	if len(convert) > 0 {
		b.add(KeyConvert, "Sound converted for "+name, false, values("audio", convert))
		b.out.Convert = b.key(KeyConvert)
	}
	b.surround(name, prefer)
	b.atmos(name)
}

// chainAudio splits the host's sound values into those the server converts
// and the surround ones to prefer.
func (b *builder) chainAudio() (convert, prefer []string) {
	for _, v := range b.host.Conditions["audio"] {
		key, mapped := hostMap["audio"][v]
		switch {
		case mapped && b.p.Chain.Penalty[key]:
			convert = append(convert, v)
		case mapped && slices.Contains(b.p.Chain.Prefer, key):
			prefer = append(prefer, v)
		}
	}
	return convert, prefer
}

// surround adds the bonus for preferred surround sound with 5.1 or more channels.
func (b *builder) surround(name string, prefer []string) {
	if len(prefer) > 0 {
		sound := values("audio", prefer)
		sound.Required = true
		ch := values("channels", hostSubset(b.host, "channels", "5.1", "6.1", "7.1"))
		ch.Required = true
		b.add(KeySurround, "Surround on "+name, false, sound, ch)
		b.out.Surround = b.key(KeySurround)
	}
}

// atmos adds the Dolby Atmos bonus when the sound system plays it.
func (b *builder) atmos(name string) {
	if b.p.Chain.Atmos && slices.Contains(b.host.Conditions["audio"], "eac3") {
		dd := values("audio", []string{"eac3"})
		dd.Required = true
		b.add(KeyAtmos, "Dolby Atmos on "+name, false, abi.ConditionDecl{Kind: "title", Pattern: `\batmos\b`, Required: true}, dd)
		b.out.Atmos = b.key(KeyAtmos)
	}
}

// playsOn is the positive format: video and sound both playable.
func (b *builder) playsOn(name string, codecs []string) {
	audio, _ := split(b.p, b.host, "audio")
	conds := []abi.ConditionDecl{values("codec", codecs)}
	if len(audio) > 0 {
		conds = append(conds, values("audio", audio))
	}
	b.add(KeyPlaysOn, "Plays on "+name, false, conds...)
	b.out.PlaysOn = b.key(KeyPlaysOn)
}

// rejectIf adds a reject format over the values that do not play, if any.
func (b *builder) rejectIf(k, title, kind string, no []string) {
	if len(no) > 0 {
		b.add(k, title, true, values(kind, no))
	}
}

// tenBit rejects 10-bit releases of codecs that play only in 8-bit.
func (b *builder) tenBit(wont string, codecs []string) {
	tb := tenBitCodecs(b.p, codecs)
	if len(tb) == 0 || !slices.Contains(b.host.Conditions["bitdepth"], "10") {
		return
	}
	c := values("codec", tb)
	c.Required = true
	depth := values("bitdepth", hostSubset(b.host, "bitdepth", "10", "12"))
	depth.Required = true
	b.add(KeyTenBit, wont+"10-bit video", true, c, depth)
}

// dolbyVision rejects Dolby Vision without an HDR10 base when profile 5
// does not play everywhere.
func (b *builder) dolbyVision(wont string) {
	if b.p.Plays("hdr/dv-p5") || !slices.Contains(b.host.Conditions["hdr"], "dv") {
		return
	}
	base := values("hdr", hostSubset(b.host, "hdr", "hdr10", "hdr10+"))
	base.Negate, base.Required = true, true
	b.add(KeyDV, wont+"Dolby Vision without HDR10", true, values("hdr", []string{"dv"}), base)
}

// hdrBonus scores the HDR formats every device plays.
func (b *builder) hdrBonus(name string, hdr []string) {
	if b.p.Plays("hdr/dv") && slices.Contains(b.host.Conditions["hdr"], "dv") {
		hdr = append(hdr, "dv")
	}
	if len(hdr) > 0 {
		b.add(KeyHDRPlus, "HDR on "+name, false, values("hdr", hdr))
		b.out.HDR = b.key(KeyHDRPlus)
	}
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
