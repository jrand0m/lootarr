// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"encoding/json"
	"testing"
)

func TestRuleEventDataCarriesTheRunID(t *testing.T) {
	with, _ := json.Marshal(RuleEventData{RuleID: "r", Mode: "live", RunID: 42, Counts: map[string]int{"acted": 1}})
	if string(with) != `{"ruleId":"r","mode":"live","counts":{"acted":1},"runId":42}` {
		t.Fatal(string(with))
	}
	without, _ := json.Marshal(RuleEventData{RuleID: "r", Mode: "live"})
	if string(without) != `{"ruleId":"r","mode":"live"}` {
		t.Fatal(string(without))
	}
}
