// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Scores of the generated profiles.
const (
	ScorePlaysOn = 100
	ScoreHDR     = 50
)

// tierSources are the ladder sources a tier allows: web and Blu-ray encodes.
var tierSources = []string{"webrip", "webdl", "bluray"}

// capped is a tier after capping at the group's maximum resolution.
type capped struct {
	tier        catalogue.Tier
	resolutions []int
	wasCapped   bool
}

// capTiers caps each selected tier (in table order) at maxRes; a capped
// tier that allows exactly what an earlier one allows is merged into it.
func capTiers(all []catalogue.Tier, selected []string, maxRes int) ([]capped, []abi.Warning) {
	var out []capped
	var warns []abi.Warning
	for _, t := range all {
		if !slices.Contains(selected, t.ID) {
			continue
		}
		c := capped{tier: t}
		for _, r := range t.Resolutions {
			if r <= maxRes {
				c.resolutions = append(c.resolutions, r)
			}
		}
		if len(c.resolutions) == 0 {
			c.resolutions = []int{maxRes}
		}
		c.wasCapped = !slices.Equal(c.resolutions, t.Resolutions)
		if c.wasCapped {
			warns = append(warns, abi.Warning{Code: abi.WarnTierCapped,
				Text: fmt.Sprintf("%s is limited to %dp on these devices.", t.Label, c.resolutions[len(c.resolutions)-1])})
		}
		if i := slices.IndexFunc(out, func(o capped) bool { return slices.Equal(o.resolutions, c.resolutions) }); i >= 0 && c.wasCapped {
			warns = append(warns, abi.Warning{Code: abi.WarnTierMerged,
				Text: fmt.Sprintf("%s would be the same as %s on these devices, so only %s is created.", t.Label, out[i].tier.Label, out[i].tier.Label)})
			continue
		}
		out = append(out, c)
	}
	return out, warns
}

// qualityGroup is one resolution's equal-rank group of web and Blu-ray
// qualities from the host ladder.
func qualityGroup(host abi.HostModel, res int) abi.GroupDecl {
	g := abi.GroupDecl{Name: fmt.Sprintf("%dp WEB/Bluray", res)}
	for _, q := range host.Qualities {
		if q.Resolution == res && slices.Contains(tierSources, q.Source) {
			g.Qualities = append(g.Qualities, q.ID)
		}
	}
	return g
}

// TierProfiles builds one profile per selected tier for group g.
func TierProfiles(g int, name string, p Playable, gf GroupFormats, tiers []catalogue.Tier, selected []string, host abi.HostModel) ([]abi.ProfileDecl, []abi.Warning) {
	list, warns := capTiers(tiers, selected, p.MaxRes)
	var out []abi.ProfileDecl
	for _, c := range list {
		prof, missing := tierProfile(g, name, c, host)
		warns = append(warns, missing...)
		if len(prof.Groups) == 0 {
			continue
		}
		var bonus int
		prof.Scores, bonus = scores(c, gf)
		prof.CutoffScore += bonus
		out = append(out, prof)
	}
	return out, warns
}

// tierProfile is a tier's profile without scores: one group per allowed
// resolution with its size limits, cutoff at the top group.
func tierProfile(g int, name string, c capped, host abi.HostModel) (abi.ProfileDecl, []abi.Warning) {
	prof := abi.ProfileDecl{Key: fmt.Sprintf("g%d%s", g, c.tier.ID), Name: c.tier.Label + " · " + name,
		Kinds: []string{"tv", "movie"}, Upgrades: true, Step: 1, CutoffScore: ScorePlaysOn}
	var warns []abi.Warning
	for _, res := range c.resolutions {
		grp := qualityGroup(host, res)
		if len(grp.Qualities) == 0 {
			warns = append(warns, abi.Warning{Code: abi.WarnQualityMissing,
				Text: fmt.Sprintf("This lootarr has no %dp web or Blu-ray qualities; %s leaves %dp out.", res, c.tier.Label, res)})
			continue
		}
		prof.Groups = append(prof.Groups, grp)
		size := tierSize(c.tier, res)
		for _, q := range grp.Qualities {
			prof.Sizes = append(prof.Sizes, abi.SizeDecl{Quality: q, Min: size[0], Preferred: size[1], Max: size[2]})
		}
	}
	if len(prof.Groups) > 0 {
		prof.Cutoff = prof.Groups[len(prof.Groups)-1].Name
	}
	return prof, warns
}

// tierSize is a tier's limits for a resolution; capped below every listed
// resolution it takes the lowest one's.
func tierSize(t catalogue.Tier, res int) [3]float64 {
	if size, ok := t.Size(res); ok {
		return size
	}
	size, _ := t.Size(t.Resolutions[0])
	return size
}

// scores: Plays on, the HDR bonus for an uncapped HDR-preferring tier, and
// every reject format.
// The second result is the HDR bonus the cutoff then requires.
func scores(c capped, gf GroupFormats) ([]abi.ScoreDecl, int) {
	out := []abi.ScoreDecl{{Format: gf.PlaysOn, Score: ScorePlaysOn}}
	bonus := 0
	if c.tier.PreferHDR && gf.HDR != "" && !c.wasCapped {
		out = append(out, abi.ScoreDecl{Format: gf.HDR, Score: ScoreHDR})
		bonus = ScoreHDR
	}
	for _, r := range gf.Reject {
		out = append(out, abi.ScoreDecl{Format: r, Reject: true})
	}
	return out, bonus
}
