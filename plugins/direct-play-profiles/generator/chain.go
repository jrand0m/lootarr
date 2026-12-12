// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
)

// Layers are a place's playback chain next to its boxes: the screen it
// shows on, the player app and what plays the sound. A nil layer does not
// limit anything.
type Layers struct {
	Screen *catalogue.Part
	App    *catalogue.Part
	Sound  *catalogue.Part
	// Overrides are the owner's own answers ("container/mkv" → supported,
	// unsupported or penalty); they win over the data.
	Overrides map[string]string
}

// Override states the owner may set for a row.
const (
	OverridePlays   = "supported"
	OverrideNever   = "unsupported"
	OverridePenalty = "penalty"
)

// Chained is what the chain adds to a Playable.
type Chained struct {
	// Penalty marks values that play only after the media server converts
	// them (sound, image subtitles): allowed, but a release without them wins.
	Penalty map[string]bool
	// Remuxed lists containers the media server repackages without converting.
	Remuxed []string
	// ScreenRes is the screen's resolution when it lowered the maximum.
	ScreenRes int
	// ScreenVeto lists HDR values the boxes play but the screen does not show.
	ScreenVeto []string
	// Surround: the sound system plays surround; Prefer lists the surround
	// sound rows to prefer, Atmos whether Dolby Atmos is worth a bonus.
	Surround bool
	Prefer   []string
	Atmos    bool
	SetByYou []string
	Layers   Layers
}

// baseCodec maps an audio row onto the sound-system decode row that plays it.
var baseCodec = map[string]string{"audio/ac3": "ac3", "audio/eac3": "eac3", "audio/eac3-atmos": "eac3", "audio/truehd": "truehd",
	"audio/truehd-atmos": "truehd", "audio/dts": "dts", "audio/dts-hd": "dts-hd", "audio/dts-x": "dts-hd"}

// Chain computes what plays through a whole chain: the boxes' intersection,
// then the screen (resolution and HDR it shows), the sound system (formats
// a box only passes through play when it decodes them), the app (what its
// server repackages plays; what it converts is a penalty), the surround
// preference and the owner's overrides.
func Chain(boxes []catalogue.Device, l Layers) Playable {
	p := Intersect(boxes, false)
	p.Chain = &Chained{Penalty: map[string]bool{}, Layers: l}
	if p.Empty {
		return p
	}
	applyScreen(&p, l.Screen)
	applySound(&p, l.Sound)
	applyApp(&p, l.App)
	preferSurround(&p, l.Sound)
	applyOverrides(&p, l.Overrides)
	p.Empty = !slices.ContainsFunc(catalogue.Vocabulary["video"], func(v string) bool { return p.Values["video/"+v] })
	return p
}

func supports(part *catalogue.Part, key string) bool {
	return part.Rows[key].State == catalogue.Supported
}

// applyScreen caps the resolution at the screen's and drops HDR it does not
// show; HDR10+ shows as HDR10 on an HDR10 screen, profile 5 Dolby Vision
// needs a Dolby Vision screen.
func applyScreen(p *Playable, screen *catalogue.Part) {
	if screen == nil {
		return
	}
	if res := screen.Rows[catalogue.DimDisplayRes].Value; res < p.MaxRes {
		p.MaxRes, p.Chain.ScreenRes = res, res
	}
	shows := func(h string) bool {
		return supports(screen, "display/hdr/"+h) || h == "hdr10plus" && supports(screen, "display/hdr/hdr10")
	}
	for _, h := range []string{"hdr10", "hdr10plus", "dv", "hlg"} {
		veto(p, "hdr/"+h, shows(h))
	}
	veto(p, "hdr/dv-p5", shows("dv"))
}

func veto(p *Playable, key string, shown bool) {
	if !shown && p.Values[key] {
		p.Values[key] = false
		p.Chain.ScreenVeto = append(p.Chain.ScreenVeto, key)
	}
}

// applySound: a sound format every box plays or passes through plays when
// the sound system decodes it.
func applySound(p *Playable, sound *catalogue.Part) {
	if sound == nil {
		return
	}
	for _, v := range catalogue.Vocabulary["audio"] {
		key := "audio/" + v
		base, ok := baseCodec[key]
		if p.Values[key] || !ok || !supports(sound, "sink/decode/"+base) || !reachesSound(p.Devices, key) {
			continue
		}
		p.Values[key] = true
		delete(p.Missing, key)
	}
}

// reachesSound reports whether every box decodes or passes through a sound format.
func reachesSound(boxes []catalogue.Device, key string) bool {
	for _, d := range boxes {
		if s := d.Rows[key].State; s != catalogue.Supported && s != catalogue.Passthrough {
			return false
		}
	}
	return true
}

// applyApp lets the app's server fix what the boxes do not play: a
// repackaged container plays, converted sound and burnt-in subtitles are a
// penalty. It never adds a video format.
func applyApp(p *Playable, app *catalogue.Part) {
	if app == nil {
		return
	}
	for _, dim := range []string{"container", "audio", "subtitle"} {
		for _, v := range catalogue.Vocabulary[dim] {
			key := dim + "/" + v
			if p.Values[key] {
				continue
			}
			switch app.Rows[key].State {
			case catalogue.Supported:
				p.Values[key] = true
			case catalogue.ServerRemux:
				p.Values[key] = true
				p.Chain.Remuxed = append(p.Chain.Remuxed, key)
			case catalogue.ServerAudioConvert, catalogue.BurnIn:
				p.Values[key], p.Chain.Penalty[key] = true, true
			}
		}
	}
}

// preferSurround: with a sound system that plays surround, Dolby Digital
// and Dolby Digital Plus that play without converting are preferred, and
// Dolby Atmos when the sound system plays it.
func preferSurround(p *Playable, sound *catalogue.Part) {
	if sound == nil {
		return
	}
	c := p.Chain
	c.Surround = sound.Rows[catalogue.DimSinkChannel].Value >= 6 || supports(sound, "sink/decode/ac3")
	direct := func(key string) bool { return p.Values[key] && !c.Penalty[key] }
	for _, key := range []string{"audio/ac3", "audio/eac3"} {
		if c.Surround && direct(key) {
			c.Prefer = append(c.Prefer, key)
		}
	}
	c.Atmos = supports(sound, catalogue.DimSinkAtmos) && direct("audio/eac3-atmos")
}

// applyOverrides applies the owner's answers in vocabulary order.
func applyOverrides(p *Playable, o map[string]string) {
	for _, key := range VocabularyKeys() {
		state, ok := o[key]
		if !ok {
			continue
		}
		p.Values[key] = state != OverrideNever
		p.Chain.Penalty[key] = state == OverridePenalty
		if !p.Chain.Penalty[key] {
			delete(p.Chain.Penalty, key)
		}
		p.Chain.SetByYou = append(p.Chain.SetByYou, key)
	}
}

// ParseOverrides reads "row=state" lines (state supported, unsupported or
// penalty); the bad line is returned on failure.
func ParseOverrides(lines []string) (map[string]string, string) {
	out := map[string]string{}
	for _, line := range lines {
		key, state, _ := strings.Cut(strings.TrimSpace(line), "=")
		if !slices.Contains(VocabularyKeys(), key) || !slices.Contains([]string{OverridePlays, OverrideNever, OverridePenalty}, state) {
			return nil, line
		}
		out[key] = state
	}
	return out, ""
}
