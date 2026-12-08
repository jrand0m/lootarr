// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/profiles"
)

// Adoption match reasons.
const (
	MatchContent = "sameContent"
	MatchName    = "sameName"
)

// Candidate is an owner object that looks like a declared one: same content
// or same name. Nothing changes until the owner picks Adopt or Replace.
type Candidate struct {
	DeclaredKey string              `json:"declaredKey"` // local key in the declaration
	Name        string              `json:"name"`        // the declared object's name
	TargetKey   string              `json:"targetKey"`
	TargetName  string              `json:"targetName"`
	Type        profiles.ObjectType `json:"type"`
	Match       string              `json:"match"`
	UsedBy      int                 `json:"usedBy"`
}

// Candidates lists, for each object the plan would create, the owner
// objects of the same type with the same normalised content or name (pure).
// Formats compare their conditions; profiles compare kinds, allowed
// qualities, cutoff and size limits (format scores name different keys, so
// they are left out).
func Candidates(objs []profiles.ObjectInfo, p Plan, shortName string) []Candidate {
	var out []Candidate
	for _, op := range p.ops {
		if op.Action != profiles.ActUpsert || !created(p, op) {
			continue
		}
		name, content := declaredShape(op)
		plain := strings.TrimSuffix(name, " ("+shortName+")") // before a collision rename
		for _, o := range objs {
			if match := matchOf(o, op.Type, plain, content); match != "" {
				out = append(out, Candidate{DeclaredKey: op.LocalKey, Name: name, TargetKey: o.Key, TargetName: o.Name, Type: o.Type, Match: match, UsedBy: o.UsedBy})
			}
		}
	}
	return out
}

// matchOf is why an owner object looks like a declared one ("" if not).
func matchOf(o profiles.ObjectInfo, t profiles.ObjectType, name, content string) string {
	switch {
	case o.Type != t || o.Origin != "database":
		return ""
	case content != "" && content == ownerShape(o):
		return MatchContent
	case normName(o.Name) == normName(name):
		return MatchName
	}
	return ""
}

func created(p Plan, op profiles.ProviderOp) bool {
	return slices.ContainsFunc(p.Entries, func(e Entry) bool { return e.Type == op.Type && e.Key == op.Key && e.Action == ActCreate })
}

func declaredShape(op profiles.ProviderOp) (string, string) {
	if op.Profile != nil {
		return op.Profile.Name, profileShape(*op.Profile)
	}
	return op.Format.Name, formatShape(*op.Format)
}

func ownerShape(o profiles.ObjectInfo) string {
	if o.Type == profiles.TypeProfile {
		var d decide.ProfileDoc
		if json.Unmarshal(o.Doc, &d) != nil {
			return ""
		}
		return profileShape(d)
	}
	var d decide.FormatDoc
	if json.Unmarshal(o.Doc, &d) != nil {
		return ""
	}
	return formatShape(d)
}

// formatShape is a format's conditions with values sorted, in a stable order.
func formatShape(d decide.FormatDoc) string {
	var conds []string
	for _, c := range d.Conditions {
		c.Values = slices.Clone(c.Values)
		sort.Strings(c.Values)
		b, _ := json.Marshal(c)
		conds = append(conds, string(b))
	}
	sort.Strings(conds)
	return strings.Join(conds, "|")
}

func profileShape(d decide.ProfileDoc) string {
	var qs []string
	for _, g := range d.Groups {
		for _, q := range g.Qualities {
			qs = append(qs, string(q))
		}
	}
	sort.Strings(qs)
	kinds := make([]string, len(d.Kinds))
	for i, k := range d.Kinds {
		kinds[i] = string(k)
	}
	sort.Strings(kinds)
	b, _ := json.Marshal(struct {
		K []string
		Q []string
		C decide.QualityID
		S []decide.SizeDoc
	}{kinds, qs, d.Cutoff, d.Sizes})
	return string(b)
}

// normName keeps lower-cased letters and digits only.
func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Adoption choices.
const (
	ChoiceKeep    = "keep"
	ChoiceAdopt   = "adopt"
	ChoiceReplace = "replace"
)

// AdoptChoice is the owner's choice for one candidate.
type AdoptChoice struct {
	DeclaredKey string `json:"declaredKey"`
	TargetKey   string `json:"targetKey"`
	Action      string `json:"action"`
}

// AdoptRequest applies the owner's choices to the plan they saw.
type AdoptRequest struct {
	Choices []AdoptChoice `json:"choices"`
	PlanID  string        `json:"planId"`
}

// AdoptResult is what adoption did.
type AdoptResult struct {
	Result
	Moved map[string]int `json:"moved,omitempty"` // replaced profile key → items moved
}
