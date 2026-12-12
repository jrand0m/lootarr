// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"reflect"
	"testing"
)

func TestFactsDescribeTheBuiltInImportBehaviour(t *testing.T) {
	f := Facts(map[string]string{RuleRecyclePurge: "live", RuleItemDelete: "off", "other": "live"})
	if f.Placement != "hardlink, else copy" || f.Samples != "skipped" || f.RecycleDays != 7 {
		t.Fatalf("%+v", f)
	}
	if !reflect.DeepEqual(f.Extras, []string{".ass", ".idx", ".srt", ".ssa", ".sub", ".vtt"}) {
		t.Fatalf("extras %v", f.Extras)
	}
	want := map[string]string{RuleUpgradeReplace: "", RuleItemDelete: "off", RuleRecyclePurge: "live"}
	if !reflect.DeepEqual(f.RecycleRules, want) || !reflect.DeepEqual(RecycleRules, []string{RuleUpgradeReplace, RuleItemDelete, RuleRecyclePurge}) {
		t.Fatalf("rules %v", f.RecycleRules)
	}
}
