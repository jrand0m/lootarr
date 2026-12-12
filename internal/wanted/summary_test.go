// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wanted

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type counts map[automation.Reason]int

func (c counts) Count(r automation.Reason) int { return c[r] }

func modes(m map[domain.MediaKind]domain.KindMode) domain.Modes {
	return func(k domain.MediaKind) domain.KindMode { return m[k] }
}

func TestSummaryListsEnabledKindsWithCountsAndTheBacklogBudget(t *testing.T) {
	d := Deps{
		Movies: counts{automation.ReasonMissing: 12, automation.ReasonCutoffUnmet: 40},
		TV:     counts{automation.ReasonMissing: 88, automation.ReasonCutoffUnmet: 310},
		Music:  counts{automation.ReasonMissing: 1},
		Modes:  modes(map[domain.MediaKind]domain.KindMode{domain.KindMovie: domain.ModeActive, domain.KindTV: domain.ModeShadow, domain.KindMusic: domain.ModeDisabled}),
	}
	s := d.Summary()
	if s.Backlog != (Backlog{PerRun: 30, IntervalSeconds: 3600}) {
		t.Fatalf("%+v", s.Backlog)
	}
	want := []KindCount{{Kind: domain.KindMovie, Mode: domain.ModeActive, Missing: 12, CutoffUnmet: 40},
		{Kind: domain.KindTV, Mode: domain.ModeShadow, Missing: 88, CutoffUnmet: 310}}
	if len(s.Kinds) != 2 || s.Kinds[0] != want[0] || s.Kinds[1] != want[1] {
		t.Fatalf("%+v", s.Kinds)
	}
	d.Modes = modes(map[domain.MediaKind]domain.KindMode{domain.KindMovie: domain.ModeDisabled, domain.KindTV: domain.ModeDisabled, domain.KindMusic: domain.ModeActive})
	if k := d.Summary().Kinds; len(k) != 1 || k[0].Kind != domain.KindMusic || k[0].Missing != 1 {
		t.Fatalf("only music enabled: %+v", k)
	}

	srv := testkit.Serve(t, func(m testkit.Mux) { d.Mount(m) })
	code, body := testkit.Do(t, srv, "GET", "/api/v1/wanted/summary", "")
	if code != 200 || !strings.Contains(body, `"backlog":{"perRun":30,"intervalSeconds":3600}`) ||
		!strings.Contains(body, `"kinds":[{"kind":"music","mode":"active","missing":1,"cutoffUnmet":0}]`) {
		t.Fatal(code, body)
	}
}
