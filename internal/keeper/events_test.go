// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestARemovalIsRecordedOnce(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("M", plugin.SeedActive)
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.sync()
	for _, reason := range []string{"first", "second"} {
		e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Actor: "user", OccurredAt: t0,
			Data: domain.DownloadEventData{DownloadID: d.ID, Reason: reason}})
	}
	if rm := e.record(tr).Removal; rm == nil || rm.Reason != "first" {
		t.Fatalf("removal: %+v", rm)
	}
}

func TestLeftClientNeedsAPlanPastTheClient(t *testing.T) {
	plan := func(step string) []byte {
		b, err := json.Marshal(RemovalPlan{Step: step})
		must(t, err)
		return b
	}
	for _, c := range []struct {
		name string
		plan []byte
		want bool
	}{
		{"no plan", nil, false},
		{"unreadable", []byte("{"), false},
		{"planned", plan(StepPlanned), false},
		{"client removed", plan(StepClientRemoved), true},
	} {
		if got := leftClient(store.TorrentRecord{Plan: c.plan}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
