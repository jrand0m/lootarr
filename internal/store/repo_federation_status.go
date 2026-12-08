// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
)

// CountChangesAfter counts the logged deltas above the vector (a missing
// stream counts as 0), restricted to kinds (empty: all): what a peer with
// that vector lacks.
func (f Federation) CountChangesAfter(ctx context.Context, v FedVector, kinds []domain.MediaKind) (int, error) {
	streams, err := f.logStreams(ctx, kinds)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, st := range streams {
		var n int
		if err := f.s.R().QueryRowContext(ctx, "SELECT count(*) FROM fed_changes WHERE origin = ? AND kind = ? AND counter > ?",
			st.Origin, st.Kind, int64(v[st])).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// RecentChanges lists logged deltas newest first, skipping offset rows.
func (f Federation) RecentChanges(ctx context.Context, offset, limit int) ([]FedChange, error) {
	return queryAll(ctx, f.s.R(), scanChange, "SELECT "+changeCols+` FROM fed_changes
		ORDER BY received_at DESC, origin DESC, kind DESC, counter DESC LIMIT ? OFFSET ?`, limit, offset)
}
