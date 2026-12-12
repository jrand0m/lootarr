// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"maps"
	"slices"
	"time"
)

// ImportFacts describe how an import treats files: built-in behaviour plus
// the modes of the recycle rules.
type ImportFacts struct {
	Placement    string            `json:"placement"`
	Samples      string            `json:"samples"`
	Extras       []string          `json:"extras"`       // extensions left with the download
	RecycleDays  int               `json:"recycleDays"`  // how long recycled files are kept
	RecycleRules map[string]string `json:"recycleRules"` // rule id → mode ("" = the rule's default)
}

// RecycleRules are the rules that move files into the recycle area or
// empty it.
var RecycleRules = []string{RuleUpgradeReplace, RuleItemDelete, RuleRecyclePurge}

// Facts reports the import behaviour with the given rule modes (pure).
func Facts(ruleModes map[string]string) ImportFacts {
	f := ImportFacts{Placement: "hardlink, else copy", Samples: "skipped", Extras: slices.Sorted(maps.Keys(extraExts)),
		RecycleDays: int(RecycleKeep / (24 * time.Hour)), RecycleRules: map[string]string{}}
	for _, id := range RecycleRules {
		f.RecycleRules[id] = ruleModes[id]
	}
	return f
}
