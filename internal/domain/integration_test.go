// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"encoding/json"
	"testing"
)

func TestIntegrationChangedIsInHistoryAndStreamed(t *testing.T) {
	if EvIntegrationChanged != "integration.changed" || !EvIntegrationChanged.Known() || !EvIntegrationChanged.Persisted() || !EvIntegrationChanged.Streamed() {
		t.Fatal(EvIntegrationChanged)
	}
}

func TestIntegrationChangeJSONLeavesOutEmptyFields(t *testing.T) {
	b, _ := json.Marshal(IntegrationChange{Section: "downloadClients", Key: "qbit", Name: "Qbit", Plugin: "qbittorrent", Action: "deleted"})
	if string(b) != `{"section":"downloadClients","key":"qbit","name":"Qbit","plugin":"qbittorrent","action":"deleted"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(IntegrationChange{Section: "notifications", Key: "phone", Action: "created", Fields: []string{"urls"}, Test: "failed", SavedAnyway: true})
	if string(b) != `{"section":"notifications","key":"phone","name":"","plugin":"","action":"created","fields":["urls"],"test":"failed","savedAnyway":true}` {
		t.Fatal(string(b))
	}
}

func TestConfigApplyJSONLeavesOutEmptyFields(t *testing.T) {
	b, _ := json.Marshal(ConfigApply{Reason: "start", Source: "defaults"})
	if string(b) != `{"reason":"start","source":"defaults"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(ConfigApply{Reason: "file-changed", Source: "file", Path: "/c.yml", Live: []string{"naming"}, Bootstrap: []string{"log"}, Error: "x"})
	if string(b) != `{"reason":"file-changed","source":"file","path":"/c.yml","live":["naming"],"bootstrap":["log"],"error":"x"}` {
		t.Fatal(string(b))
	}
}
