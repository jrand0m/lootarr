// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"

	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/store"
)

// Labeler reads the library's names of the items a download is for, and
// the address of their poster or cover ("" when there is none).
type Labeler interface {
	Labels(ctx context.Context, d store.StoredDownload) (display.Labels, string, error)
}

// Describe names the given downloads for display: lootarr's downloads by
// the library's labels over what the release name states, the others by
// their release name. It reads labels only for the items given (a page),
// and returns copies; a labels read that fails falls back to the release.
func (s *Service) Describe(ctx context.Context, items []ClientTorrent) []ClientTorrent {
	out := make([]ClientTorrent, len(items))
	for i, t := range items {
		l, pic := s.labels(ctx, t.Download)
		d := display.Merge(display.FromRelease(t.Name, t.Kind), l)
		t.Display, t.Picture = &d, pic
		out[i] = t
	}
	return out
}

// labels reads the labels and picture of lootarr's download id; none for
// another torrent, a download gone from the queue or a failed read (the
// release name then stands alone).
func (s *Service) labels(ctx context.Context, id int64) (display.Labels, string) {
	if id == 0 || s.d.Labels == nil {
		return display.Labels{}, ""
	}
	d, found, err := s.d.Repo.Download(ctx, id)
	if err != nil || !found {
		return display.Labels{}, ""
	}
	l, pic, err := s.d.Labels.Labels(ctx, d)
	if err != nil {
		return display.Labels{}, ""
	}
	return l, pic
}
