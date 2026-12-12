// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

func TestDecideReleaseAnswersWhatTheGrabDecides(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	title := "Example.Show.S02E01.1080p.WEB-DL.x264-GRP"
	otherShow := "Other.Show.S02E01.1080p.WEB-DL.x264-GRP"
	e.ix.byEp["Example Show S02E01"] = []string{title, otherShow}
	eps, _ := e.tv.Episodes(ctx, s.ID)
	if _, err := e.svc.InteractiveEpisode(ctx, eps[4].ID, &emitter{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id       string
		accepted bool
	}{{otherShow, false}, {title, true}} {
		d, err := e.svc.DecideRelease(ctx, s.ID, c.id)
		if err != nil || d.Decision.Accepted != c.accepted || len(e.q.grabs) != 0 {
			t.Fatalf("%s: %+v %v", c.id, d.Decision, err)
		}
		_, g, _ := e.svc.GrabRelease(ctx, s.ID, c.id, false)
		if !reflect.DeepEqual(d, g) {
			t.Fatalf("%s: the grab decided otherwise:\n%+v\n%+v", c.id, d, g)
		}
	}
	if d, _ := e.svc.DecideRelease(ctx, s.ID, otherShow); d.Decision.Override != domain.OverrideConfirm {
		t.Fatalf("another show needs confirmation: %+v", d.Decision)
	}
	if _, err := e.svc.DecideRelease(ctx, s.ID, "nope"); !errors.Is(err, automation.ErrUnknownRelease) {
		t.Fatal(err)
	}
	if _, err := e.svc.DecideRelease(ctx, 999, title); !errors.Is(err, tv.ErrNotFound) {
		t.Fatal(err)
	}
	e.mode = domain.ModeDisabled
	var me domain.ModeError
	if _, err := e.svc.DecideRelease(ctx, s.ID, title); !errors.As(err, &me) {
		t.Fatal(err)
	}
}
