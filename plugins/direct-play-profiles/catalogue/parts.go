// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"fmt"
	"slices"
	"strings"
)

// The other links of a playback chain, next to the boxes (devices).
const (
	RoleScreen = "screen" // a TV, monitor or projector: what it shows
	RoleApp    = "app"    // the player app on the box and what its server converts
	RoleSound  = "sound"  // what plays the sound: TV speakers, HomePods, a soundbar or receiver
)

// States only an app row takes.
const (
	ServerRemux        = "serverRemux"        // container: the media server repackages the file, nothing is converted
	ServerAudioConvert = "serverAudioConvert" // audio: the media server converts the sound only
	BurnIn             = "burnIn"             // subtitle: the media server draws it into the picture
)

// GenericSource marks a row defined by a capability preset itself ("1080p
// TV, no HDR"); only screens and sound systems may use it.
const GenericSource = "generic"

// Row keys of screens and sound systems.
const (
	DimDisplayRes  = "display/resolution"
	DimSinkChannel = "sink/pcm-channels"
	DimSinkAtmos   = "sink/atmos"
)

// ScreenHDR and SinkDecode list the state rows of screens and sound systems.
var (
	ScreenHDR  = []string{"hdr10", "hdr10plus", "dv", "hlg"}
	SinkDecode = []string{"ac3", "eac3", "truehd", "dts", "dts-hd"}
)

// Part is a screen, an app or a sound system.
type Part struct {
	ID     string         `json:"id"`
	Label  string         `json:"label"`
	Text   string         `json:"text,omitempty"`
	Status string         `json:"status"`
	Rows   map[string]Row `json:"rows"`
}

// role describes what rows a part of a role must or may have.
type role struct {
	required []string            // every one must be present
	optional map[string][]string // dimension → allowed states, rows may be left out
	states   []string            // states of the required state rows
	values   map[string][]int    // allowed values of the required value rows
	generic  bool                // may cite GenericSource
}

var roles = map[string]role{
	RoleScreen: {required: append([]string{DimDisplayRes}, prefixed("display/hdr/", ScreenHDR)...),
		states: []string{Supported, Unsupported}, values: map[string][]int{DimDisplayRes: {480, 576, 720, 1080, 1440, 2160, 4320}}, generic: true},
	RoleSound: {required: append([]string{DimSinkChannel, DimSinkAtmos}, prefixed("sink/decode/", SinkDecode)...),
		states: []string{Supported, Unsupported}, values: map[string][]int{DimSinkChannel: {2, 6, 8}}, generic: true},
	RoleApp: {optional: map[string][]string{
		"container": {Supported, ServerRemux, Unsupported, Unknown},
		"audio":     {Supported, ServerAudioConvert, Unsupported, Unknown},
		"subtitle":  {Supported, BurnIn, Unsupported, Unknown},
	}},
}

func prefixed(prefix string, vals []string) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = prefix + v
	}
	return out
}

// Parts lists the parts of a role.
func (cat Catalogue) Parts(r string) []Part {
	return map[string][]Part{RoleScreen: cat.Screens, RoleApp: cat.Apps, RoleSound: cat.Sounds}[r]
}

// Part finds a part of a role by id.
func (cat Catalogue) Part(r, id string) (Part, bool) {
	parts := cat.Parts(r)
	i := slices.IndexFunc(parts, func(p Part) bool { return p.ID == id })
	if i < 0 {
		return Part{}, false
	}
	return parts[i], true
}

// checkParts checks every screen, app and sound system; ids are unique
// across devices and parts.
func (c *checker) checkParts(cat Catalogue, sources map[string]bool, seen map[string]bool) {
	for _, r := range []string{RoleScreen, RoleApp, RoleSound} {
		for i, p := range cat.Parts(r) {
			path := fmt.Sprintf("%ss[%d] %s", r, i, p.ID)
			c.partIdentity(path, p, seen)
			seen[p.ID] = true
			c.partRows(path, roles[r], p, sources)
		}
	}
}

func (c *checker) partIdentity(path string, p Part, seen map[string]bool) {
	if !idRe.MatchString(p.ID) || seen[p.ID] {
		c.add("%s: id is invalid or used twice", path)
	}
	c.text(path+".label", p.Label, 80)
	if p.Text != "" {
		c.text(path+".text", p.Text, 200)
	}
	if p.Status != Active && p.Status != Retired {
		c.add("%s: status must be active or retired", path)
	}
}

func (c *checker) partRows(path string, ro role, p Part, sources map[string]bool) {
	for _, k := range ro.required {
		if _, ok := p.Rows[k]; !ok {
			c.add("%s: row %s is missing", path, k)
		}
	}
	for k, r := range p.Rows {
		if msg := ro.rowProblem(k, r); msg != "" {
			c.add("%s %s: %s", path, k, msg)
		}
		if r.Known() && !sources[r.Source] && !(ro.generic && r.Source == GenericSource) {
			c.add("%s %s: a known row needs a declared source (got %q)", path, k, r.Source)
		}
	}
}

// rowProblem checks one row of a part against its role.
func (ro role) rowProblem(key string, r Row) string {
	if allowed, isValue := ro.values[key]; isValue {
		if r.State != "" || !slices.Contains(allowed, r.Value) {
			return fmt.Sprintf("takes one of the values %v", allowed)
		}
		return ""
	}
	states := ro.states
	if !slices.Contains(ro.required, key) {
		dim, v, _ := strings.Cut(key, "/")
		if !slices.Contains(Vocabulary[dim], v) || ro.optional[dim] == nil {
			return "is not a row of this kind"
		}
		states = ro.optional[dim]
	}
	if !slices.Contains(states, r.State) || r.Value != 0 {
		return fmt.Sprintf("state %q is not one of %v", r.State, states)
	}
	return ""
}
