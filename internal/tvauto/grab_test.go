// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tvauto

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

func TestAReleaseCoveringNoEpisodeIsNamedAfterTheSeries(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	sc, err := e.svc.scopeOf(ctx, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.grab(ctx, sc, automation.Decided{Release: release("Example.Show.S09E09.1080p.WEB-DL.x264-GRP")}, domain.OriginAutomatic, false, "")
	if err == nil || err.Error() != "release covers no episode of Example Show" {
		t.Fatalf("%v", err)
	}
	if len(e.q.grabs) != 0 {
		t.Fatal("something was sent")
	}
}

func TestAGrabRefreshesTheWantedEpisodesOnlyWhenItWorked(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	sc, _ := e.svc.scopeOf(ctx, s.ID)
	ep := sc.episodes[0]
	d := automation.Decided{Release: release("Example.Show.S01E01.1080p.WEB-DL.x264-GRP")}
	d.Decision.ItemRefs = []domain.ItemRef{ep.Ref()}
	// unmonitored behind the index's back: only a refresh notices
	if _, err := e.tv.SetEpisodesMonitored(ctx, []int64{ep.ID}, false); err != nil {
		t.Fatal(err)
	}
	before := e.svc.Index().Len()
	e.q.err = errors.New("queue down")
	if _, err := e.svc.grab(ctx, sc, d, domain.OriginAutomatic, false, ""); err == nil {
		t.Fatal("the failure is reported")
	}
	if e.svc.Index().Len() != before {
		t.Fatal("a failed grab refreshed the index")
	}
	e.q.err = nil
	if _, err := e.svc.grab(ctx, sc, d, domain.OriginAutomatic, false, ""); err != nil {
		t.Fatal(err)
	}
	if e.svc.Index().Len() != before-1 {
		t.Fatalf("a grab left the index stale: %d of %d", e.svc.Index().Len(), before)
	}
}

// brokenQueue lists qualities and fails at the same time.
type brokenQueue struct{ *fakeQueue }

func (brokenQueue) QueuedQualities(context.Context, domain.ItemRef) ([]string, error) {
	return []string{"weird"}, errors.New("queue unreadable")
}

func TestAnUnreadableQueueIsNeverTakenForAQueuedEpisode(t *testing.T) {
	e := newEnv(t)
	s := e.add(t, false)
	sc, _ := e.svc.scopeOf(ctx, s.ID)
	e.svc.d.Queue = brokenQueue{e.q}
	if e.svc.inQueue(ctx, sc.episodes[0].ID) {
		t.Fatal("a lookup that failed is no queued download")
	}
}
