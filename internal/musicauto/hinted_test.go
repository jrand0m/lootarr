// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

const (
	flac = "Example Artist - First Album [FLAC]"
	mp3  = "Example Artist - First Album [MP3 320kbps]"
)

// exceptQueue forgets every queued quality of the download being replaced.
type exceptQueue struct{ *fakeQueue }

func (exceptQueue) QueuedQualitiesExcept(context.Context, domain.ItemRef, int64) ([]string, error) {
	return nil, nil
}

func firstAlbum(t *testing.T, f *fixture) int64 {
	t.Helper()
	albums, _ := f.mus.Albums(ctx, f.artID)
	return albums[0].ID
}

func TestGrabHintedAccepted(t *testing.T) {
	f := newFixture(t)
	p := &plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:aa"}
	g, d, err := f.svc.GrabHinted(ctx, firstAlbum(t, f), rel(flac), automation.HintGrab{Payload: p, Replaces: 4, Downloader: "peer"})
	if err != nil || g.ID == 0 || !d.Decision.Accepted || f.q.count() != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	r := f.q.grabs[0]
	if r.Origin != domain.OriginAutomatic || r.Payload != p || r.Replaces != 4 || r.Downloader != "peer" || r.Override || r.Kind != domain.KindMusic {
		t.Fatalf("%+v", r)
	}
}

func TestGrabHintedRejectedShadowedAndUnknown(t *testing.T) {
	f := newFixture(t)
	id := firstAlbum(t, f)
	if _, d, err := f.svc.GrabHinted(ctx, id, rel(mp3), automation.HintGrab{}); !errors.Is(err, automation.ErrHintRejected) || d.Decision.Accepted || f.q.count() != 0 {
		t.Fatalf("%v", err)
	}
	f.mode = domain.ModeShadow
	if _, _, err := f.svc.GrabHinted(ctx, id, rel(flac), automation.HintGrab{}); !errors.Is(err, automation.ErrShadowed) || f.q.count() != 0 {
		t.Fatalf("%v", err)
	}
	if _, err := f.svc.DecideHinted(ctx, 999, rel(flac), 0); err == nil {
		t.Fatal("an unknown album is an error")
	}
}

func TestDecideHintedIgnoresReplacedDownload(t *testing.T) {
	f := newFixture(t)
	id := firstAlbum(t, f)
	if _, _, err := f.svc.GrabHinted(ctx, id, rel(flac), automation.HintGrab{}); err != nil {
		t.Fatal(err)
	}
	if d, err := f.svc.DecideHinted(ctx, id, rel(flac), 5); err != nil || d.Decision.Accepted {
		t.Fatalf("the queued quality counts: %v", err)
	}
	f.svc.d.Queue = exceptQueue{f.q}
	if d, err := f.svc.DecideHinted(ctx, id, rel(flac), 5); err != nil || !d.Decision.Accepted {
		t.Fatalf("the replaced download does not count: %+v %v", d.Decision.Reasons, err)
	}
}

func TestSearchOneAsksTheAlbumOfOneIndexer(t *testing.T) {
	f := newFixture(t)
	rels, err := f.svc.SearchOne(ctx, firstAlbum(t, f), "ix")
	if err != nil || len(rels) != 2 || f.ix.reqs[0].IDs["album"] != "First Album" {
		t.Fatalf("%v %v", rels, err)
	}
	if _, err := f.svc.SearchOne(ctx, firstAlbum(t, f), "nope"); !errors.Is(err, automation.ErrNoIndexer) {
		t.Fatal(err)
	}
}
