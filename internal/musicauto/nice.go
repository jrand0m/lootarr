// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"
)

// StartBundles lets monitoring bundles run with ctx.
func (s *Service) StartBundles(ctx context.Context) { s.bundles.Start(ctx, s.runBundle) }

// WaitBundles blocks until no bundle runs (shutdown and tests).
func (s *Service) WaitBundles() { s.bundles.Wait() }

// runBundle searches an artist's bundled albums one by one and reports what
// it cost.
func (s *Service) runBundle(ctx context.Context, artistID int64, ids []int64) {
	if ar, err := s.d.Music.Artist(ctx, artistID); err == nil {
		s.ops().Bundle(ctx, ar.EventItem(), s.index.Keep(ids), nil, "bundled search", "artist", "albums")
	}
}
