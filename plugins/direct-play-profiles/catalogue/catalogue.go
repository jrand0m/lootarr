// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package catalogue reads the device catalogue: families, sourced capability
// rows per device and the tier table. Decoding is strict and Check enforces
// the data rules, so a bad edit fails the build instead of producing wrong
// profiles.
package catalogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Schema is the devices file format this package reads; schema 2 added
// screens, apps and sound systems next to the devices.
const Schema = 2

// TiersSchema is the tier table format this package reads.
const TiersSchema = 1

// Row states.
const (
	Supported   = "supported"
	Fallback    = "fallback"    // HDR only: plays through a base layer (e.g. Dolby Vision 8.1 as HDR10)
	Passthrough = "passthrough" // audio only: sent undecoded to a receiver
	Unsupported = "unsupported"
	Unknown     = "unknown" // treated as unsupported
)

// Device statuses.
const (
	Active  = "active"
	Retired = "retired"
)

// Catalogue is the decoded devices file.
type Catalogue struct {
	Schema   int      `json:"schema"`
	Version  string   `json:"version"`
	Families []Family `json:"families"`
	Sources  []Source `json:"sources"`
	Devices  []Device `json:"devices"`
	Screens  []Part   `json:"screens"`
	Apps     []Part   `json:"apps"`
	Sounds   []Part   `json:"sounds"`
}

// Family groups devices in the settings form.
type Family struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Order int    `json:"order"`
}

// Source is a public page a row was checked against.
type Source struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Checked string `json:"checked"` // YYYY-MM-DD
}

// Device is one device with one row per capability.
type Device struct {
	ID        string         `json:"id"`
	Family    string         `json:"family"`
	Label     string         `json:"label"`
	Year      int            `json:"year"`
	Status    string         `json:"status"`
	Exclusive bool           `json:"exclusive"`
	Inherits  *string        `json:"inherits"`
	Rows      map[string]Row `json:"rows"`
}

// Row is one capability of a device: a state, or a value for the ordered
// limits (resolution/max, framerate/max).
type Row struct {
	State    string `json:"state,omitempty"`
	Value    int    `json:"value,omitempty"`
	Notes    string `json:"notes,omitempty"`
	Channels int    `json:"channels,omitempty"`
	Source   string `json:"source,omitempty"`
}

// Known reports whether the row says something (a value or a state other
// than unknown).
func (r Row) Known() bool { return r.Value > 0 || r.State != "" && r.State != Unknown }

// Value dimensions take an integer value; the rest take a state.
const (
	DimResolution = "resolution/max"
	DimFramerate  = "framerate/max"
)

// Vocabulary lists every value per dimension (schema 1).
var Vocabulary = map[string][]string{
	"container": {"mkv", "mp4", "avi", "ts", "iso"},
	"video":     {"h264", "h264-10bit", "h265", "h265-10bit", "av1", "vp9", "xvid", "vc1", "mpeg2"},
	"hdr":       {"hdr10", "hdr10plus", "dv", "dv-p5", "hlg"},
	"audio":     {"aac", "ac3", "eac3", "eac3-atmos", "dts", "dts-hd", "dts-x", "truehd", "truehd-atmos", "flac", "opus", "mp3", "lpcm"},
	"subtitle":  {"srt", "ass", "pgs", "vobsub"},
}

// states allowed per dimension.
var states = map[string][]string{
	"container": {Supported, Unsupported, Unknown},
	"video":     {Supported, Unsupported, Unknown},
	"hdr":       {Supported, Fallback, Unsupported, Unknown},
	"audio":     {Supported, Passthrough, Unsupported, Unknown},
	"subtitle":  {Supported, Unsupported, Unknown},
}

// Keys lists every row key a device must have, sorted.
func Keys() []string {
	keys := []string{DimResolution, DimFramerate}
	for dim, vals := range Vocabulary {
		for _, v := range vals {
			keys = append(keys, dim+"/"+v)
		}
	}
	sort.Strings(keys)
	return keys
}

// RequiredFamilies must be declared in every catalogue.
var RequiredFamilies = []string{"apple", "amazon", "google", "roku", "nvidia", "otherBoxes", "consoles", "tvs", "phones", "browsers"}

// Decode parses a devices file strictly: unknown fields are an error.
func Decode(data []byte) (Catalogue, error) { return decodeStrict[Catalogue](data, "devices") }

// decodeStrict decodes JSON refusing unknown fields; what names the file.
func decodeStrict[T any](data []byte, what string) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		var zero T
		return zero, fmt.Errorf("%s: %w", what, err)
	}
	return v, nil
}

var (
	idRe   = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,47}$`)
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type checker struct{ errs []error }

func (c *checker) add(format string, a ...any) { c.errs = append(c.errs, fmt.Errorf(format, a...)) }

// text applies the host's plain-text rules to a label.
func (c *checker) text(path, s string, limit int) {
	if strings.TrimSpace(s) == "" {
		c.add("%s: is required", path)
	}
	if utf8.RuneCountInString(s) > limit {
		c.add("%s: is longer than %d characters", path, limit)
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) {
			c.add("%s: contains the invisible or control character %U", path, r)
			return
		}
	}
}

// Check enforces the data rules and returns every problem.
func Check(cat Catalogue) []error {
	c := &checker{}
	if cat.Schema != Schema {
		c.add("schema: is %d; this build reads %d", cat.Schema, Schema)
	}
	if strings.TrimSpace(cat.Version) == "" {
		c.add("version: is required")
	}
	families := c.families(cat.Families)
	sources := c.sources(cat.Sources)
	byID := map[string]Device{}
	exclusive := 0
	for i, d := range cat.Devices {
		path := fmt.Sprintf("devices[%d] %s", i, d.ID)
		c.identity(path, d, families, byID)
		byID[d.ID] = d
		if d.Exclusive {
			exclusive++
		}
	}
	if exclusive > 1 {
		c.add("devices: %d devices are exclusive; at most one (the any-device baseline) may be", exclusive)
	}
	for i, d := range cat.Devices {
		c.rows(fmt.Sprintf("devices[%d] %s", i, d.ID), d, byID, sources)
	}
	seen := map[string]bool{}
	for id := range byID {
		seen[id] = true
	}
	c.checkParts(cat, sources, seen)
	return c.errs
}

func (c *checker) families(fs []Family) map[string]bool {
	out := map[string]bool{}
	for i, f := range fs {
		path := fmt.Sprintf("families[%d]", i)
		if !idRe.MatchString(f.ID) || out[f.ID] {
			c.add("%s: id %q is invalid or repeated", path, f.ID)
		}
		c.text(path+".label", f.Label, 80)
		out[f.ID] = true
	}
	for _, f := range RequiredFamilies {
		if !out[f] {
			c.add("families: %s is required", f)
		}
	}
	return out
}

func (c *checker) sources(ss []Source) map[string]bool {
	out := map[string]bool{}
	for i, s := range ss {
		path := fmt.Sprintf("sources[%d] %s", i, s.ID)
		if !idRe.MatchString(s.ID) || out[s.ID] {
			c.add("%s: id is invalid or repeated", path)
		}
		c.text(path+".title", s.Title, 200)
		if !strings.HasPrefix(s.URL, "https://") || strings.ContainsAny(s.URL, " \t\n") {
			c.add("%s: url must be an https:// address", path)
		}
		if _, err := time.Parse("2006-01-02", s.Checked); !dateRe.MatchString(s.Checked) || err != nil {
			c.add("%s: checked must be a date (YYYY-MM-DD)", path)
		}
		out[s.ID] = true
	}
	return out
}

func (c *checker) identity(path string, d Device, families map[string]bool, seen map[string]Device) {
	if !idRe.MatchString(d.ID) {
		c.add("%s: id must be a lower-case letter followed by letters or digits (at most 48)", path)
	}
	if _, dup := seen[d.ID]; dup {
		c.add("%s: id is used twice", path)
	}
	if !families[d.Family] {
		c.add("%s: family %q is not declared", path, d.Family)
	}
	c.text(path+".label", d.Label, 80)
	if d.Status != Active && d.Status != Retired {
		c.add("%s: status must be active or retired", path)
	}
}

func (c *checker) rows(path string, d Device, byID map[string]Device, sources map[string]bool) {
	if d.Inherits != nil {
		base, ok := byID[*d.Inherits]
		switch {
		case !ok:
			c.add("%s: inherits %q, which is not a device", path, *d.Inherits)
			return
		case base.Inherits != nil:
			c.add("%s: inherits %s, which inherits too; chains are limited to one step", path, base.ID)
			return
		}
	}
	rows := Resolve(d, byID)
	for _, k := range Keys() {
		r, ok := rows[k]
		if !ok {
			c.add("%s: row %s is missing (write {\"state\": \"unknown\"} when no source says)", path, k)
			continue
		}
		c.row(path+" "+k, k, r, sources)
	}
	for k := range d.Rows {
		if !slices.Contains(Keys(), k) {
			c.add("%s: row %s is not in the vocabulary", path, k)
		}
	}
}

func (c *checker) row(path, key string, r Row, sources map[string]bool) {
	dim, _, _ := strings.Cut(key, "/")
	if key == DimResolution || key == DimFramerate {
		c.limit(path, key, r)
	} else if !slices.Contains(states[dim], r.State) {
		c.add("%s: state %q is not one of %v", path, r.State, states[dim])
	}
	if r.Channels != 0 && dim != "audio" {
		c.add("%s: channels apply to audio rows only", path)
	}
	if r.Known() && !sources[r.Source] {
		c.add("%s: a known row needs a declared source (got %q)", path, r.Source)
	}
}

// limitRanges bound the value rows.
var limitRanges = map[string]struct {
	lo, hi int
	what   string
}{DimResolution: {480, 4320, "resolution"}, DimFramerate: {1, 240, "frame rate"}}

func (c *checker) limit(path, key string, r Row) {
	if r.Value == 0 && r.State == Unknown {
		return
	}
	if r.State != "" {
		c.add("%s: takes a value, or state unknown", path)
		return
	}
	if lr := limitRanges[key]; r.Value < lr.lo || r.Value > lr.hi {
		c.add("%s: %s must be between %d and %d", path, lr.what, lr.lo, lr.hi)
	}
}

// Resolve returns a device's rows with its base device's rows underneath.
func Resolve(d Device, byID map[string]Device) map[string]Row {
	out := map[string]Row{}
	if d.Inherits != nil {
		for k, r := range byID[*d.Inherits].Rows {
			out[k] = r
		}
	}
	for k, r := range d.Rows {
		out[k] = r
	}
	return out
}

// Index maps device ids to devices with their rows resolved.
func (cat Catalogue) Index() map[string]Device {
	byID := map[string]Device{}
	for _, d := range cat.Devices {
		byID[d.ID] = d
	}
	out := make(map[string]Device, len(byID))
	for id, d := range byID {
		d.Rows = Resolve(d, byID)
		d.Inherits = nil
		out[id] = d
	}
	return out
}

// Source finds a source by id.
func (cat Catalogue) Source(id string) (Source, bool) {
	byID := make(map[string]Source, len(cat.Sources))
	for _, s := range cat.Sources {
		byID[s.ID] = s
	}
	s, ok := byID[id]
	return s, ok
}
