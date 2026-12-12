// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestReassignReplacesKindCategoryLinksAndTheGrabItems(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Queue()
	g, d := newGrab(1, "a")
	d.StatusReason = "download has no linked movie"
	g, sd, err := r.CreateGrab(ctx, g, d)
	must(t, err)
	eps := []domain.DownloadLink{
		{Item: domain.ItemRef{Kind: domain.KindTV, ID: 12}, Status: domain.LinkPending},
		{Item: domain.ItemRef{Kind: domain.KindTV, ID: 11}, Status: domain.LinkPending},
	}
	must(t, r.Reassign(ctx, sd.ID, domain.KindTV, "tv", eps))
	got, ok, err := r.Download(ctx, sd.ID)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got.Kind != domain.KindTV || got.Category != "tv" || got.StatusReason != "" {
		t.Fatalf("download: %+v", got.Download)
	}
	if len(got.Links) != 2 || got.Links[0].Item.ID != 11 || got.Links[1].Item.ID != 12 || got.Links[0].Item.Kind != domain.KindTV {
		t.Fatalf("links replace the movie link: %+v", got.Links)
	}
	grab, _, err := r.Grab(ctx, g.ID)
	must(t, err)
	if grab.Kind != domain.KindTV || len(grab.ItemRefs) != 2 || grab.ItemRefs[0].ID != 12 {
		t.Fatalf("grab: %+v", grab)
	}
	must(t, r.Reassign(ctx, sd.ID, domain.KindTV, "tv", nil))
	if got, _, _ := r.Download(ctx, sd.ID); len(got.Links) != 0 {
		t.Fatalf("no links: %+v", got.Links)
	}
	if grab, _, _ := r.Grab(ctx, g.ID); grab.ItemRefs == nil || len(grab.ItemRefs) != 0 {
		t.Fatalf("grab items empty, not null: %+v", grab.ItemRefs)
	}
}
