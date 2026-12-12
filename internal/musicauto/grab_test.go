// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
)

func TestAGrabRefreshesTheWantedAlbumOnlyWhenItWorked(t *testing.T) {
	f := newFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	sc, err := f.svc.scopeOf(ctx, albums[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	d := automation.Decided{Release: rel("Example Artist - First Album [FLAC]")}
	// unmonitored behind the index's back: only a refresh notices
	if _, err := f.mus.SetAlbumsMonitored(ctx, []int64{sc.album.ID}, false); err != nil {
		t.Fatal(err)
	}
	before := f.svc.Index().Len()
	f.q.err = errors.New("queue down")
	if _, err := f.svc.grab(ctx, sc, d, domain.OriginAutomatic, false, ""); err == nil {
		t.Fatal("the failure is reported")
	}
	if f.svc.Index().Len() != before {
		t.Fatal("a failed grab refreshed the index")
	}
	f.q.err = nil
	if _, err := f.svc.grab(ctx, sc, d, domain.OriginAutomatic, false, ""); err != nil {
		t.Fatal(err)
	}
	if f.svc.Index().Len() != before-1 {
		t.Fatalf("a grab left the index stale: %d of %d", f.svc.Index().Len(), before)
	}
}

// brokenQueue lists qualities and fails at the same time.
type brokenQueue struct{ *fakeQueue }

func (brokenQueue) QueuedQualities(context.Context, domain.ItemRef) ([]string, error) {
	return []string{"weird"}, errors.New("queue unreadable")
}

func TestAnUnreadableQueueIsNeverTakenForABetterRelease(t *testing.T) {
	f := newFixture(t)
	f.svc.d.Queue = brokenQueue{f.q}
	better, err := f.svc.queuedEqualOrBetter(ctx, domain.ItemRef{Kind: domain.KindMusic, ID: 1}, decide.QualityProfile{}, rel("Example Artist - First Album [FLAC]"))
	if better || err == nil {
		t.Fatalf("%v %v", better, err)
	}
}

func TestDecideReleaseAnswersWhatTheGrabDecides(t *testing.T) {
	f := newFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	id := albums[0].ID
	if _, err := f.svc.Interactive(ctx, id, automation.NopEmitter); err != nil {
		t.Fatal(err)
	}
	mp3 := "Example Artist - First Album [MP3 320kbps]"
	d, err := f.svc.DecideRelease(ctx, id, mp3)
	if err != nil || d.Decision.Accepted || d.Decision.Override != domain.OverrideConfirm || d.Release.ID != mp3 {
		t.Fatalf("%+v %v", d.Decision, err)
	}
	if _, g, _ := f.svc.GrabRelease(ctx, id, mp3, false); !reflect.DeepEqual(d, g) {
		t.Fatalf("the grab decided otherwise:\n%+v\n%+v", d, g)
	}
	if _, err := f.svc.DecideRelease(ctx, id, "nope"); !errors.Is(err, automation.ErrUnknownRelease) {
		t.Fatal(err)
	}
	if _, err := f.svc.DecideRelease(ctx, 999, mp3); !errors.Is(err, music.ErrNotFound) {
		t.Fatal(err)
	}
	f.mode = domain.ModeDisabled
	var me domain.ModeError
	if _, err := f.svc.DecideRelease(ctx, id, mp3); !errors.As(err, &me) {
		t.Fatal(err)
	}
}
