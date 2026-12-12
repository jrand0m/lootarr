// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package generator turns device groups and size tiers into a declaration of
// custom formats and quality profiles. Everything here is pure: the same
// catalogue, tiers, settings and host model give the same declaration.
package generator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Playable is what every device of a group plays directly.
type Playable struct {
	// Values maps "dimension/value" to whether every device plays it.
	Values map[string]bool
	// Missing maps a value nobody-in-common plays to the devices lacking it.
	Missing map[string][]string
	MaxRes  int
	MaxFPS  int // 0 when a device does not say
	// ResLimit lists the devices with the lowest maximum resolution when
	// they are fewer than all devices.
	ResLimit []string
	Devices  []catalogue.Device
	Receiver bool
	Warnings []abi.Warning
	// Empty means the devices share no video format or no resolution.
	Empty bool
	// Chain is set when a screen, app or sound system takes part.
	Chain *Chained
}

// Plays reports whether a vocabulary value is playable ("audio/eac3").
func (p Playable) Plays(key string) bool { return p.Values[key] }

// ok reports whether one device plays a value directly.
func ok(dim string, r catalogue.Row, receiver bool) bool {
	switch r.State {
	case catalogue.Supported:
		return true
	case catalogue.Fallback:
		return dim == "hdr"
	case catalogue.Passthrough:
		return dim == "audio" && receiver
	}
	return false
}

// Intersect computes what every device plays: a value counts when all of
// them play it (fallback for HDR, pass-through for audio with a receiver);
// unknown counts as unsupported; ordered limits take the minimum.
func Intersect(devices []catalogue.Device, receiver bool) Playable {
	p := Playable{Values: map[string]bool{}, Missing: map[string][]string{}, Devices: devices, Receiver: receiver}
	for dim, vals := range catalogue.Vocabulary {
		for _, v := range vals {
			key := dim + "/" + v
			var lacking []string
			for _, d := range devices {
				if !ok(dim, d.Rows[key], receiver) {
					lacking = append(lacking, d.ID)
				}
			}
			p.Values[key] = len(devices) > 0 && len(lacking) == 0
			if len(lacking) > 0 {
				p.Missing[key] = lacking
			}
		}
	}
	// HDR10+ is dynamic metadata over an HDR10 picture: whoever plays HDR10
	// plays an HDR10+ file.
	if p.Values["hdr/hdr10"] {
		p.Values["hdr/hdr10plus"] = true
		delete(p.Missing, "hdr/hdr10plus")
	}
	p.limits()
	p.Empty = p.MaxRes == 0 || !slices.ContainsFunc(catalogue.Vocabulary["video"], func(v string) bool { return p.Values["video/"+v] })
	p.Warnings = p.warnings()
	return p
}

func (p *Playable) limits() {
	if len(p.Devices) == 0 {
		return
	}
	minRes, minFPS := p.Devices[0].Rows[catalogue.DimResolution].Value, p.Devices[0].Rows[catalogue.DimFramerate].Value
	for _, d := range p.Devices {
		minRes = min(minRes, d.Rows[catalogue.DimResolution].Value)
		minFPS = min(minFPS, d.Rows[catalogue.DimFramerate].Value)
	}
	p.MaxRes, p.MaxFPS = minRes, minFPS
	for _, d := range p.Devices {
		if d.Rows[catalogue.DimResolution].Value == minRes {
			p.ResLimit = append(p.ResLimit, d.ID)
		}
	}
	if len(p.ResLimit) == len(p.Devices) {
		p.ResLimit = nil
	}
}

func (p Playable) label(id string) string {
	for _, d := range p.Devices {
		if d.ID == id {
			return d.Label
		}
	}
	return id
}

func (p Playable) labels(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = p.label(id)
	}
	return joinAnd(out)
}

// joinAnd joins words as "a, b and c".
func joinAnd(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// LimitingDevices maps each device that alone removes something every other
// device plays to the values it removes, in vocabulary order.
func (p Playable) LimitingDevices() ([]string, map[string][]string) {
	if len(p.Devices) < 2 {
		return nil, nil
	}
	out := map[string][]string{}
	var order []string
	for _, key := range VocabularyKeys() {
		lacking := p.Missing[key]
		if len(lacking) != 1 {
			continue
		}
		if _, seen := out[lacking[0]]; !seen {
			order = append(order, lacking[0])
		}
		out[lacking[0]] = append(out[lacking[0]], key)
	}
	slices.SortStableFunc(order, func(a, b string) int { return p.index(a) - p.index(b) })
	return order, out
}

func (p Playable) index(id string) int {
	return slices.IndexFunc(p.Devices, func(d catalogue.Device) bool { return d.ID == id })
}

// VocabularyKeys lists the state rows in a fixed display order.
func VocabularyKeys() []string {
	var out []string
	for _, dim := range []string{"video", "hdr", "audio", "container", "subtitle"} {
		for _, v := range catalogue.Vocabulary[dim] {
			out = append(out, dim+"/"+v)
		}
	}
	return out
}

// maxNamed bounds how many values one device's clause names.
const maxNamed = 4

func (p Playable) warnings() []abi.Warning {
	if p.Empty {
		ids := make([]string, len(p.Devices))
		for i, d := range p.Devices {
			ids[i] = d.ID
		}
		return []abi.Warning{{Code: abi.WarnEmptyIntersection,
			Text: fmt.Sprintf("These devices have nothing in common to play: put %s in separate groups.", p.labels(ids))}}
	}
	clauses := p.limitClauses()
	if len(clauses) == 0 {
		return nil
	}
	lead := "One device holds this group back: "
	if len(clauses) > 1 {
		lead = "Some devices hold this group back: "
	}
	return []abi.Warning{{Code: abi.WarnLimitingDevice,
		Text: lead + strings.Join(clauses, "; ") + ". Give a device its own group to keep those files for the others."}}
}

// limitClauses say, per device that alone holds the group back, what it
// stops at and cannot play ("PlayStation 5 can't play HEVC and DTS").
func (p Playable) limitClauses() []string {
	order, by := p.LimitingDevices()
	res := map[string]bool{}
	if len(p.ResLimit) == 1 {
		res[p.ResLimit[0]] = true
		if _, listed := by[p.ResLimit[0]]; !listed {
			order = append(order, p.ResLimit[0])
			slices.SortStableFunc(order, func(a, b string) int { return p.index(a) - p.index(b) })
		}
	}
	var out []string
	for _, id := range order {
		var parts []string
		if res[id] {
			parts = append(parts, fmt.Sprintf("stops at %dp", p.MaxRes))
		}
		if names := namedValues(by[id]); names != "" {
			parts = append(parts, "can't play "+names)
		}
		out = append(out, p.label(id)+" "+strings.Join(parts, " and "))
	}
	return out
}

// namedValues names up to maxNamed values and counts the rest.
func namedValues(keys []string) string {
	names := make([]string, 0, len(keys))
	for _, k := range keys[:min(len(keys), maxNamed)] {
		names = append(names, label(k))
	}
	if extra := len(keys) - maxNamed; extra > 0 {
		names = append(names, fmt.Sprintf("%d more", extra))
	}
	return joinAnd(names)
}
