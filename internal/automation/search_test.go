// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
)

func TestDecideReleaseAnswersWhatTheGrabDecides(t *testing.T) {
	e := newEnv(t)
	tooSmall := rel("Example.Movie.2021.1080p.WEB-DL.x264-TINY", 1e6, 10)
	exe := rel("Example.Movie.2021.1080p.WEB-DL.x264-BAD", 4e9, 10)
	exe.FileList = []string{"movie.mkv", "movie.exe"}
	fine := rel(good, 4e9, 10)
	e.ix.rels = []domain.Release{fine, tooSmall, exe}
	if _, err := e.svc.Interactive(ctx, 1, &rows{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		r        domain.Release
		accepted bool
		override domain.Override
	}{{exe, false, domain.OverrideNever}, {tooSmall, false, domain.OverrideConfirm}, {fine, true, ""}} {
		d, err := e.svc.DecideRelease(ctx, 1, c.r.ID)
		if err != nil || d.Release.ID != c.r.ID || d.Decision.Accepted != c.accepted ||
			(!c.accepted && d.Decision.Override != c.override) {
			t.Fatalf("%s: %+v %v", c.r.Title, d.Decision, err)
		}
		if len(e.q.grabs) != 0 {
			t.Fatal("a decision sends nothing")
		}
		_, g, _ := e.svc.GrabRelease(ctx, 1, c.r.ID, false)
		if !reflect.DeepEqual(d, g) {
			t.Fatalf("%s: the grab decided otherwise:\n%+v\n%+v", c.r.Title, d, g)
		}
	}
	if _, err := e.svc.DecideRelease(ctx, 1, "nope"); !errors.Is(err, ErrUnknownRelease) {
		t.Fatal(err)
	}
	if _, err := e.svc.DecideRelease(ctx, 9, fine.ID); !errors.Is(err, movies.ErrNotFound) {
		t.Fatal(err)
	}
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeDisabled }
	var me domain.ModeError
	if _, err := e.svc.DecideRelease(ctx, 1, fine.ID); !errors.As(err, &me) {
		t.Fatal(err)
	}
}
