// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// MaxGroups is how many device groups the settings offer.
const MaxGroups = 4

// Group is one device group from the settings.
type Group struct {
	Index    int
	Name     string
	Devices  []string
	Sizes    []string
	Receiver bool
	Chain    ChainSettings
}

// FieldError is a settings problem the module reports back.
type FieldError struct{ Field, Msg string }

func (e FieldError) Error() string { return e.Field + ": " + e.Msg }

// Setting keys of group n.
func NameKey(n int) string     { return fmt.Sprintf("g%dName", n) }
func DevicesKey(n int) string  { return fmt.Sprintf("g%dDevices", n) }
func SizesKey(n int) string    { return fmt.Sprintf("g%dSizes", n) }
func ReceiverKey(n int) string { return fmt.Sprintf("g%dReceiver", n) }

// DefaultName is a group's name when the owner leaves it empty.
func DefaultName(n int) string { return cmp.Or(firstName[n], fmt.Sprintf("Group %d", n)) }

// firstName names group 1 when the owner leaves it empty.
var firstName = map[int]string{1: "My devices"}

func listOf(v any) []string {
	var out []string
	switch l := v.(type) {
	case []string:
		out = l
	case []any:
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// Groups reads the device groups from settings: a group without devices is
// ignored; one with devices but no sizes is a field error.
func Groups(settings map[string]any) ([]Group, error) {
	var out []Group
	for n := 1; n <= MaxGroups; n++ {
		g := Group{Index: n, Devices: listOf(settings[DevicesKey(n)]), Sizes: listOf(settings[SizesKey(n)])}
		g.Name, _ = settings[NameKey(n)].(string)
		if strings.TrimSpace(g.Name) == "" {
			g.Name = DefaultName(n)
		}
		g.Receiver, _ = settings[ReceiverKey(n)].(bool)
		if len(g.Devices) == 0 {
			continue
		}
		var err error
		if g.Chain, err = readChain(settings, n); err != nil {
			return nil, err
		}
		if len(g.Sizes) == 0 {
			return nil, FieldError{Field: SizesKey(n), Msg: "choose at least one size for " + g.Name}
		}
		out = append(out, g)
	}
	return out, nil
}

// Generate builds the declaration for groups (deterministic: groups in
// order, each group's formats before its profiles, tiers in table order).
func Generate(cat catalogue.Catalogue, tiers []catalogue.Tier, groups []Group, host abi.HostModel) (abi.Declaration, error) {
	idx := cat.Index()
	var d abi.Declaration
	var profileNames []string
	for _, g := range groups {
		devices, warns, err := resolveDevices(idx, g)
		if err != nil {
			return abi.Declaration{}, err
		}
		d.Warnings = append(d.Warnings, warns...)
		p, boxMax, err := playable(cat, g, devices)
		if err != nil {
			return abi.Declaration{}, err
		}
		d.Warnings = append(d.Warnings, p.Warnings...)
		d.Explain = append(d.Explain, explainGroup(g, p)...)
		if p.Empty {
			continue
		}
		gf := Formats(g.Index, g.Name, p, host)
		profs, tw := TierProfiles(g.Index, g.Name, p, gf, tiers, g.Sizes, host)
		profs = shape(profs, g.Chain, gf)
		d.Warnings = append(d.Warnings, tw...)
		d.Formats = append(d.Formats, gf.Formats...)
		d.Profiles = append(d.Profiles, profs...)
		for _, pr := range profs {
			profileNames = append(profileNames, pr.Name)
		}
		d.Summary = append(d.Summary, fmt.Sprintf("%d rules that keep files playable on %s", len(gf.Formats), p.labels(ids(devices))))
		if p.Chain != nil {
			d.Summary = append(d.Summary, chainLines(g, p, boxMax)...)
			d.Explain = append(d.Explain, chainExplain(g, p))
			d.Warnings = append(d.Warnings, chainWarnings(p)...)
		}
	}
	if len(profileNames) > 0 {
		d.Summary = append([]string{fmt.Sprintf("%s for series and movies: %s", plural(len(profileNames), "profile"), strings.Join(profileNames, ", "))}, d.Summary...)
	}
	d.Explain = append(d.Explain, explainTiers(tiers, groups), explainData(cat, groups, idx))
	d.Warnings = capList(d.Warnings, 20)
	d.Summary = capList(d.Summary, 20)
	return d, nil
}

func capList[T any](l []T, n int) []T { return l[:min(len(l), n)] }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func ids(devices []catalogue.Device) []string {
	var out []string
	for _, d := range devices {
		out = append(out, d.ID)
	}
	return out
}

func resolveDevices(idx map[string]catalogue.Device, g Group) ([]catalogue.Device, []abi.Warning, error) {
	var out []catalogue.Device
	var warns []abi.Warning
	for _, id := range g.Devices {
		d, ok := idx[id]
		if !ok {
			return nil, nil, FieldError{Field: DevicesKey(g.Index), Msg: fmt.Sprintf("%q is not a known device", id)}
		}
		if d.Status == catalogue.Retired {
			warns = append(warns, abi.Warning{Code: abi.WarnRetiredDevice,
				Text: fmt.Sprintf("%s is no longer listed for new choices; its last known data is used.", d.Label)})
		}
		out = append(out, d)
	}
	return out, warns, nil
}

// explainGroup lists what plays, what limits it and what is not checked.
func explainGroup(g Group, p Playable) []abi.Section {
	what := abi.Section{Title: g.Name + ": what plays"}
	if p.Empty {
		what.Lines = append(what.Lines, "Nothing plays on all of these devices, so no rules were made for this group.")
		return []abi.Section{what}
	}
	what.Lines = append(playLines(p), limitLines(p)...)
	return []abi.Section{what, checkSection(g, p)}
}

// playLines name the playable values per dimension.
func playLines(p Playable) []string {
	var out []string
	for _, dim := range []string{"video", "hdr", "audio", "container", "subtitle"} {
		var vals []string
		for _, v := range catalogue.Vocabulary[dim] {
			if p.Plays(dim + "/" + v) {
				vals = append(vals, label(dim+"/"+v))
			}
		}
		line := dimNames[dim] + ": " + orNone(vals)
		if dim == "video" {
			line += fmt.Sprintf(" (up to %dp%s)", p.MaxRes, fps(p.MaxFPS))
		}
		out = append(out, line)
	}
	if p.Receiver {
		out = append(out, "Sound your devices send on to a receiver counts as playable.")
	}
	return out
}

// limitLines name the device that alone removes each value.
func limitLines(p Playable) []string {
	var out []string
	order, by := p.LimitingDevices()
	for _, id := range order {
		names := make([]string, len(by[id]))
		for i, k := range by[id] {
			names[i] = label(k)
		}
		out = append(out, fmt.Sprintf("Limited by %s: no %s", p.label(id), joinAnd(names)))
	}
	for _, id := range map[bool][]string{true: p.ResLimit}[len(p.ResLimit) == 1] {
		out = append(out, fmt.Sprintf("Limited by %s: up to %dp", p.label(id), p.MaxRes))
	}
	return out
}

func checkSection(g Group, p Playable) abi.Section {
	s := abi.Section{Title: g.Name + ": checked only when the title says", Lines: []string{
		"Video, sound, HDR and file type are checked only when a release title or its file list names them.",
		"Frame rate, Dolby Vision profiles that a title does not name, and subtitle formats are not checked before download.",
	}}
	imageSubs := !p.Plays("subtitle/pgs") || !p.Plays("subtitle/vobsub")
	return abi.Section{Title: s.Title, Lines: append(s.Lines, imageSubtitles[imageSubs]...)}
}

// imageSubtitles warns, when an image subtitle format does not play, that
// it may force a conversion.
var imageSubtitles = map[bool][]string{true: {"Image subtitles (PGS, VobSub) may make some of these devices convert the file while playing."}}

func orNone(vals []string) string { return cmp.Or(strings.Join(vals, ", "), "none in common") }

func fps(n int) string { return map[bool]string{true: fmt.Sprintf(", %d fps", n)}[n != 0] }

// explainTiers lists the tier rows the groups use.
func explainTiers(tiers []catalogue.Tier, groups []Group) abi.Section {
	s := abi.Section{Title: "Sizes (MB per minute: smallest to largest, preferred)"}
	for _, t := range tiers {
		if !slices.ContainsFunc(groups, func(g Group) bool { return slices.Contains(g.Sizes, t.ID) }) {
			continue
		}
		var parts []string
		for _, r := range t.Resolutions {
			sz, _ := t.Size(r)
			parts = append(parts, fmt.Sprintf("%dp %g–%g (preferred %g)", r, sz[0], sz[2], sz[1]))
		}
		s.Lines = append(s.Lines, t.Label+": "+strings.Join(parts, ", "))
	}
	return s
}

// explainData names the data version and the dates its sources were checked.
func explainData(cat catalogue.Catalogue, groups []Group, idx map[string]catalogue.Device) abi.Section {
	var dates []string
	for _, g := range groups {
		for _, id := range g.Devices {
			for _, r := range idx[id].Rows {
				if src, ok := cat.Source(r.Source); ok && r.Known() {
					dates = append(dates, src.Checked)
				}
			}
		}
	}
	slices.Sort(dates)
	s := abi.Section{Title: "Device data", Lines: []string{"Device data version " + cat.Version + "."}}
	if len(dates) > 0 {
		s.Lines = append(s.Lines, fmt.Sprintf("Sources checked between %s and %s; anything no source confirms counts as not playable.", dates[0], dates[len(dates)-1]))
	}
	return s
}

// playable is what a place plays: through its chain when a screen, app or
// sound system takes part, else on its devices alone. boxMax is the boxes'
// own maximum resolution.
func playable(cat catalogue.Catalogue, g Group, devices []catalogue.Device) (Playable, int, error) {
	if !g.Chain.chained() {
		p := Intersect(devices, g.Receiver)
		return p, p.MaxRes, nil
	}
	l, err := layers(cat, g)
	if err != nil {
		return Playable{}, 0, err
	}
	return Chain(devices, l), Intersect(devices, false).MaxRes, nil
}

// chainWarnings: MKV files need a player app that opens or repackages them.
func chainWarnings(p Playable) []abi.Warning {
	if p.Plays("container/mkv") {
		return nil
	}
	return []abi.Warning{{Code: abi.WarnNotice, Text: "MKV files are skipped: pick the app you play with (Plex, Jellyfin) so MKV releases are kept."}}
}
