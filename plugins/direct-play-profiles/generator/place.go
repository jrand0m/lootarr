// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Choices a place's screen, app and sound fields take besides a part id.
const (
	Unset  = "unset"  // the layer is not part of the place
	Manual = "manual" // the owner enters the screen or sound system by hand
)

// Upgrade policies.
const (
	UpgradeGoodEnough    = "goodEnough"    // up to a playable top resolution, then stop
	UpgradeKeepImproving = "keepImproving" // also chase the preferred sound
	UpgradeNever         = "never"
)

// Setting keys of place n beyond name, devices, sizes and receiver.
func ScreenKey(n int) string        { return fmt.Sprintf("g%dScreen", n) }
func ScreenResKey(n int) string     { return fmt.Sprintf("g%dScreenRes", n) }
func ScreenHDRKey(n int) string     { return fmt.Sprintf("g%dScreenHdr", n) }
func AppKey(n int) string           { return fmt.Sprintf("g%dApp", n) }
func SoundKey(n int) string         { return fmt.Sprintf("g%dSound", n) }
func SoundChannelsKey(n int) string { return fmt.Sprintf("g%dSoundChannels", n) }
func SoundDecodeKey(n int) string   { return fmt.Sprintf("g%dSoundDecode", n) }
func MovieGBKey(n int) string       { return fmt.Sprintf("g%dMovieGB", n) }
func EpisodeGBKey(n int) string     { return fmt.Sprintf("g%dEpisodeGB", n) }
func UpgradesKey(n int) string      { return fmt.Sprintf("g%dUpgrades", n) }
func OverridesKey(n int) string     { return fmt.Sprintf("g%dOverrides", n) }

// ScreenResOptions and ChannelOptions are the manual choices (option
// values are identifiers); DecodeOptions maps the manual sound formats onto
// sound-system rows ("atmos" stands for itself).
var (
	ScreenResOptions = map[string]int{"p720": 720, "p1080": 1080, "p1440": 1440, "p2160": 2160}
	ChannelOptions   = map[string]int{"stereo": 2, "surround51": 6, "surround71": 8}
	DecodeOptions    = map[string]string{"ac3": "ac3", "eac3": "eac3", "atmos": "atmos", "truehd": "truehd", "dts": "dts", "dtsHd": "dts-hd"}
)

func decodeRows(values []string) []string {
	var out []string
	for _, v := range values {
		if row, ok := DecodeOptions[v]; ok {
			out = append(out, row)
		}
	}
	return out
}

// ChainSettings is what a place says beyond its devices.
type ChainSettings struct {
	Screen, App, Sound string
	ScreenRes          int
	ScreenHDR          []string
	SoundChannels      int
	SoundDecode        []string // sink decode rows, plus "atmos"
	MovieGB, EpisodeGB float64
	Upgrades           string
	Overrides          map[string]string
}

// chained reports whether a screen, app or sound system takes part.
func (c ChainSettings) chained() bool {
	return slices.ContainsFunc([]string{c.Screen, c.App, c.Sound}, func(v string) bool { return v != "" && v != Unset })
}

func str(settings map[string]any, key string) string { s, _ := settings[key].(string); return s }

func num(settings map[string]any, key string) float64 {
	switch v := settings[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// readChain reads place n's chain settings; bad overrides are a field error.
func readChain(settings map[string]any, n int) (ChainSettings, error) {
	c := ChainSettings{Screen: str(settings, ScreenKey(n)), App: str(settings, AppKey(n)), Sound: str(settings, SoundKey(n)),
		ScreenRes: ScreenResOptions[str(settings, ScreenResKey(n))], ScreenHDR: listOf(settings[ScreenHDRKey(n)]),
		SoundChannels: ChannelOptions[str(settings, SoundChannelsKey(n))], SoundDecode: decodeRows(listOf(settings[SoundDecodeKey(n)])),
		MovieGB: num(settings, MovieGBKey(n)), EpisodeGB: num(settings, EpisodeGBKey(n)), Upgrades: str(settings, UpgradesKey(n))}
	o, bad := ParseOverrides(listOf(settings[OverridesKey(n)]))
	if bad != "" {
		return c, FieldError{Field: OverridesKey(n), Msg: fmt.Sprintf("%q is not row=supported, row=unsupported or row=penalty", bad)}
	}
	c.Overrides = o
	return c, nil
}

// layers resolves place g's screen, app and sound system.
func layers(cat catalogue.Catalogue, g Group) (Layers, error) {
	l := Layers{Overrides: g.Chain.Overrides}
	var err error
	if l.Screen, err = layer(cat, catalogue.RoleScreen, g.Chain.Screen, ScreenKey(g.Index), manualScreen(g.Chain)); err != nil {
		return l, err
	}
	if l.App, err = layer(cat, catalogue.RoleApp, g.Chain.App, AppKey(g.Index), nil); err != nil {
		return l, err
	}
	l.Sound, err = layer(cat, catalogue.RoleSound, g.Chain.Sound, SoundKey(g.Index), manualSound(g.Chain))
	return l, err
}

func layer(cat catalogue.Catalogue, role, id, field string, manual *catalogue.Part) (*catalogue.Part, error) {
	switch {
	case id == "" || id == Unset:
		return nil, nil
	case id == Manual && manual != nil:
		return manual, nil
	}
	p, ok := cat.Part(role, id)
	if !ok {
		return nil, FieldError{Field: field, Msg: fmt.Sprintf("%q is not a known %s", id, role)}
	}
	return &p, nil
}

func state(on bool) catalogue.Row {
	return catalogue.Row{State: map[bool]string{true: catalogue.Supported, false: catalogue.Unsupported}[on], Source: catalogue.GenericSource}
}

// manualScreen is the screen the owner entered (1080p, no HDR when unsaid).
func manualScreen(c ChainSettings) *catalogue.Part {
	rows := map[string]catalogue.Row{catalogue.DimDisplayRes: {Value: cmpOr(c.ScreenRes, 1080), Source: catalogue.GenericSource}}
	for _, h := range catalogue.ScreenHDR {
		rows["display/hdr/"+h] = state(slices.Contains(c.ScreenHDR, h))
	}
	return &catalogue.Part{ID: Manual, Label: "your screen", Status: catalogue.Active, Rows: rows}
}

// manualSound is the sound system the owner entered (stereo when unsaid).
func manualSound(c ChainSettings) *catalogue.Part {
	rows := map[string]catalogue.Row{catalogue.DimSinkChannel: {Value: cmpOr(c.SoundChannels, 2), Source: catalogue.GenericSource},
		catalogue.DimSinkAtmos: state(slices.Contains(c.SoundDecode, "atmos"))}
	for _, d := range catalogue.SinkDecode {
		rows["sink/decode/"+d] = state(slices.Contains(c.SoundDecode, d))
	}
	return &catalogue.Part{ID: Manual, Label: "your sound system", Status: catalogue.Active, Rows: rows}
}

func cmpOr(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// Scores of the chain formats.
const (
	ScorePenalty = -50
	ScorePrefer  = 25
)

// Default runtimes a GB ceiling is spread over to cap the MB per minute.
const (
	movieMinutes   = 120
	episodeMinutes = 45
)

// shape applies a place's size ceilings, upgrade policy and chain scores to
// its tier profiles.
func shape(profs []abi.ProfileDecl, c ChainSettings, gf GroupFormats) []abi.ProfileDecl {
	for i := range profs {
		p := &profs[i]
		p.Upgrades = c.Upgrades != UpgradeNever
		if c.MovieGB > 0 || c.EpisodeGB > 0 {
			p.Ceilings = &abi.CeilingsDecl{Movie: c.MovieGB, Episode: c.EpisodeGB}
			capSizes(p.Sizes, perMinuteCap(c))
		}
		p.Scores = append(p.Scores, chainScores(gf)...)
		if c.Upgrades == UpgradeKeepImproving {
			p.CutoffScore += ScorePrefer * len(slices.DeleteFunc([]string{gf.Surround, gf.Atmos}, func(s string) bool { return s == "" }))
		}
	}
	return profs
}

func chainScores(gf GroupFormats) []abi.ScoreDecl {
	var out []abi.ScoreDecl
	for _, s := range []abi.ScoreDecl{{Format: gf.Convert, Score: ScorePenalty}, {Format: gf.Surround, Score: ScorePrefer}, {Format: gf.Atmos, Score: ScorePrefer}} {
		if s.Format != "" {
			out = append(out, s)
		}
	}
	return out
}

// perMinuteCap is the MB per minute a ceiling allows over the default
// runtime; the lower of movie and episode, since a profile serves both.
func perMinuteCap(c ChainSettings) float64 {
	limit := math.Inf(1)
	if c.MovieGB > 0 {
		limit = c.MovieGB * 1000 / movieMinutes
	}
	if c.EpisodeGB > 0 {
		limit = min(limit, c.EpisodeGB*1000/episodeMinutes)
	}
	return math.Floor(limit*10) / 10
}

// capSizes keeps every size limit under the cap: max at most the cap,
// preferred at most the max, min below the max.
func capSizes(sizes []abi.SizeDecl, limit float64) {
	for i := range sizes {
		s := &sizes[i]
		if s.Max <= limit {
			continue
		}
		s.Max = limit
		s.Preferred = min(s.Preferred, limit)
		if s.Min >= limit {
			s.Min = math.Floor(limit*5) / 10
		}
	}
}

// chainLines are the plain consequences of a place's chain, each naming
// the layer that causes it.
func chainLines(g Group, p Playable, boxMax int) []string {
	c := p.Chain
	var out []string
	if c.ScreenRes > 0 && boxMax > c.ScreenRes {
		out = append(out, fmt.Sprintf("%s releases are skipped: your screen shows up to %dp", resName(boxMax), c.ScreenRes))
	}
	if len(c.ScreenVeto) > 0 {
		out = append(out, hdrLine(p))
	}
	out = append(out, soundLines(p)...)
	if len(c.Remuxed) > 0 && c.Layers.App != nil {
		out = append(out, fmt.Sprintf("%s files play after %s repackages them on your server; nothing is converted", joinAnd(labelsOf(c.Remuxed)), c.Layers.App.Label))
	}
	out = append(out, sizeLine(g.Chain)...)
	return append(out, upgradeLine(g.Chain))
}

func resName(res int) string {
	if res >= 2160 {
		return "4K"
	}
	return fmt.Sprintf("%dp", res)
}

func hdrLine(p Playable) string {
	if !slices.ContainsFunc([]string{"hdr10", "hdr10plus", "dv", "dv-p5", "hlg"}, func(h string) bool { return p.Plays("hdr/" + h) }) {
		return "HDR and Dolby Vision releases are skipped: your screen shows SDR only"
	}
	return joinAnd(labelsOf(p.Chain.ScreenVeto)) + " releases are skipped: your screen does not show them"
}

func soundLines(p Playable) []string {
	c := p.Chain
	var out []string
	if s := c.Layers.Sound; s != nil {
		switch {
		case c.Surround && c.Atmos:
			out = append(out, "Surround and Dolby Atmos play through "+s.Label)
		case c.Surround:
			out = append(out, "Surround plays through "+s.Label)
		default:
			out = append(out, "Sound plays in stereo through "+s.Label+"; surround releases still play")
		}
	}
	var converted []string
	for _, key := range VocabularyKeys() {
		if c.Penalty[key] && strings.HasPrefix(key, "audio/") && !strings.HasSuffix(key, "-atmos") {
			converted = append(converted, key)
		}
	}
	if len(converted) > 0 && c.Layers.App != nil {
		line := fmt.Sprintf("%s play after %s converts the sound", joinAnd(labelsOf(converted[:min(len(converted), 4)])), c.Layers.App.Label)
		if len(c.Prefer) > 0 {
			line += "; releases with " + label(c.Prefer[0]) + " are preferred"
		}
		out = append(out, line)
	}
	return out
}

func labelsOf(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = label(k)
	}
	return out
}

func sizeLine(c ChainSettings) []string {
	var parts []string
	if c.MovieGB > 0 {
		parts = append(parts, fmt.Sprintf("%g GB per movie (about %g GB per hour)", c.MovieGB, math.Round(c.MovieGB*60/movieMinutes*10)/10))
	}
	if c.EpisodeGB > 0 {
		parts = append(parts, fmt.Sprintf("%g GB per episode", c.EpisodeGB))
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{"At most " + strings.Join(parts, " and ")}
}

func upgradeLine(c ChainSettings) string {
	switch c.Upgrades {
	case UpgradeNever:
		return "Upgrades: never; the first file that fits stays"
	case UpgradeKeepImproving:
		return "Upgrades: keep improving within your limits, up to the preferred sound"
	}
	return "Upgrades: until good enough: one file at the top quality that plays directly, then stop"
}

// chainExplain lists the chain and the owner's own answers.
func chainExplain(g Group, p Playable) abi.Section {
	l := p.Chain.Layers
	s := abi.Section{Title: g.Name + ": playback chain"}
	for _, part := range []struct {
		what string
		p    *catalogue.Part
	}{{"Screen", l.Screen}, {"Player app", l.App}, {"Sound", l.Sound}} {
		if part.p != nil {
			s.Lines = append(s.Lines, part.what+": "+part.p.Label)
		}
	}
	for _, key := range p.Chain.SetByYou {
		s.Lines = append(s.Lines, fmt.Sprintf("%s: %s (set by you)", label(key), l.Overrides[key]))
	}
	return s
}
