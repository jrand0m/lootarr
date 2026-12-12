// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"fmt"
	"slices"
	"strconv"
)

// Tiers is the decoded tier table.
type Tiers struct {
	Schema int    `json:"schema"`
	Tiers  []Tier `json:"tiers"`
}

// Tier is one size tier: allowed resolutions and, per resolution, size
// limits in MB per minute (min, preferred, max).
type Tier struct {
	ID          string                `json:"id"`
	Label       string                `json:"label"`
	Text        string                `json:"text"`
	Resolutions []int                 `json:"resolutions"`
	Sizes       map[string][3]float64 `json:"sizes"`
	// PreferHDR makes HDR releases score higher and the cutoff require one,
	// when every device plays an HDR format.
	PreferHDR bool `json:"preferHdr,omitempty"`
}

// Size returns the limits for a resolution.
func (t Tier) Size(res int) ([3]float64, bool) {
	s, ok := t.Sizes[strconv.Itoa(res)]
	return s, ok
}

// DecodeTiers parses the tier table strictly.
func DecodeTiers(data []byte) (Tiers, error) { return decodeStrict[Tiers](data, "tiers") }

// CheckTiers enforces the tier rules: ids, plain text, ascending
// resolutions each with sizes, and min < preferred <= max.
func CheckTiers(t Tiers) []error {
	c := &checker{}
	if t.Schema != TiersSchema {
		c.add("tiers: schema is %d; this build reads %d", t.Schema, TiersSchema)
	}
	seen := map[string]bool{}
	for i, tier := range t.Tiers {
		path := fmt.Sprintf("tiers[%d] %s", i, tier.ID)
		if !idRe.MatchString(tier.ID) || seen[tier.ID] {
			c.add("%s: id is invalid or repeated", path)
		}
		seen[tier.ID] = true
		c.tier(path, tier)
	}
	return c.errs
}

func (c *checker) tier(path string, tier Tier) {
	c.text(path+".label", tier.Label, 80)
	c.text(path+".text", tier.Text, 200)
	if len(tier.Resolutions) == 0 || !slices.IsSorted(tier.Resolutions) {
		c.add("%s: resolutions must be listed lowest first", path)
	}
	for _, r := range tier.Resolutions {
		if s, ok := tier.Size(r); !ok || !validSize(s) {
			c.add("%s: sizes for %d must satisfy 0 <= min < preferred <= max", path, r)
		}
	}
	if len(tier.Sizes) != len(tier.Resolutions) {
		c.add("%s: sizes must cover exactly the allowed resolutions", path)
	}
}

func validSize(s [3]float64) bool { return s[0] >= 0 && s[0] < s[1] && s[1] <= s[2] }
