// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPriorityEventsGoToHistory(t *testing.T) {
	for _, ev := range []EventType{EvPriorityStarted, EvPrioritySwitched, EvPriorityAsked, EvPriorityListed,
		EvPriorityNoted, EvPriorityEnded} {
		if !strings.HasPrefix(string(ev), "priority.") || !ev.Known() || !ev.Persisted() || ev.Streamed() {
			t.Errorf("%s: known=%v history=%v stream=%v", ev, ev.Known(), ev.Persisted(), ev.Streamed())
		}
	}
}

func TestDecisionDowngradeIsOptional(t *testing.T) {
	var d Decision
	if err := json.Unmarshal([]byte(`{"releaseId":"r","accepted":false,"quality":"WEBDL-1080p"}`), &d); err != nil || d.Downgrade != nil {
		t.Fatalf("old decisions decode without a downgrade: %v %+v", err, d)
	}
	b, _ := json.Marshal(Decision{ReleaseID: "r"})
	if strings.Contains(string(b), "downgrade") {
		t.Fatalf("no downgrade, no field: %s", b)
	}
	d.Downgrade = &Downgrade{From: "2160p", To: "1080p", By: "chatbot:phone"}
	b, _ = json.Marshal(d)
	var back Decision
	if err := json.Unmarshal(b, &back); err != nil || *back.Downgrade != *d.Downgrade {
		t.Fatalf("round trip: %s %+v", b, back.Downgrade)
	}
}
