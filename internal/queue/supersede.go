// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// CauseSuperseded is the removal cause of a download a newer grab took
// over: nothing is blocklisted and nothing is searched again.
const CauseSuperseded = "superseded"

// supersede removes, with their files, the live downloads a grab that asks
// for it takes over (see superseded). A removal that fails is logged; the
// new download stays either way.
func (s *Service) supersede(ctx context.Context, by store.StoredDownload, replaces int64) {
	list, err := s.d.Repo.Downloads(ctx, activeStates...)
	if err != nil {
		s.warn("supersede: list", err)
		return
	}
	for _, d := range superseded([]int64{by.ID, replaces}, by.Kind, refsOf(by.Links), list) {
		err := s.RemoveAs(ctx, d.ID, domain.ActorAutomation, "superseded by "+by.Title, CauseSuperseded,
			RemoveOptions{DeleteFiles: true})
		s.warn("supersede", err, "download", d.ID)
	}
}

// superseded picks the downloads a new grab of items takes over (pure):
// of the same kind, not one of skip (the new download and the one it
// replaces, which a rescue keeps racing), not held, not started (no bytes,
// no progress), and linking only items the grab covers.
func superseded(skip []int64, kind domain.MediaKind, items []domain.ItemRef, list []store.StoredDownload) []store.StoredDownload {
	covered := map[domain.ItemRef]bool{}
	for _, it := range items {
		covered[it] = true
	}
	var out []store.StoredDownload
	for _, d := range list {
		if !slices.Contains(skip, d.ID) && d.Kind == kind && !d.OnHold() && notStarted(d) && within(d.Links, covered) {
			out = append(out, d)
		}
	}
	return out
}

func notStarted(d store.StoredDownload) bool { return d.Downloaded == 0 && d.Progress == 0 }

// within reports whether there are links and every one is covered.
func within(links []domain.DownloadLink, covered map[domain.ItemRef]bool) bool {
	for _, l := range links {
		if !covered[l.Item] {
			return false
		}
	}
	return len(links) > 0
}
